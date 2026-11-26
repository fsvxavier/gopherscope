// File contention_test.go tests the block and mutex steps of the collector: the rates are on only in the window and restored on
// every outcome, the application's mutex rate is respected, and two snapshots bracket the window (RFC-0002 §5 R4, §9 T2, T3;
// ADR-0006 §3). The tests read block samples with runtime.BlockProfile, not with the pprof package (RFC-0002 r4 in PRJ-05 §3).

package collector

import (
	"context"
	"errors"
	"io"
	"runtime"
	"runtime/pprof"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// contentionKinds lists the two kinds of the contention window, in the order a recipe usually gives them.
var contentionKinds = []Kind{report.KindBlock, report.KindMutex}

// resetContention turns mutex and block profiling off before the test and again when it ends, so no test leaves a rate for the next
// one. The block rate cannot be read (RFC-0002 §5 R4), so every test assumes it starts at 0.
func resetContention(t *testing.T) {
	t.Helper()
	runtime.SetMutexProfileFraction(0)
	runtime.SetBlockProfileRate(0)
	t.Cleanup(func() {
		runtime.SetMutexProfileFraction(0)
		runtime.SetBlockProfileRate(0)
	})
}

// spyLookup calls fn before each lookup of a profile, so a test can read the rates from inside the window. It restores lookup
// when the test ends.
func spyLookup(t *testing.T, fn func(name string)) {
	t.Helper()
	saved := lookup
	lookup = func(name string) *pprof.Profile {
		fn(name)
		return saved(name)
	}
	t.Cleanup(func() { lookup = saved })
}

// blockSamples returns the number of samples the runtime has recorded in the block profile so far.
func blockSamples() int64 {
	n, _ := runtime.BlockProfile(nil)
	for {
		recs := make([]runtime.BlockProfileRecord, n+8)
		m, ok := runtime.BlockProfile(recs)
		if !ok {
			n = m
			continue
		}
		var total int64
		for _, r := range recs[:m] {
			total += r.Count
		}
		return total
	}
}

// induceBlock makes a goroutine wait about 2 ms on a channel receive, five times. Each wait is far longer than the 5000 ns rate used
// in TestBlockPrevious, so every wait is sampled while the block rate is on.
func induceBlock() {
	ch := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 5; i++ {
			<-ch
		}
	}()
	for i := 0; i < 5; i++ {
		time.Sleep(2 * time.Millisecond)
		ch <- struct{}{}
	}
	<-done
}

// TestRestore checks that the mutex fraction is the same after a session with block and mutex, and that the window
// gives two snapshots of each kind (RFC-0002 §9 T2).
func TestRestore(t *testing.T) {
	resetContention(t)
	before := runtime.SetMutexProfileFraction(-1)
	raws, err := New().Collect(context.Background(), Recipe{Window: 200 * time.Millisecond, Kinds: contentionKinds})
	if err != nil {
		t.Fatalf("Collect err = %v, want nil", err)
	}
	if after := runtime.SetMutexProfileFraction(-1); after != before {
		t.Fatalf("mutex fraction after the session = %d, want %d", after, before)
	}
	if len(raws) != 4 {
		t.Fatalf("got %d raws, want 4 (two snapshots of block and two of mutex)", len(raws))
	}
}

