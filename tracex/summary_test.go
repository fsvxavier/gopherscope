// File summary_test.go holds the tests of Summarize: the recorded fixtures of Go 1.26 and 1.27 (T1), the damaged inputs (T2),
// the byte limit (R4), cancellation, constant memory, the API surface and the fuzz target. The fixtures are written by
// tools/record (make record), never by hand.

package tracex

import (
	"bytes"
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime/trace"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/detector"
)

// recordedProcs is the GOMAXPROCS that tools/record pins before it records the fixtures (traceProcs, RFC-0008 §10.1).
const recordedProcs = 4

// versions are the directories of the fixtures, one per Go version the recorder ran on (ADR-0012).
var versions = []string{"go1.26", "go1.27"}

// fixture reads testdata/<ver>/<name>, and fails the test when it is missing.
func fixture(t *testing.T, ver, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", ver, name))
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	return data
}

// syncBuf is a bytes.Buffer that runtime/trace may write to from its own goroutine while the test reads its length.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Len()
}

// genTrace records an execution trace of channel ping-pong until it holds at least minBytes, and returns it. Ping-pong makes many
// state transitions per byte, so a trace of a few MiB takes little time to produce.
func genTrace(t *testing.T, minBytes int) []byte {
	t.Helper()
	var buf syncBuf
	if err := trace.Start(&buf); err != nil {
		t.Fatal(err)
	}
	ping, pong := make(chan int), make(chan int)
	go func() {
		for v := range ping {
			pong <- v
		}
	}()
	// The length is checked once per block of rounds: the check takes the buffer's lock, and the rounds are the cost that counts.
	const block = 4096
	for i := 0; buf.Len() < minBytes; i += block {
		for j := range block {
			ping <- i + j
			<-pong
		}
	}
	close(ping)
	trace.Stop()
	return buf.b.Bytes()
}

// TestSummarizeRecorded (T1) reads the hotpath trace of each version: the duration is the 2 s window of tools/record, the
// processors are the pinned GOMAXPROCS, busy time fits in Duration*Procs, and the scheduling histogram has samples.
func TestSummarizeRecorded(t *testing.T) {
	t.Parallel()
	for _, ver := range versions {
		t.Run(ver, func(t *testing.T) {
			t.Parallel()
			s, err := Summarize(context.Background(), bytes.NewReader(fixture(t, ver, "hotpath.trace")))
			if err != nil {
				t.Fatal(err)
			}
			if s.Duration < 1500*time.Millisecond || s.Duration > 2500*time.Millisecond {
				t.Errorf("Duration = %v; want between 1.5s and 2.5s", s.Duration)
			}
			if s.Procs != recordedProcs {
				t.Errorf("Procs = %d; want %d", s.Procs, recordedProcs)
			}
			if s.ProcBusy <= 0 || s.ProcBusy > s.Duration*time.Duration(s.Procs) {
				t.Errorf("ProcBusy = %v; want in (0, Duration*Procs]", s.ProcBusy)
			}
			if s.EventsRead == 0 || s.BytesRead == 0 {
				t.Errorf("EventsRead = %d, BytesRead = %d; want both > 0", s.EventsRead, s.BytesRead)
			}
			if s.Partial {
				t.Errorf("Partial = true (Warning %q); want a complete read", s.Warning)
			}
			if s.RunnableWait.N == 0 {
				t.Error("RunnableWait.N = 0; want scheduling samples")
			}
		})
	}
}

