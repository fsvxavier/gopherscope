// File recipe_test.go tests the named recipes, their validation, and the order and timing of the steps of a session (RFC-0002 §5 R5-R7,
// §9 T8 without the integration run; ADR-0006 §6, §7; ADR-0008 §6).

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

// sameKinds reports whether a and b hold the same kinds in the same order.
func sameKinds(a, b []Kind) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestNamed checks the seven recipes of PRJ-04 §4 in their order, their kinds and parameters, the unknown name, and that each call
// returns fresh slices (RFC-0002 §5 R7).
func TestNamed(t *testing.T) {
	wantNames := []string{"cpu-high", "memory-growth", "latency-low-cpu", "gc-latency", "goroutine-growth", "stuck", "full"}
	if got := Names(); !sameStrings(got, wantNames) {
		t.Fatalf("Names() = %v, want %v", got, wantNames)
	}
	all := []Kind{report.KindCPU, report.KindHeap, report.KindAllocs, report.KindBlock, report.KindMutex, report.KindGoroutine,
		report.KindGoroutineLeak, report.KindThreadCreate, report.KindTrace}
	cases := []struct {
		name    string
		kinds   []Kind
		pair    []Kind
		gap     time.Duration
		forceGC bool
	}{
		{"cpu-high", []Kind{report.KindCPU}, nil, 0, false},
		{"memory-growth", []Kind{report.KindHeap, report.KindAllocs}, []Kind{report.KindHeap}, 60 * time.Second, true},
		{"latency-low-cpu", []Kind{report.KindBlock, report.KindMutex, report.KindGoroutine}, nil, 0, false},
		{"gc-latency", []Kind{report.KindAllocs, report.KindTrace}, nil, 0, false},
		{"goroutine-growth", []Kind{report.KindGoroutineLeak, report.KindGoroutine}, []Kind{report.KindGoroutine}, 60 * time.Second, false},
		{"stuck", []Kind{report.KindGoroutine}, nil, 0, false},
		{"full", all, []Kind{report.KindHeap, report.KindGoroutine}, 60 * time.Second, false},
	}
	for _, c := range cases {
		rc, ok := Named(c.name)
		if !ok {
			t.Fatalf("Named(%q) ok = false", c.name)
		}
		if rc.Name != c.name || rc.Window != 30*time.Second || !sameKinds(rc.Kinds, c.kinds) || !sameKinds(rc.Pair, c.pair) ||
			rc.PairGap != c.gap || rc.ForceGC != c.forceGC {
			t.Fatalf("Named(%q) = %+v, want kinds %v pair %v gap %v forceGC %v", c.name, rc, c.kinds, c.pair, c.gap, c.forceGC)
		}
	}
	if _, ok := Named("x"); ok {
		t.Fatal("Named(\"x\") ok = true, want false")
	}
	// Fresh slices: changing one recipe must not change the next one (edge: the table is built per call).
	rc, _ := Named("stuck")
	rc.Kinds[0] = report.KindCPU
	if again, _ := Named("stuck"); again.Kinds[0] != report.KindGoroutine {
		t.Fatalf("Named shares its slices: second call gave %v", again.Kinds)
	}
}

// sameStrings reports whether a and b hold the same strings in the same order.
func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestValidate checks that each invalid recipe is refused with ErrRecipe and that the named recipes and an empty recipe are accepted.
func TestValidate(t *testing.T) {
	full, _ := Named("full")
	valid := []Recipe{full, {}, {Kinds: []Kind{report.KindCPU}, Window: 0}}
	for i, rc := range valid {
		if err := rc.Validate(); err != nil {
			t.Fatalf("valid[%d].Validate() = %v, want nil", i, err)
		}
	}
	invalid := map[string]Recipe{
		"negative window":      {Window: -time.Second},
		"negative pair gap":    {PairGap: -time.Second},
		"pair without gap":     {Kinds: []Kind{report.KindHeap}, Pair: []Kind{report.KindHeap}},
		"negative block rate":  {Kinds: []Kind{report.KindBlock}, BlockRate: -1},
		"negative mutex frac":  {Kinds: []Kind{report.KindMutex}, MutexFrac: -1},
		"pair outside kinds":   {Kinds: []Kind{report.KindCPU}, Pair: []Kind{report.KindHeap}, PairGap: time.Second},
		"unknown kind":         {Kinds: []Kind{"nope"}},
		"unknown kind in pair": {Kinds: []Kind{"nope"}, Pair: []Kind{"nope"}, PairGap: time.Second},
	}
	for name, rc := range invalid {
		if err := rc.Validate(); !errors.Is(err, ErrRecipe) {
			t.Fatalf("%s: Validate() = %v, want ErrRecipe", name, err)
		}
	}
}