// TestRestoreOnCancel checks that cancelling in the middle of the window restores the mutex fraction and returns the
// snapshots taken so far with context.DeadlineExceeded (RFC-0002 §5 R8, §9 T2).
func TestRestoreOnCancel(t *testing.T) {
	resetContention(t)
	before := runtime.SetMutexProfileFraction(-1)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	raws, err := New().Collect(ctx, Recipe{Window: 2 * time.Second, Kinds: contentionKinds})
	if elapsed := time.Since(start); elapsed >= time.Second {
		t.Fatalf("Collect returned after %v, want under 1s", elapsed)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	if after := runtime.SetMutexProfileFraction(-1); after != before {
		t.Fatalf("mutex fraction after the cancelled session = %d, want %d", after, before)
	}
	if len(raws) != 4 {
		t.Fatalf("got %d raws, want 4 (the snapshots of the window)", len(raws))
	}
}

// TestRestoreOnPanic checks that a panic inside the window restores the mutex fraction, and that the panic becomes a Skipped
// profile instead of ending the session (RFC-0002 §5 R8; ADR-0006 §8). The panic happens while the rates are on, because the
// lookup of block is called only inside the window.
func TestRestoreOnPanic(t *testing.T) {
	resetContention(t)
	before := runtime.SetMutexProfileFraction(-1)
	spyLookup(t, func(name string) {
		if name == string(report.KindBlock) && runtime.SetMutexProfileFraction(-1) != 0 {
			panic("boom")
		}
	})

	raws, err := New().Collect(context.Background(), Recipe{Window: 50 * time.Millisecond, Kinds: contentionKinds})
	if err != nil {
		t.Fatalf("Collect err = %v, want nil", err)
	}
	if after := runtime.SetMutexProfileFraction(-1); after != before {
		t.Fatalf("mutex fraction after the panicking session = %d, want %d", after, before)
	}
	skipped := false
	for _, r := range raws {
		if r.Skipped == "panic: boom" {
			skipped = true
		}
	}
	if !skipped {
		t.Fatalf("raws = %+v, want a Skipped %q", raws, "panic: boom")
	}
}

// TestAppRateRespected checks that a mutex fraction set by the application is read inside the window, not reduced or
// turned off, and is still the same after the session (RFC-0002 §9 T3; ADR-0006 §3).
func TestAppRateRespected(t *testing.T) {
	resetContention(t)
	runtime.SetMutexProfileFraction(7)
	var seen []int
	spyLookup(t, func(name string) {
		if name == string(report.KindMutex) {
			seen = append(seen, runtime.SetMutexProfileFraction(-1))
		}
	})

	r := New()
	if _, err := r.Collect(context.Background(), Recipe{Window: 100 * time.Millisecond, Kinds: contentionKinds}); err != nil {
		t.Fatalf("Collect err = %v, want nil", err)
	}
	if len(seen) != 2 {
		t.Fatalf("mutex fraction read %d times inside the session, want 2", len(seen))
	}
	for _, f := range seen {
		if f != 7 {
			t.Fatalf("mutex fraction inside the window = %d, want 7", f)
		}
	}
	if after := runtime.SetMutexProfileFraction(-1); after != 7 {
		t.Fatalf("mutex fraction after the session = %d, want 7", after)
	}
	if got := r.LastRates().MutexFraction; got != 7 {
		t.Fatalf("LastRates().MutexFraction = %d, want 7", got)
	}
}

// TestDefaults checks that a recipe without rates runs block and mutex at the defaults, and that LastRates reports them
// (RFC-0002 §5 R7; ADR-0013 for the values).
func TestDefaults(t *testing.T) {
	resetContention(t)
	r := New()
	if _, err := r.Collect(context.Background(), Recipe{Window: 50 * time.Millisecond, Kinds: contentionKinds}); err != nil {
		t.Fatalf("Collect err = %v, want nil", err)
	}
	want := Rates{Block: 1_000_000, MutexFraction: 100}
	if got := r.LastRates(); got != want {
		t.Fatalf("LastRates() = %+v, want %+v", got, want)
	}
}

// TestRecipeRates checks that a recipe with its own rates runs block and mutex at those rates, and that LastRates reports them.
func TestRecipeRates(t *testing.T) {
	resetContention(t)
	r := New()
	rc := Recipe{Window: 50 * time.Millisecond, Kinds: contentionKinds, BlockRate: 5000, MutexFrac: 9}
	if _, err := r.Collect(context.Background(), rc); err != nil {
		t.Fatalf("Collect err = %v, want nil", err)
	}
	want := Rates{Block: 5000, MutexFraction: 9}
	if got := r.LastRates(); got != want {
		t.Fatalf("LastRates() = %+v, want %+v", got, want)
	}
}

// TestTwoSnapshots checks that a session with block and mutex returns two snapshots of each kind, the second one a window
// later than the first (RFC-0002 §5 R4, R5: the window is the difference of the two snapshots).
func TestTwoSnapshots(t *testing.T) {
	resetContention(t)
	const window = 200 * time.Millisecond
	raws, err := New().Collect(context.Background(), Recipe{Window: window, Kinds: contentionKinds})
	if err != nil {
		t.Fatalf("Collect err = %v, want nil", err)
	}
	byKind := map[Kind][]Raw{}
	for _, r := range raws {
		if r.Skipped != "" {
			t.Fatalf("%s snapshot Skipped = %q, want collected", r.Kind, r.Skipped)
		}
		byKind[r.Kind] = append(byKind[r.Kind], r)
	}
	for _, k := range contentionKinds {
		got := byKind[k]
		if len(got) != 2 {
			t.Fatalf("%s: got %d snapshots, want 2", k, len(got))
		}
		if gap := got[1].TakenAt.Sub(got[0].TakenAt); gap < window {
			t.Errorf("%s: snapshots %v apart, want at least the window %v", k, gap, window)
		}
		assertGzipProto(t, got[0].Data)
		assertGzipProto(t, got[1].Data)
	}
}

// TestBlockPrevious checks the block rate left after a session: with WithPreviousBlockRate it is the value given, and by default
// it is 0, so the block profile samples new waits only in the first case (RFC-0002 §5 R4, §10).
func TestBlockPrevious(t *testing.T) {
	cases := []struct {
		name        string
		opts        []RunnerOption
		wantSamples bool
	}{
		{name: "option", opts: []RunnerOption{WithPreviousBlockRate(5000)}, wantSamples: true},
		{name: "default", opts: nil, wantSamples: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetContention(t)
			if _, err := New(c.opts...).Collect(context.Background(), Recipe{Window: 20 * time.Millisecond, Kinds: []Kind{report.KindBlock}}); err != nil {
				t.Fatalf("Collect err = %v, want nil", err)
			}
			before := blockSamples()
			induceBlock()
			got := blockSamples() - before
			if c.wantSamples && got == 0 {
				t.Fatal("no block sample after the session with WithPreviousBlockRate(5000), want some")
			}
			if !c.wantSamples && got != 0 {
				t.Fatalf("%d block samples after the session by default, want 0", got)
			}
		})
	}
}