// TestStableAcrossVersions (T1) compares the two versions of the same program: the utilization of hotpath differs by less than
// 0.15, and the first wait of mutex-hot has the same reason in both, with the sample's function on its stack.
func TestStableAcrossVersions(t *testing.T) {
	t.Parallel()
	util := map[string]float64{}
	reason := map[string]string{}
	for _, ver := range versions {
		hot, err := Summarize(context.Background(), bytes.NewReader(fixture(t, ver, "hotpath.trace")))
		if err != nil {
			t.Fatal(err)
		}
		util[ver] = float64(hot.ProcBusy) / float64(hot.Duration*time.Duration(hot.Procs))
		mx, err := Summarize(context.Background(), bytes.NewReader(fixture(t, ver, "mutex-hot.trace")))
		if err != nil {
			t.Fatal(err)
		}
		if len(mx.TopWaits) == 0 {
			t.Fatalf("%s: mutex-hot has no waits", ver)
		}
		reason[ver] = mx.TopWaits[0].Reason
		if !hasFrame(mx.TopWaits[0].Stack, "mutexhot") {
			t.Errorf("%s: first wait stack %v does not reach the sample", ver, mx.TopWaits[0].Stack)
		}
	}
	if d := util[versions[0]] - util[versions[1]]; d > 0.15 || d < -0.15 {
		t.Errorf("utilization differs by %.3f between versions (%v); want < 0.15", d, util)
	}
	if reason[versions[0]] != reason[versions[1]] {
		t.Errorf("first wait reason differs: %v", reason)
	}
}

// hasFrame reports whether one of the frames has substr in its function name.
func hasFrame(frames []Frame, substr string) bool {
	for _, f := range frames {
		if strings.Contains(f.Function, substr) {
			return true
		}
	}
	return false
}

// TestGCRanges: the hotpath fixture forces a GC inside its window, so it has a GC range that starts before it ends and inside
// the duration.
func TestGCRanges(t *testing.T) {
	t.Parallel()
	for _, ver := range versions {
		s, err := Summarize(context.Background(), bytes.NewReader(fixture(t, ver, "hotpath.trace")))
		if err != nil {
			t.Fatal(err)
		}
		if len(s.GCRanges) == 0 {
			t.Fatalf("%s: no GC range", ver)
		}
		for _, r := range s.GCRanges {
			if r.Start >= r.End || r.End > s.Duration {
				t.Errorf("%s: range %+v outside [0, %v]", ver, r, s.Duration)
			}
		}
	}
}

// TestTopWaits: at most 20 waits, in decreasing order of Total, each with at most 12 frames.
func TestTopWaits(t *testing.T) {
	t.Parallel()
	s, err := Summarize(context.Background(), bytes.NewReader(fixture(t, "go1.27", "mutex-hot.trace")))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.TopWaits) == 0 || len(s.TopWaits) > 20 {
		t.Fatalf("len(TopWaits) = %d; want 1..20", len(s.TopWaits))
	}
	for i, w := range s.TopWaits {
		if i > 0 && w.Total > s.TopWaits[i-1].Total {
			t.Errorf("TopWaits[%d].Total = %v is above TopWaits[%d].Total = %v", i, w.Total, i-1, s.TopWaits[i-1].Total)
		}
		if len(w.Stack) > maxStackFrames {
			t.Errorf("TopWaits[%d] has %d frames; want <= %d", i, len(w.Stack), maxStackFrames)
		}
		if w.Count <= 0 {
			t.Errorf("TopWaits[%d].Count = %d; want > 0", i, w.Count)
		}
	}
}

// TestHistogramQuantile: with 50 samples in the first bucket, 49 in the second and 1 in the third, the median is in the first
// bucket and the 99th percentile in the second. An empty histogram gives 0.
func TestHistogramQuantile(t *testing.T) {
	t.Parallel()
	h := Histogram{
		Buckets: []time.Duration{time.Millisecond, 10 * time.Millisecond, 100 * time.Millisecond},
		Counts:  []int64{50, 49, 1, 0},
		Max:     80 * time.Millisecond,
		N:       100,
	}
	if got := h.Quantile(0.5); got != time.Millisecond {
		t.Errorf("Quantile(0.5) = %v; want 1ms", got)
	}
	if got := h.Quantile(0.99); got != 10*time.Millisecond {
		t.Errorf("Quantile(0.99) = %v; want 10ms", got)
	}
	if got := (Histogram{}).Quantile(0.5); got != 0 {
		t.Errorf("empty Quantile(0.5) = %v; want 0", got)
	}
	overflow := Histogram{Buckets: h.Buckets, Counts: []int64{0, 0, 0, 3}, Max: 2 * time.Second, N: 3}
	if got := overflow.Quantile(0.9); got != 2*time.Second {
		t.Errorf("overflow Quantile(0.9) = %v; want Max 2s", got)
	}
}