// TestPlanOrder checks the order of the steps of a session (RFC-0002 §5 R6): the first snapshots of the pair, then the window with
// cpu, block and mutex together, then the second snapshots of the pair and the other snapshots, with goroutineleak last.
func TestPlanOrder(t *testing.T) {
	full, _ := Named("full")
	leak, _ := Named("goroutine-growth")
	cases := []struct {
		name string
		rc   Recipe
		want [][]Kind
	}{
		{"full", full, [][]Kind{
			{report.KindHeap, report.KindGoroutine},
			{report.KindCPU, report.KindBlock, report.KindMutex},
			{report.KindHeap, report.KindGoroutine},
			{report.KindAllocs},
			{report.KindThreadCreate},
			{report.KindTrace},
			{report.KindGoroutineLeak},
		}},
		{"goroutine-growth", leak, [][]Kind{
			{report.KindGoroutine},
			{report.KindGoroutine},
			{report.KindGoroutineLeak},
		}},
	}
	for _, c := range cases {
		steps := New().plan(c.rc)
		if len(steps) != len(c.want) {
			t.Fatalf("%s: %d steps, want %d", c.name, len(steps), len(c.want))
		}
		for i, s := range steps {
			if !sameKinds(s.kinds, c.want[i]) {
				t.Fatalf("%s: step %d kinds = %v, want %v", c.name, i, s.kinds, c.want[i])
			}
		}
	}
}

// TestPlanPair checks that the second snapshot of the pair waits for PairGap, and that MaxDuration is the longer of the window and
// the gap plus the margin (RFC-0002 §5 R5, R7).
func TestPlanPair(t *testing.T) {
	rc := Recipe{Window: 10 * time.Millisecond, Kinds: []Kind{report.KindHeap}, Pair: []Kind{report.KindHeap}, PairGap: 80 * time.Millisecond}
	steps := New().plan(rc)
	if len(steps) != 2 {
		t.Fatalf("got %d steps, want 2 (pair start, pair end)", len(steps))
	}
	first := runStep(context.Background(), steps[0])
	second := runStep(context.Background(), steps[1])
	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("raws = %d and %d, want 1 and 1", len(first), len(second))
	}
	if gap := second[0].TakenAt.Sub(first[0].TakenAt); gap < rc.PairGap {
		t.Fatalf("second snapshot %v after the first, want at least %v", gap, rc.PairGap)
	}
	if got := (Recipe{Window: 30 * time.Second, PairGap: 60 * time.Second}).MaxDuration(); got != 65*time.Second {
		t.Fatalf("MaxDuration (gap longer) = %v, want 65s", got)
	}
	if got := (Recipe{Window: 90 * time.Second, PairGap: 60 * time.Second}).MaxDuration(); got != 95*time.Second {
		t.Fatalf("MaxDuration (window longer) = %v, want 95s", got)
	}
}

// TestPlanPairCancelledInGap checks that a cancellation during the wait for PairGap ends the step with no raws (RFC-0002 §5 R8).
func TestPlanPairCancelledInGap(t *testing.T) {
	rc := Recipe{Kinds: []Kind{report.KindHeap}, Pair: []Kind{report.KindHeap}, PairGap: 10 * time.Second}
	steps := New().plan(rc)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(20*time.Millisecond, cancel)
	runStep(ctx, steps[0])
	start := time.Now()
	if raws := runStep(ctx, steps[1]); len(raws) != 0 {
		t.Fatalf("step after cancel gave %d raws, want 0", len(raws))
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("cancelled wait took %v, want well under the gap", elapsed)
	}
}

// TestPlanCPUAndContentionShareWindow checks that cpu, block and mutex run in one step and one window: the cpu profile is first and
// the contention window adds two snapshots of each of its kinds (RFC-0002 §5 R6).
func TestPlanCPUAndContentionShareWindow(t *testing.T) {
	rc := Recipe{Window: 50 * time.Millisecond, Kinds: []Kind{report.KindCPU, report.KindBlock, report.KindMutex}}
	steps := New().plan(rc)
	if len(steps) != 1 || !sameKinds(steps[0].kinds, rc.Kinds) {
		t.Fatalf("steps = %d, want one step with kinds %v", len(steps), rc.Kinds)
	}
	raws := runStep(context.Background(), steps[0])
	if len(raws) != 5 || raws[0].Kind != report.KindCPU {
		t.Fatalf("raws = %d (first %v), want 5 with cpu first", len(raws), raws)
	}
	if raws[0].Skipped != "" || raws[0].Duration < 40*time.Millisecond {
		t.Fatalf("cpu raw = %+v, want a profile of about the window", raws[0])
	}
}

