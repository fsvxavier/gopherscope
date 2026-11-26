// File snapshot_test.go tests the snapshot profiles of the collector: heap, allocs, goroutine, goroutineleak and threadcreate (RFC-0002 §5 R2, R3).

package collector

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"strconv"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// assertGzipProto fails the test when data is not a gzip stream, which is the framing of a debug=0 pprof profile.
// The protobuf itself is not parsed here: github.com/google/pprof/profile may only be imported by analysis (ADR-0003, PRJ-05 §3).
func assertGzipProto(t *testing.T, data []byte) {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Data não é gzip: %v", err)
	}
	if _, err := io.ReadAll(zr); err != nil {
		t.Fatalf("Data não descomprime: %v", err)
	}
}

// inuseBytesFromText returns the in-use bytes of the legacy text heap profile (debug=1), read from its first line
// "heap profile: <objects>: <bytes> [<alloc objects>: <alloc bytes>] @ heap/<rate>".
func inuseBytesFromText(t *testing.T) int64 {
	t.Helper()
	var buf bytes.Buffer
	if err := pprof.Lookup("heap").WriteTo(&buf, 1); err != nil {
		t.Fatalf("WriteTo heap debug=1: %v", err)
	}
	first := strings.SplitN(buf.String(), "\n", 2)[0]
	fields := strings.Fields(first)
	if len(fields) < 4 || fields[0] != "heap" {
		t.Fatalf("cabeçalho de heap inesperado: %q", first)
	}
	n, err := strconv.ParseInt(fields[3], 10, 64)
	if err != nil {
		t.Fatalf("bytes em uso não numéricos em %q: %v", first, err)
	}
	return n
}

// TestSnapshotKinds checks that each snapshot kind returns gzip-framed data, the requested kind, a time and no skip reason (RFC-0002 §9 T1).
func TestSnapshotKinds(t *testing.T) {
	for _, k := range []report.Kind{report.KindHeap, report.KindAllocs, report.KindGoroutine, report.KindThreadCreate} {
		r := snapshot(k, false)
		if r.Kind != k {
			t.Errorf("%s: Kind = %q", k, r.Kind)
		}
		if r.TakenAt.IsZero() {
			t.Errorf("%s: TakenAt vazio", k)
		}
		if r.Duration != 0 {
			t.Errorf("%s: Duration = %v; quer 0 em retrato", k, r.Duration)
		}
		if r.Skipped != "" {
			t.Errorf("%s: Skipped = %q", k, r.Skipped)
		}
		if len(r.Data) == 0 {
			t.Errorf("%s: Data vazio", k)
			continue
		}
		assertGzipProto(t, r.Data)
	}
}

// TestGoroutineText checks that the goroutine snapshot also carries the debug=2 dump used by the deadlock detector (RFC-0002 §5 R3).
func TestGoroutineText(t *testing.T) {
	r := snapshot(report.KindGoroutine, false)
	if !strings.HasPrefix(string(r.Text), "goroutine ") {
		t.Fatalf("Text não começa por \"goroutine \": %.60q", r.Text)
	}
	if !strings.Contains(string(r.Text), "[running]") {
		t.Errorf("Text sem \"[running]\": %.60q", r.Text)
	}
}

// TestSnapshotMissing checks that a missing predefined profile is skipped with a reason and does not panic (RFC-0002 §5 R3, ADR-0008; T6).
func TestSnapshotMissing(t *testing.T) {
	saved := lookup
	defer func() { lookup = saved }()
	lookup = func(string) *pprof.Profile { return nil }

	r := snapshot(report.KindGoroutineLeak, false)
	const want = "profile goroutineleak not available in this runtime"
	if r.Skipped != want {
		t.Fatalf("Skipped = %q; quer %q", r.Skipped, want)
	}
	if r.Kind != report.KindGoroutineLeak || r.Data != nil {
		t.Errorf("Raw = %+v; quer Kind goroutineleak e Data nil", r)
	}
}