// TestTruncated (T2): the first 60% of a valid trace gives a partial summary with a warning and an error that is ErrTruncated;
// it never panics.
func TestTruncated(t *testing.T) {
	t.Parallel()
	s, err := Summarize(context.Background(), bytes.NewReader(fixture(t, "go1.27", "truncated.trace")))
	if !errors.Is(err, ErrTruncated) {
		t.Fatalf("err = %v; want ErrTruncated", err)
	}
	if s == nil || !s.Partial || s.Warning == "" {
		t.Fatalf("summary = %+v; want a partial summary with a warning", s)
	}
}

// TestGarbage (T2): random bytes are not a trace: no summary, and an error that is ErrUnsupported.
func TestGarbage(t *testing.T) {
	t.Parallel()
	s, err := Summarize(context.Background(), bytes.NewReader(fixture(t, "go1.27", "garbage.trace")))
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v; want ErrUnsupported", err)
	}
	if s != nil {
		t.Errorf("summary = %+v; want nil", s)
	}
}

// panicReader panics on every read, as a faulty reader of the experimental package could.
type panicReader struct{}

func (panicReader) Read([]byte) (int, error) { panic("reader fault") }

// TestPanicIsUnsupported: a panic inside the reading loop is recovered and reported as ErrUnsupported.
func TestPanicIsUnsupported(t *testing.T) {
	t.Parallel()
	s, err := summarize(context.Background(), panicReader{}, defaultLimit())
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v; want ErrUnsupported", err)
	}
	if s != nil {
		t.Errorf("summary = %+v; want nil", s)
	}
}

// TestMaxBytes (R4): a 5 MiB trace read with a 64 KiB limit gives a partial summary whose warning names the limit, and reads
// no more than the limit.
func TestMaxBytes(t *testing.T) {
	t.Parallel()
	const limit = 64 << 10
	data := genTrace(t, 5<<20)
	s, err := summarize(context.Background(), bytes.NewReader(data), limit)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Partial {
		t.Fatal("Partial = false; want true")
	}
	if s.BytesRead > limit {
		t.Errorf("BytesRead = %d; want <= %d", s.BytesRead, limit)
	}
	if !strings.Contains(s.Warning, "max_trace_bytes") {
		t.Errorf("Warning = %q; want it to name max_trace_bytes", s.Warning)
	}
}

// slowReader returns at most 1 KiB per read and sleeps before each one, so that a cancellation lands in the middle of the read.
type slowReader struct{ r *bytes.Reader }

func (s slowReader) Read(p []byte) (int, error) {
	time.Sleep(20 * time.Millisecond)
	if len(p) > 1<<10 {
		p = p[:1<<10]
	}
	return s.r.Read(p)
}

// TestCtxCanceled: a context cancelled during the read returns within 100 ms with the cancellation error.
func TestCtxCanceled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	data := fixture(t, "go1.27", "mutex-hot.trace")
	time.AfterFunc(50*time.Millisecond, cancel)
	start := time.Now()
	_, err := Summarize(ctx, slowReader{bytes.NewReader(data)})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v; want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > 150*time.Millisecond {
		t.Errorf("returned after %v; want within 100 ms of the cancellation", elapsed)
	}
}