// TestWindowCPUPanicIsSkipped checks that a panic in the cpu profile of a shared window becomes a Skipped cpu raw and the
// contention snapshots are still taken (RFC-0002 §5 R8).
func TestWindowCPUPanicIsSkipped(t *testing.T) {
	saved := startCPU
	t.Cleanup(func() { startCPU = saved })
	startCPU = func(io.Writer) error { panic("boom") }
	rc := Recipe{Window: 20 * time.Millisecond, Kinds: []Kind{report.KindCPU, report.KindBlock}}
	raws := runStep(context.Background(), New().plan(rc)[0])
	if len(raws) != 3 || raws[0].Kind != report.KindCPU || raws[0].Skipped != "panic: boom" {
		t.Fatalf("raws = %+v, want cpu skipped with the panic and the block snapshots", raws)
	}
}

// TestPlanCPUAlone checks that a cpu-only window is collectCPU in one step (RFC-0002 §5 R1).
func TestPlanCPUAlone(t *testing.T) {
	rc := Recipe{Window: 20 * time.Millisecond, Kinds: []Kind{report.KindCPU}}
	steps := New().plan(rc)
	if len(steps) != 1 {
		t.Fatalf("got %d steps, want 1", len(steps))
	}
	raws := runStep(context.Background(), steps[0])
	if len(raws) != 1 || raws[0].Kind != report.KindCPU || raws[0].Skipped != "" {
		t.Fatalf("raws = %+v, want one cpu profile", raws)
	}
}

// TestTraceSkipped checks that trace is Skipped with its reason until the trace collection exists (F3, RFC-0008).
func TestTraceSkipped(t *testing.T) {
	steps := New().plan(Recipe{Kinds: []Kind{report.KindTrace}})
	raws := runStep(context.Background(), steps[0])
	if len(raws) != 1 || raws[0].Kind != report.KindTrace || raws[0].Skipped != "trace collection not available yet" || len(raws[0].Data) != 0 {
		t.Fatalf("raws = %+v, want trace skipped with the reason", raws)
	}
}

// TestPlanEmpty checks that a recipe with no kinds plans no steps (edge case).
func TestPlanEmpty(t *testing.T) {
	if steps := New().plan(Recipe{}); len(steps) != 0 {
		t.Fatalf("empty recipe planned %d steps, want 0", len(steps))
	}
}

// TestCollectInvalidRecipe checks that Collect refuses an invalid recipe with ErrRecipe before taking the slot or touching any rate
// (revisão do PR #18: Collect did not call Validate).
func TestCollectInvalidRecipe(t *testing.T) {
	r := New()
	before := runtime.SetMutexProfileFraction(-1)
	raws, err := r.Collect(context.Background(), Recipe{Window: time.Second, Kinds: []Kind{report.KindMutex}, MutexFrac: -5})
	if !errors.Is(err, ErrRecipe) || raws != nil {
		t.Fatalf("Collect = %v, %v, want nil and ErrRecipe", raws, err)
	}
	if r.Busy() || runtime.SetMutexProfileFraction(-1) != before {
		t.Fatal("invalid recipe took the slot or changed the mutex fraction")
	}
}

// TestWindowGoroutineEnds is the negative proof that the cpu goroutine of a shared window always ends: after a normal window, a
// cancellation, a cpu panic and a contention panic, no goroutine is left and the cpu profiler is free again (RFC-0002 §5 R6, R8).
func TestWindowGoroutineEnds(t *testing.T) {
	savedStart := startCPU
	t.Cleanup(func() { startCPU = savedStart })
	rc := Recipe{Window: 30 * time.Millisecond, Kinds: []Kind{report.KindCPU, report.KindBlock}}
	before := runtime.NumGoroutine()

	run := func(name string, ctx context.Context, rc Recipe) {
		t.Helper()
		if _, err := New().Collect(ctx, rc); err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("%s: err = %v", name, err)
		}
		waitUntil(t, name+": no goroutine left", func() bool { return runtime.NumGoroutine() <= before })
	}
	run("normal", context.Background(), rc)

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(10*time.Millisecond, cancel)
	run("cancelled", ctx, Recipe{Window: 10 * time.Second, Kinds: rc.Kinds})

	startCPU = func(io.Writer) error { panic("boom") }
	run("cpu panic", context.Background(), rc)
	startCPU = savedStart

	// A panic in the contention side: the deferred wait still joins the cpu goroutine.
	savedLookup := lookup
	t.Cleanup(func() { lookup = savedLookup })
	lookup = func(string) *pprof.Profile { panic("lookup boom") }
	raws, err := New().Collect(context.Background(), rc)
	if err != nil || len(raws) != 2 || raws[0].Skipped == "" {
		t.Fatalf("contention panic: raws = %+v, err = %v, want skipped raws", raws, err)
	}
	lookup = savedLookup
	// No waiting here: Collect must have joined the cpu goroutine before it returned, so the profiler is already free.
	if err := startCPU(io.Discard); err != nil {
		t.Fatalf("cpu profiler still in use after the sessions: %v", err)
	}
	stopCPU()
}