// TestSnapshotLeakPresent checks the goroutineleak profile when the running Go has it (RFC-0002 §9 T1); otherwise it is skipped.
func TestSnapshotLeakPresent(t *testing.T) {
	if pprof.Lookup("goroutineleak") == nil {
		t.Skip("goroutineleak ausente nesta versão do runtime")
	}
	r := snapshot(report.KindGoroutineLeak, false)
	if r.Skipped != "" {
		t.Fatalf("Skipped = %q com o perfil presente", r.Skipped)
	}
	assertGzipProto(t, r.Data)
}

// sink keeps the 32 MiB object of TestHeapForceGC reachable until the test drops it.
var sink []byte

// TestHeapForceGC checks that a forced collection makes the heap snapshot reflect the present state (RFC-0002 §5 R2, PRJ-12 §2 V2).
// The object is first published by a collection, then dropped: the profile is stale until the next collection. The in-use bytes
// are read from the legacy text header, which is computed from the last completed collection.
func TestHeapForceGC(t *testing.T) {
	// Automatic GC off: only the explicit collections below change what the profile reports.
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	const size = 32 << 20
	sink = make([]byte, size)
	for i := range sink {
		sink[i] = 1
	}
	runtime.GC() // publishes the object as in use
	sink = nil
	r := snapshot(report.KindHeap, true)
	if r.Skipped != "" {
		t.Fatalf("Skipped = %q", r.Skipped)
	}
	if got := inuseBytesFromText(t); got >= size {
		t.Errorf("inuse_space = %d bytes após o retrato com GC; quer menos de %d (perfil obsoleto)", got, size)
	}
}

// TestMemProfileRateUntouched checks that taking snapshots never changes runtime.MemProfileRate (ADR-0006 §4).
func TestMemProfileRateUntouched(t *testing.T) {
	before := runtime.MemProfileRate
	for _, k := range []report.Kind{report.KindHeap, report.KindAllocs, report.KindGoroutine, report.KindThreadCreate, report.KindGoroutineLeak} {
		_ = snapshot(k, true)
	}
	if after := runtime.MemProfileRate; after != before {
		t.Errorf("MemProfileRate mudou de %d para %d", before, after)
	}
}

// TestSnapshotUnknownKind checks that a kind that is not a snapshot is skipped, not collected (RFC-0002 §5 R3).
func TestSnapshotUnknownKind(t *testing.T) {
	r := snapshot(report.Kind("cpu"), false)
	if r.Skipped != "not a snapshot profile" {
		t.Errorf("Skipped = %q; quer \"not a snapshot profile\"", r.Skipped)
	}
	if r.Data != nil {
		t.Errorf("tipo desconhecido não devia coletar dado")
	}
}

// TestSnapshotWriteError checks that a failing write is reported in Skipped, with no data, for both the protobuf and the goroutine dump.
func TestSnapshotWriteError(t *testing.T) {
	saved := write
	defer func() { write = saved }()
	boom := errors.New("boom")
	cases := []struct {
		name   string
		failAt int
		want   string
	}{
		{"protobuf", 0, "profile heap: boom"},
		{"dump", 2, "profile goroutine text: boom"},
	}
	for _, c := range cases {
		write = func(p *pprof.Profile, w io.Writer, debug int) error {
			if debug == c.failAt {
				return boom
			}
			return p.WriteTo(w, debug)
		}
		kind := report.KindHeap
		if c.failAt == 2 {
			kind = report.KindGoroutine
		}
		r := snapshot(kind, false)
		if r.Skipped != c.want || r.Data != nil || r.Text != nil {
			t.Errorf("%s: Raw = Skipped %q, Data %d bytes, Text %d bytes; quer Skipped %q sem dado", c.name, r.Skipped, len(r.Data), len(r.Text), c.want)
		}
	}
}