// TestDeclaredLimit: the byte limit is a declared threshold with the default of RFC-0008 §5 (256 MiB).
func TestDeclaredLimit(t *testing.T) {
	t.Parallel()
	if got := defaultLimit(); got != 256<<20 {
		t.Errorf("defaultLimit() = %d; want 256 MiB", got)
	}
	var found bool
	for _, d := range detector.Declared() {
		if d.Name == thMaxTraceBytes {
			found = true
		}
	}
	if !found {
		t.Errorf("%s is not declared", thMaxTraceBytes)
	}
}

// TestNoExpTypesInAPI: no exported declaration of tracex mentions a name of golang.org/x/exp/trace in its signature or its
// types, so the experimental package stays behind the package (ADR-0007 §2).
func TestNoExpTypesInAPI(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		alias := expAlias(file)
		if alias == "" {
			continue
		}
		for _, decl := range file.Decls {
			checkExported(t, name, alias, decl)
		}
	}
}

// expAlias returns the local name under which file imports golang.org/x/exp/trace, or "" when it does not.
func expAlias(file *ast.File) string {
	for _, imp := range file.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		if path != "golang.org/x/exp/trace" {
			continue
		}
		if imp.Name != nil {
			return imp.Name.Name
		}
		return "trace"
	}
	return ""
}

// checkExported reports every selector of alias in the exported part of decl: the signature of an exported function, or the
// whole type of an exported type, its fields included.
func checkExported(t *testing.T, file, alias string, decl ast.Decl) {
	t.Helper()
	var roots []ast.Node
	switch d := decl.(type) {
	case *ast.FuncDecl:
		if d.Name.IsExported() {
			roots = append(roots, d.Type)
		}
	case *ast.GenDecl:
		for _, spec := range d.Specs {
			if ts, ok := spec.(*ast.TypeSpec); ok && ts.Name.IsExported() {
				roots = append(roots, ts.Type)
			}
			if vs, ok := spec.(*ast.ValueSpec); ok && vs.Type != nil && exportedAny(vs.Names) {
				roots = append(roots, vs.Type)
			}
		}
	}
	for _, root := range roots {
		ast.Inspect(root, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == alias {
					t.Errorf("%s: exported declaration uses %s.%s", file, alias, sel.Sel.Name)
				}
			}
			return true
		})
	}
}

// exportedAny reports whether one of the names is exported.
func exportedAny(names []*ast.Ident) bool {
	for _, n := range names {
		if n.IsExported() {
			return true
		}
	}
	return false
}

// FuzzSummarize (R4, R5): any input, seeded with the fixtures, makes no panic and no read beyond a 64 KiB limit (a larger one makes the
// race-instrumented reader too slow for the fuzzer to make progress).
func FuzzSummarize(f *testing.F) {
	for _, ver := range versions {
		for _, name := range []string{"hotpath.trace", "mutex-hot.trace", "truncated.trace", "garbage.trace"} {
			data, err := os.ReadFile(filepath.Join("testdata", ver, name))
			if err != nil {
				f.Fatal(err)
			}
			f.Add(data)
		}
	}
	const limit = 64 << 10
	f.Fuzz(func(t *testing.T, data []byte) {
		s, _ := summarize(context.Background(), bytes.NewReader(data), limit)
		if s != nil && s.BytesRead > limit {
			t.Fatalf("BytesRead = %d; want <= %d", s.BytesRead, limit)
		}
	})
}

// TestRandomStreamsNoPanic runs the reader over random streams of several sizes, with a fixed seed, and checks that none panics.
func TestRandomStreamsNoPanic(t *testing.T) {
	t.Parallel()
	rnd := rand.New(rand.NewPCG(3, 4))
	for range 50 {
		buf := make([]byte, rnd.IntN(8192))
		for i := range buf {
			buf[i] = byte(rnd.UintN(256))
		}
		if _, err := Summarize(context.Background(), bytes.NewReader(buf)); err != nil && !errors.Is(err, ErrUnsupported) {
			t.Fatalf("err = %v; want nil or ErrUnsupported", err)
		}
	}
}