// TestContentionSnapshotSkipped checks that a block or mutex snapshot that cannot be read comes back Skipped with the reason,
// and does not end the window (RFC-0002 §5 R2 pattern, §6; ADR-0008).
func TestContentionSnapshotSkipped(t *testing.T) {
	savedLookup, savedWrite := lookup, write
	t.Cleanup(func() { lookup, write = savedLookup, savedWrite })

	lookup = func(string) *pprof.Profile { return nil }
	if r := contentionSnapshot(report.KindBlock); r.Skipped != "profile block not available in this runtime" || len(r.Data) != 0 {
		t.Fatalf("missing profile = %+v, want Skipped with the reason and no data", r)
	}

	lookup = savedLookup
	write = func(*pprof.Profile, io.Writer, int) error { return errors.New("disk full") }
	if r := contentionSnapshot(report.KindMutex); r.Skipped != "profile mutex: disk full" || len(r.Data) != 0 {
		t.Fatalf("failed write = %+v, want Skipped %q and no data", r, "profile mutex: disk full")
	}
}

// TestStepsShareOneWindow checks that block and mutex share one window step, which runs before the other snapshots, and that the
// other kinds keep their order after it (RFC-0002 §5 R4, R6).
func TestStepsShareOneWindow(t *testing.T) {
	rc := Recipe{Window: time.Millisecond, Kinds: []Kind{report.KindHeap, report.KindMutex, report.KindGoroutine, report.KindBlock}}
	got := New().plan(rc)
	if len(got) != 3 {
		t.Fatalf("got %d steps, want 3 (contention, heap, goroutine)", len(got))
	}
	if len(got[0].kinds) != 2 || got[0].kinds[0] != report.KindMutex || got[0].kinds[1] != report.KindBlock {
		t.Fatalf("contention step kinds = %v, want [mutex block]", got[0].kinds)
	}
	if got[1].kinds[0] != report.KindHeap || got[2].kinds[0] != report.KindGoroutine {
		t.Fatalf("snapshot order = %v then %v, want heap then goroutine", got[1].kinds, got[2].kinds)
	}
}

// TestBlockOnlyLeavesMutex checks that a recipe with block alone does not turn the mutex profile on in its window (ressalva B1 of
// BE-F1-003; RFC-0002 §5 R4).
func TestBlockOnlyLeavesMutex(t *testing.T) {
	resetContention(t)
	var inWindow int
	spyLookup(t, func(name string) {
		if name == string(report.KindBlock) {
			inWindow = runtime.SetMutexProfileFraction(-1)
		}
	})
	if _, err := New().Collect(context.Background(), Recipe{Window: 20 * time.Millisecond, Kinds: []Kind{report.KindBlock}}); err != nil {
		t.Fatal(err)
	}
	if inWindow != 0 {
		t.Fatalf("mutex fraction in a block-only window = %d, want 0 (not turned on)", inWindow)
	}
}

// TestWindowRatesWithoutBlock checks that a recipe with mutex alone reports no block rate for its window (RFC-0002 §5 R4).
func TestWindowRatesWithoutBlock(t *testing.T) {
	if got := windowRates(Recipe{Kinds: []Kind{report.KindMutex}}, 0); got.Block != 0 || got.MutexFraction != DefaultMutexFraction {
		t.Fatalf("windowRates(mutex only) = %+v, want Block 0 and the default mutex fraction", got)
	}
}
