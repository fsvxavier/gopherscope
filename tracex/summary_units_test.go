// File summary_units_test.go holds the unit tests of the branches of the accumulator and of the byte limit that the recorded fixtures
// do not reach: the limit at its exact size, an input error after the limit, the cancelled context, the wait table at its cap, the
// open intervals at the end of the trace, and the stacks longer than the copy limit.

package tracex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	exptrace "golang.org/x/exp/trace"
)

// errBoom is the input error of the tests of limitReader.
var errBoom = errors.New("boom")

// errReader fails on every read with errBoom.
type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errBoom }

// zeroReader returns no bytes and no error, a reader that the limit must treat as the end of the input.
type zeroReader struct{}

func (zeroReader) Read([]byte) (int, error) { return 0, nil }

// TestLimitReader covers the edges of the byte limit: a trace of exactly the limit is not exceeded, one byte more is, an input
// error past the limit comes back as itself, a reader with no more data ends it, and a cancelled context stops the read.
func TestLimitReader(t *testing.T) {
	t.Parallel()
	t.Run("exact size is not exceeded", func(t *testing.T) {
		l := &limitReader{ctx: context.Background(), r: bytes.NewReader([]byte("abcd")), max: 4}
		got, err := io.ReadAll(l)
		if err != nil || string(got) != "abcd" || l.exceeded || l.n != 4 {
			t.Errorf("ReadAll = %q, %v; exceeded %v, n %d; want abcd, nil, false, 4", got, err, l.exceeded, l.n)
		}
	})
	t.Run("one byte more is exceeded", func(t *testing.T) {
		l := &limitReader{ctx: context.Background(), r: bytes.NewReader([]byte("abcde")), max: 4}
		got, err := io.ReadAll(l)
		if err != nil || string(got) != "abcd" || !l.exceeded {
			t.Errorf("ReadAll = %q, %v; exceeded %v; want abcd, nil, true", got, err, l.exceeded)
		}
	})
	t.Run("input error past the limit", func(t *testing.T) {
		l := &limitReader{ctx: context.Background(), r: errReader{}, max: 0}
		if _, err := l.Read(make([]byte, 1)); !errors.Is(err, errBoom) {
			t.Errorf("Read past the limit = %v; want the input error", err)
		}
	})
	t.Run("input error inside the limit", func(t *testing.T) {
		l := &limitReader{ctx: context.Background(), r: errReader{}, max: 10}
		if _, err := l.Read(make([]byte, 1)); !errors.Is(err, errBoom) {
			t.Errorf("Read inside the limit = %v; want the input error", err)
		}
	})
	t.Run("no more data past the limit ends the read", func(t *testing.T) {
		l := &limitReader{ctx: context.Background(), r: zeroReader{}, max: 0}
		if n, err := l.Read(make([]byte, 1)); n != 0 || err != io.EOF || l.exceeded {
			t.Errorf("Read = %d, %v, exceeded %v; want 0, EOF, false", n, err, l.exceeded)
		}
	})
	t.Run("cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		l := &limitReader{ctx: ctx, r: bytes.NewReader([]byte("abcd")), max: 4}
		if _, err := l.Read(make([]byte, 1)); !errors.Is(err, context.Canceled) {
			t.Errorf("Read with a cancelled context = %v; want context.Canceled", err)
		}
	})
}

// TestSummarizeCancelledAtStart: a context cancelled before the header is read returns the cancellation, not ErrUnsupported.
func TestSummarizeCancelledAtStart(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s, err := Summarize(ctx, bytes.NewReader(fixture(t, "go1.27", "hotpath.trace")))
	if !errors.Is(err, context.Canceled) || s != nil {
		t.Errorf("Summarize = %+v, %v; want nil and context.Canceled", s, err)
	}
}

// TestAccumulatorProcs covers the running time of processors: a processor that stops without having started is ignored, one that
// still runs at the end is closed at the last event, and the count of processors falls back to the ones seen when no metric came.
func TestAccumulatorProcs(t *testing.T) {
	t.Parallel()
	var a accumulator
	a.seen, a.first, a.last = true, 0, 1000
	a.proc(1, exptrace.ProcIdle, exptrace.ProcRunning, 100)
	a.proc(1, exptrace.ProcRunning, exptrace.ProcIdle, 300)
	a.proc(2, exptrace.ProcRunning, exptrace.ProcIdle, 400)
	a.proc(3, exptrace.ProcIdle, exptrace.ProcRunning, 500)
	s := a.summary()
	if s.ProcBusy != 200+500 {
		t.Errorf("ProcBusy = %v; want 700ns (200 closed, 500 open at the end)", s.ProcBusy)
	}
	if s.Procs != 3 {
		t.Errorf("Procs = %d; want 3 seen without the metric", s.Procs)
	}
	// A Running -> Running transition closes the run that ends and opens the next one: no time is lost (BE-F3-007).
	var b accumulator
	b.seen, b.first, b.last = true, 0, 1000
	b.proc(1, exptrace.ProcUndetermined, exptrace.ProcRunning, 0)
	b.proc(1, exptrace.ProcRunning, exptrace.ProcRunning, 400)
	if got := b.summary().ProcBusy; got != 1000 {
		t.Errorf("ProcBusy after Running -> Running = %v; want 1000ns (0-400 and 400-1000)", got)
	}
	a.procsMetric = 8
	if got := a.summary().Procs; got != 8 {
		t.Errorf("Procs = %d; want the metric value 8", got)
	}
}

// TestAccumulatorGoroutines covers the runnable and blocked intervals of goroutines, including the transitions that have no start
// (a runnable goroutine that was not seen before, a wait that starts from waiting) and the exit of a goroutine that waits.
func TestAccumulatorGoroutines(t *testing.T) {
	t.Parallel()
	var a accumulator
	a.seen, a.first, a.last = true, 0, 1000
	a.goroutine(1, exptrace.GoNotExist, exptrace.GoRunnable, 10, "", exptrace.Stack{})
	a.goroutine(1, exptrace.GoRunnable, exptrace.GoRunning, 30, "", exptrace.Stack{})
	a.goroutine(2, exptrace.GoRunning, exptrace.GoWaiting, 40, "sync", exptrace.Stack{})
	a.goroutine(2, exptrace.GoWaiting, exptrace.GoWaiting, 45, "", exptrace.Stack{})
	a.goroutine(2, exptrace.GoWaiting, exptrace.GoRunnable, 60, "", exptrace.Stack{})
	a.goroutine(3, exptrace.GoRunnable, exptrace.GoRunning, 70, "", exptrace.Stack{})
	a.goroutine(4, exptrace.GoWaiting, exptrace.GoRunnable, 80, "", exptrace.Stack{})
	a.goroutine(5, exptrace.GoRunning, exptrace.GoWaiting, 90, "chan receive", exptrace.Stack{})
	a.goroutine(5, exptrace.GoWaiting, exptrace.GoNotExist, 100, "", exptrace.Stack{})
	a.goroutine(6, exptrace.GoRunning, exptrace.GoWaiting, 950, "sleep", exptrace.Stack{})
	s := a.summary()
	if s.RunnableWait.N != 1 || s.RunnableWait.Total != 20 {
		t.Errorf("RunnableWait N=%d Total=%v; want one sample of 20ns", s.RunnableWait.N, s.RunnableWait.Total)
	}
	got := map[string]time.Duration{}
	for _, w := range s.TopWaits {
		got[w.Reason] = w.Total
	}
	if got["sync"] != 20 || got["sleep"] != 50 || got["chan receive"] != 10 {
		t.Errorf("waits = %v; want sync 20ns, sleep 50ns (open at the end), chan receive 10ns (closed by the exit)", got)
	}
}

// TestAccumulatorRanges covers the GC ranges: a range that was never begun is ignored, the non-GC ranges are not kept, a GC range is
// kept with its assist flag, and the table stops at maxEntries.
func TestAccumulatorRanges(t *testing.T) {
	t.Parallel()
	var a accumulator
	a.seen, a.first = true, 0
	a.endRange(exptrace.Range{Name: "GC mark assist"}, 10)
	a.openRanges = map[rangeKey]exptrace.Time{}
	a.openRanges[rangeKey{"unrelated", exptrace.ResourceID{}}] = 1
	a.endRange(exptrace.Range{Name: "unrelated"}, 5)
	a.openRanges[rangeKey{"GC mark assist", exptrace.ResourceID{}}] = 20
	a.endRange(exptrace.Range{Name: "GC mark assist"}, 50)
	if len(a.gc) != 1 || !a.gc[0].Assist || a.gc[0].Start != 20 || a.gc[0].End != 50 {
		t.Errorf("gc = %+v; want one assist range 20..50", a.gc)
	}
	a.openRanges[rangeKey{"GC incremental sweep", exptrace.ResourceID{}}] = 30
	a.endRange(exptrace.Range{Name: "GC incremental sweep"}, 40)
	a.openRanges[rangeKey{"stop-the-world (GC mark termination)", exptrace.ResourceID{}}] = 45
	a.endRange(exptrace.Range{Name: "stop-the-world (GC mark termination)"}, 47)
	if len(a.gc) != 2 {
		t.Errorf("gc = %+v; want the assist and the stop-the-world pause, without the background sweep", a.gc)
	}
	a.gc = make([]Range, maxEntries)
	a.openRanges[rangeKey{"GC concurrent mark phase", exptrace.ResourceID{}}] = 60
	a.endRange(exptrace.Range{Name: "GC concurrent mark phase"}, 70)
	if len(a.gc) != maxEntries {
		t.Errorf("len(gc) = %d; want the cap %d", len(a.gc), maxEntries)
	}
	if w := a.summary().Warning; !strings.Contains(w, "GC ranges not kept") {
		t.Errorf("Warning = %q; want the GC drop to be reported", w)
	}
}

// TestAddWaitPrunes fills the wait table past its cap: it stays within maxEntries, and the longest wait survives the pruning.
func TestAddWaitPrunes(t *testing.T) {
	t.Parallel()
	var a accumulator
	const total = maxEntries + 10
	for i := range total {
		a.wait(fmt.Sprintf("r%d", i), exptrace.Stack{}).Total = time.Duration(i + 1)
	}
	if len(a.waits) > maxEntries {
		t.Errorf("len(waits) = %d; want <= %d", len(a.waits), maxEntries)
	}
	if _, ok := a.waits[refWaitKey(fmt.Sprintf("r%d", total-1), nil)]; !ok {
		t.Error("the longest wait was pruned")
	}
	if a.evicted == 0 {
		t.Error("evicted = 0; want the pruning counted")
	}
	if w := a.summary().Warning; !strings.Contains(w, "evicted") {
		t.Errorf("Warning = %q; want it to say that entries were evicted", w)
	}
}

// TestPruneTableKeepsLargest: pruneTable keeps the waits with the largest totals and, among equal totals, the ones whose key sorts first;
// it drops the rest and returns how many it dropped. TestAddWaitPrunes cannot show it: the longest wait of that test is inserted after the
// last pruning, so a table that kept the shortest half would pass it (found in the review of BE-F5-015).
func TestPruneTableKeepsLargest(t *testing.T) {
	t.Parallel()
	tbl := map[string]*waitEntry{}
	for key, total := range map[string]time.Duration{"a": 5, "b": 9, "c": 5, "d": 1, "e": 5, "f": 7} {
		tbl[key] = &waitEntry{Wait: Wait{Reason: key, Total: total}, key: key}
	}
	if got := pruneTable(tbl, 3); got != 3 {
		t.Errorf("pruneTable dropped %d; want 3", got)
	}
	var kept []string
	for k := range tbl {
		kept = append(kept, k)
	}
	slices.Sort(kept)
	if want := []string{"a", "b", "f"}; !slices.Equal(kept, want) {
		t.Errorf("kept %v; want %v (totals 9, 7, and the first key of the three waits of 5)", kept, want)
	}
}

// TestOpenWaitsBounded: goroutines blocked beyond the table are not tracked and are counted, and the summary warns about them.
func TestOpenWaitsBounded(t *testing.T) {
	t.Parallel()
	var a accumulator
	a.seen, a.first, a.last = true, 0, 1000
	const extra = 5
	for i := range maxEntries + extra {
		a.goroutine(exptrace.GoID(i), exptrace.GoRunning, exptrace.GoWaiting, 10, "sync", exptrace.Stack{})
	}
	if len(a.open) != maxEntries || a.droppedOpen != extra {
		t.Errorf("open = %d, droppedOpen = %d; want %d and %d", len(a.open), a.droppedOpen, maxEntries, extra)
	}
	s := a.summary()
	if !strings.Contains(s.Warning, "not tracked") {
		t.Errorf("Warning = %q; want it to say that blocked goroutines were not tracked", s.Warning)
	}
	if got := s.TopWaits[0].Total; got != 990*maxEntries {
		t.Errorf("sync total = %v; want %d tracked goroutines blocked 990ns each", got, maxEntries)
	}
}

// TestRunnableBounded: runnable goroutines beyond the table are not tracked, and the count goes to the warning.
func TestRunnableBounded(t *testing.T) {
	t.Parallel()
	var a accumulator
	for i := range maxEntries + 2 {
		a.goroutine(exptrace.GoID(i), exptrace.GoNotExist, exptrace.GoRunnable, 1, "", exptrace.Stack{})
	}
	if a.droppedRunnable != 2 || len(a.runnableFrom) != maxEntries {
		t.Errorf("droppedRunnable = %d, runnableFrom = %d; want 2 and %d", a.droppedRunnable, len(a.runnableFrom), maxEntries)
	}
	if w := a.summary().Warning; !strings.Contains(w, "runnable goroutines not tracked") {
		t.Errorf("Warning = %q; want the runnable drop", w)
	}
}

// TestTopWaitsOrder: equal totals are ordered by reason and then stack, the same way on every call; runtime waits are left out.
func TestTopWaitsOrder(t *testing.T) {
	t.Parallel()
	var a accumulator
	a.seen, a.first, a.last = true, 0, 100
	for _, reason := range []string{"sync", "chan receive", "sleep"} {
		a.wait(reason, exptrace.Stack{}).Total = 50
	}
	a.wait("system goroutine wait", exptrace.Stack{}).Total = 500
	a.wait("GC mark assist wait for work", exptrace.Stack{}).Total = 400
	want := []string{"chan receive", "sleep", "sync"}
	for run := range 20 {
		s := a.summary()
		var got []string
		for _, w := range s.TopWaits {
			got = append(got, w.Reason)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("run %d: TopWaits = %v; want %v (runtime waits left out, ties by reason)", run, got, want)
		}
	}
}

// TestCopyFramesLimit: a stack longer than maxStackFrames is copied up to the limit, innermost first.
func TestCopyFramesLimit(t *testing.T) {
	t.Parallel()
	frames := make([]exptrace.StackFrame, maxStackFrames+3)
	for i := range frames {
		// Each frame needs its own PC: the table of a stack is keyed by it.
		frames[i] = exptrace.StackFrame{PC: uint64(i + 1), Func: fmt.Sprintf("f%d", i), File: "x.go", Line: uint64(i + 1)}
	}
	got := copyFrames(exptrace.MakeStack(frames))
	if len(got) != maxStackFrames || got[0].Function != "f0" || got[0].Line != 1 {
		t.Errorf("copyFrames = %d frames, first %+v; want %d frames starting at f0", len(got), got[0], maxStackFrames)
	}
	if none := copyFrames(exptrace.Stack{}); len(none) != 0 {
		t.Errorf("copyFrames of the zero stack = %v; want none", none)
	}
}

// TestQuantileClamps: q outside [0, 1] is clamped, and the first bucket is used for q = 0; the overflow bucket is kept.
func TestQuantileClamps(t *testing.T) {
	t.Parallel()
	var h Histogram
	h.add(time.Microsecond)
	h.add(20 * time.Second)
	if got := h.Quantile(-1); got != time.Microsecond {
		t.Errorf("Quantile(-1) = %v; want 1µs", got)
	}
	if got := h.Quantile(2); got != 20*time.Second {
		t.Errorf("Quantile(2) = %v; want the maximum 20s", got)
	}
	if h.Max != 20*time.Second || h.N != 2 {
		t.Errorf("Max = %v, N = %d; want 20s, 2", h.Max, h.N)
	}
	// A histogram whose counts do not add up to N never reaches the target: the quantile is then the maximum.
	short := Histogram{Buckets: histBounds, Counts: make([]int64, len(histBounds)+1), Max: 7 * time.Millisecond, N: 5}
	if got := short.Quantile(0.5); got != 7*time.Millisecond {
		t.Errorf("Quantile on counts short of N = %v; want the maximum 7ms", got)
	}
}

// TestQuantileNotAboveMax: a quantile never passes the largest sample. A single 1.0017 s sample falls in the bucket up to 10 s, and
// the quantile must still be its own maximum, not the bound of the bucket (BE-F5-013, item 3).
func TestQuantileNotAboveMax(t *testing.T) {
	t.Parallel()
	var h Histogram
	h.add(1001683904 * time.Nanosecond)
	for _, q := range []float64{0, 0.5, 0.99, 1} {
		if got := h.Quantile(q); got > h.Max {
			t.Errorf("Quantile(%v) = %v; want at most Max %v", q, got, h.Max)
		}
	}
}

// TestTopRunnable covers the table of the runnable waits (BE-F5-013): a wait that ends in running is charged to the stack of the
// transition that made the goroutine runnable; one that starts from waiting takes the stack of the block that ends there; a wait with
// no stack, with only runtime frames, or of the runtime, stays in the histogram and out of the table.
func TestTopRunnable(t *testing.T) {
	t.Parallel()
	user := exptrace.MakeStack([]exptrace.StackFrame{{Func: "example.com/app.F", File: "a.go", Line: 3}})
	rt := exptrace.MakeStack([]exptrace.StackFrame{{Func: "runtime.gopark", File: "p.go", Line: 1}})
	var a accumulator
	a.seen, a.first, a.last = true, 0, 1000
	a.goroutine(1, exptrace.GoRunning, exptrace.GoRunnable, 10, "preempted", user)
	a.goroutine(1, exptrace.GoRunnable, exptrace.GoRunning, 30, "", exptrace.Stack{})
	a.goroutine(2, exptrace.GoRunning, exptrace.GoWaiting, 40, "sync", user)
	a.goroutine(2, exptrace.GoWaiting, exptrace.GoRunnable, 60, "", exptrace.Stack{})
	a.goroutine(2, exptrace.GoRunnable, exptrace.GoRunning, 70, "", exptrace.Stack{})
	a.goroutine(3, exptrace.GoNotExist, exptrace.GoRunnable, 100, "", exptrace.Stack{})
	a.goroutine(3, exptrace.GoRunnable, exptrace.GoRunning, 150, "", exptrace.Stack{})
	a.goroutine(4, exptrace.GoRunning, exptrace.GoRunnable, 200, "preempted", rt)
	a.goroutine(4, exptrace.GoRunnable, exptrace.GoRunning, 230, "", exptrace.Stack{})
	a.goroutine(5, exptrace.GoRunning, exptrace.GoRunnable, 300, "system goroutine wait", user)
	a.goroutine(5, exptrace.GoRunnable, exptrace.GoRunning, 340, "", exptrace.Stack{})
	// A runtime block with a user stack that wakes up: the reason comes from the block, so the runtime filter drops it.
	a.goroutine(6, exptrace.GoRunning, exptrace.GoWaiting, 400, "system goroutine wait", user)
	a.goroutine(6, exptrace.GoWaiting, exptrace.GoRunnable, 420, "", exptrace.Stack{})
	a.goroutine(6, exptrace.GoRunnable, exptrace.GoRunning, 430, "", exptrace.Stack{})
	s := a.summary()
	// The wait of goroutine 4 (runtime.gopark, the runtime's own) is left out of RunnableWait (BE-F5-014): 5 waits, 130ns.
	if s.RunnableWait.N != 5 || s.RunnableWait.Total != 130 {
		t.Errorf("RunnableWait N=%d Total=%v; want 5 program waits totalling 130ns, the ones with no stack included", s.RunnableWait.N, s.RunnableWait.Total)
	}
	if len(s.TopRunnable) != 2 {
		t.Fatalf("TopRunnable = %+v; want 2 entries: the program's two waits with a user stack", s.TopRunnable)
	}
	if w := s.TopRunnable[0]; w.Reason != "preempted" || w.Total != 20 || w.Count != 1 || len(w.Stack) != 1 || w.Stack[0].Function != "example.com/app.F" {
		t.Errorf("TopRunnable[0] = %+v; want the preempted wait of 20ns with the user stack", w)
	}
	if w := s.TopRunnable[1]; w.Reason != "sync" || w.Total != 10 || w.Count != 1 || len(w.Stack) != 1 || w.Stack[0].Function != "example.com/app.F" {
		t.Errorf("TopRunnable[1] = %+v; want the wait of 10ns from the block, with the blocked stack and reason", w)
	}
	if len(s.TopWaits) != 1 || s.TopWaits[0].Reason != "sync" {
		t.Errorf("TopWaits = %+v; want only the blocked wait sync, unchanged", s.TopWaits)
	}
}

// runnableOnce makes goroutine id ready at start with a stack of fn and running again after d, so that the wait lands in the table of
// the runnable waits under that stack.
func runnableOnce(a *accumulator, id exptrace.GoID, fn string, start exptrace.Time, d time.Duration) {
	st := exptrace.MakeStack([]exptrace.StackFrame{{Func: fn, File: "f.go", Line: 1}})
	a.goroutine(id, exptrace.GoRunning, exptrace.GoRunnable, start, "preempted", st)
	a.goroutine(id, exptrace.GoRunnable, exptrace.GoRunning, start+exptrace.Time(d), "", exptrace.Stack{})
}

// TestRunnableTableBounded fills the table of the runnable waits past its cap (RFC-0008 §3, §5 R5): it stays within maxEntries, the
// longest wait survives the pruning, the evictions are counted, and the Warning says so in words of its own, apart from the blocked table.
func TestRunnableTableBounded(t *testing.T) {
	t.Parallel()
	var a accumulator
	a.seen, a.first, a.last = true, 0, 1<<40
	const total = maxEntries + 10
	for i := range total {
		runnableOnce(&a, 1, fmt.Sprintf("example.com/app.F%d", i), exptrace.Time(i)*1000, time.Duration(i+1))
	}
	if len(a.runWaits) > maxEntries {
		t.Errorf("len(runWaits) = %d; want <= %d", len(a.runWaits), maxEntries)
	}
	if a.evictedRun == 0 || a.evicted != 0 {
		t.Errorf("evictedRun = %d, evicted = %d; want the runnable evictions counted and the blocked table untouched", a.evictedRun, a.evicted)
	}
	s := a.summary()
	if !strings.Contains(s.Warning, "runnable wait entries evicted") {
		t.Errorf("Warning = %q; want it to say that runnable wait entries were evicted", s.Warning)
	}
	if len(s.TopRunnable) != topWaitCount || s.TopRunnable[0].Stack[0].Function != fmt.Sprintf("example.com/app.F%d", total-1) {
		t.Errorf("TopRunnable has %d entries, first %+v; want %d, the longest wait first", len(s.TopRunnable), s.TopRunnable[0], topWaitCount)
	}
}

// TestTopRunnableRuntimeBeforeCut: the waits of the runtime leave the table before the cut of topWaitCount, so 25 runtime-only waits,
// each longer than the program's, do not push the program's wait out of TopRunnable (RFC-0008 §10.1, 2026-12-01).
func TestTopRunnableRuntimeBeforeCut(t *testing.T) {
	t.Parallel()
	var a accumulator
	a.seen, a.first, a.last = true, 0, 1<<40
	for i := range topWaitCount + 5 {
		runnableOnce(&a, exptrace.GoID(i), fmt.Sprintf("runtime.worker%d", i), exptrace.Time(i)*1000, 500*time.Nanosecond)
	}
	runnableOnce(&a, 99, "main.work", 1<<20, 5*time.Nanosecond)
	s := a.summary()
	if len(s.TopRunnable) != 1 || s.TopRunnable[0].Stack[0].Function != "main.work" {
		t.Fatalf("TopRunnable = %+v; want only main.work, the runtime-only waits left out before the cut", s.TopRunnable)
	}
}

// gEvt is one goroutine transition of the tests of RunnableWait: the goroutine, its states, the time, the reason and the stack
// (function names, innermost first). A nil stack is the transition with no stack.
type gEvt struct {
	id       exptrace.GoID
	from, to exptrace.GoState
	at       exptrace.Time
	reason   string
	st       []string
}

// frames makes stack frames of the function names, innermost first.
func frames(names ...string) []exptrace.StackFrame {
	out := make([]exptrace.StackFrame, len(names))
	for i, n := range names {
		// MakeStack identifies frames by PC: without a PC of their own every frame would collapse into the last one's function.
		out[i] = exptrace.StackFrame{PC: uint64(i + 1), Func: n, File: "f.go", Line: uint64(i + 1)}
	}
	return out
}

// feed applies the transitions to a, in order, on a summary that sees the trace from 0 to 1<<40.
func feed(a *accumulator, evs []gEvt) {
	a.seen, a.first, a.last = true, 0, 1<<40
	for _, e := range evs {
		var st exptrace.Stack
		if e.st != nil {
			st = exptrace.MakeStack(frames(e.st...))
		}
		a.goroutine(e.id, e.from, e.to, e.at, e.reason, st)
	}
}

// TestRunnableWaitProgramOnly: RunnableWait holds the waits of the goroutines of the program only. A goroutine is the runtime's when
// the stack that classifies it (its own transition's, not copyFrames' 12 frames) has a runtime entry (RFC-0008 §10.1, BE-F5-014).
// Each case names the transitions of one goroutine and the N and Total that RunnableWait must hold after them.
func TestRunnableWaitProgramOnly(t *testing.T) {
	t.Parallel()
	deep := append(slices.Repeat([]string{"main.f"}, 19), "runtime.bgsweep")
	deep128 := append(slices.Repeat([]string{"main.f"}, 127), "runtime.bgsweep")
	cases := []struct {
		name  string
		evs   []gEvt
		wantN int64
		total time.Duration
	}{
		{"G1 creation by the runtime's new stack is not counted", []gEvt{
			{1, exptrace.GoNotExist, exptrace.GoRunnable, 0, "", []string{"runtime.(*traceAdvancerState).start.func1"}},
			{1, exptrace.GoRunnable, exptrace.GoRunning, 30, "", nil}}, 0, 0},
		{"G2 creation by a program function is counted", []gEvt{
			{2, exptrace.GoNotExist, exptrace.GoRunnable, 0, "", []string{"main.work"}},
			{2, exptrace.GoRunnable, exptrace.GoRunning, 5, "", nil}}, 1, 5},
		{"G3 preempted with runtime root bgsweep is not counted", []gEvt{
			{3, exptrace.GoRunning, exptrace.GoRunnable, 10, "preempted", []string{"runtime.goschedIfBusy", "runtime.bgsweep"}},
			{3, exptrace.GoRunnable, exptrace.GoRunning, 40, "", nil}}, 0, 0},
		{"G4 runtime/trace reader is not counted", []gEvt{
			{4, exptrace.GoNotExist, exptrace.GoRunnable, 0, "", []string{"runtime/trace.(*traceMultiplexer).startLocked.func1"}},
			{4, exptrace.GoRunnable, exptrace.GoRunning, 20, "", nil}}, 0, 0},
		{"G5 runtime.main is the program's", []gEvt{
			{5, exptrace.GoRunning, exptrace.GoRunnable, 0, "preempted", []string{"main.f", "runtime.main"}},
			{5, exptrace.GoRunnable, exptrace.GoRunning, 30, "", nil}}, 1, 30},
		{"G6 runtime.corostart is the program's", []gEvt{
			{6, exptrace.GoNotExist, exptrace.GoRunnable, 0, "", []string{"runtime.corostart"}},
			{6, exptrace.GoRunnable, exptrace.GoRunning, 30, "", nil}}, 1, 30},
		{"G7 runtime.runFinalizers is the program's", []gEvt{
			{7, exptrace.GoNotExist, exptrace.GoRunnable, 0, "", []string{"runtime.runFinalizers"}},
			{7, exptrace.GoRunnable, exptrace.GoRunning, 30, "", nil}}, 1, 30},
		{"G8 runtime.runCleanups is the program's", []gEvt{
			{8, exptrace.GoNotExist, exptrace.GoRunnable, 0, "", []string{"runtime.runCleanups"}},
			{8, exptrace.GoRunnable, exptrace.GoRunning, 30, "", nil}}, 1, 30},
		{"G9 runtime.handleAsyncEvent is the program's", []gEvt{
			{9, exptrace.GoNotExist, exptrace.GoRunnable, 0, "", []string{"runtime.handleAsyncEvent"}},
			{9, exptrace.GoRunnable, exptrace.GoRunning, 30, "", nil}}, 1, 30},
		{"G10 no stack until the end of the trace is counted at the end", []gEvt{
			{10, exptrace.GoUndetermined, exptrace.GoRunnable, 0, "", nil},
			{10, exptrace.GoRunnable, exptrace.GoRunning, 9, "", nil}}, 1, 9},
		{"G10b pending wait is dropped when the stack says runtime", []gEvt{
			{11, exptrace.GoUndetermined, exptrace.GoWaiting, 0, "", nil},
			{11, exptrace.GoWaiting, exptrace.GoRunnable, 10, "", nil},
			{11, exptrace.GoRunnable, exptrace.GoRunning, 40, "", nil},
			{11, exptrace.GoRunning, exptrace.GoWaiting, 50, "", []string{"runtime.gopark", "runtime.bgscavenge"}}}, 0, 0},
		{"G10c pending wait is counted when the stack says program", []gEvt{
			{12, exptrace.GoUndetermined, exptrace.GoWaiting, 0, "", nil},
			{12, exptrace.GoWaiting, exptrace.GoRunnable, 10, "", nil},
			{12, exptrace.GoRunnable, exptrace.GoRunning, 40, "", nil},
			{12, exptrace.GoRunning, exptrace.GoWaiting, 50, "", []string{"main.w"}}}, 1, 30},
		{"G11 root is the last frame of the whole stack, not of the 12 copied", []gEvt{
			{13, exptrace.GoRunning, exptrace.GoRunnable, 0, "preempted", deep},
			{13, exptrace.GoRunnable, exptrace.GoRunning, 40, "", nil}}, 0, 0},
		{"G11 control: a 20-frame stack with a program root counts", []gEvt{
			{14, exptrace.GoRunning, exptrace.GoRunnable, 0, "preempted", append(slices.Repeat([]string{"main.f"}, 19), "main.work")},
			{14, exptrace.GoRunnable, exptrace.GoRunning, 40, "", nil}}, 1, 40},
		{"G11b a stack of 128 frames does not classify: the pending wait waits for the end", []gEvt{
			{15, exptrace.GoUndetermined, exptrace.GoRunnable, 0, "", nil},
			{15, exptrace.GoRunnable, exptrace.GoRunning, 10, "", nil},
			{15, exptrace.GoRunning, exptrace.GoRunnable, 20, "preempted", deep128},
			{15, exptrace.GoRunnable, exptrace.GoRunning, 30, "", nil}}, 2, 20},
		{"G12 a runtime goroutine stays out when its later stacks have the same root", []gEvt{
			{16, exptrace.GoNotExist, exptrace.GoRunnable, 0, "", []string{"runtime.bgsweep"}},
			{16, exptrace.GoRunnable, exptrace.GoRunning, 5, "", nil},
			{16, exptrace.GoRunning, exptrace.GoRunnable, 10, "preempted", []string{"runtime.goschedIfBusy", "runtime.bgsweep"}},
			{16, exptrace.GoRunnable, exptrace.GoRunning, 40, "", nil}}, 0, 0},
		{"G13 a pending goroutine that ends with no stack is counted", []gEvt{
			{17, exptrace.GoUndetermined, exptrace.GoRunnable, 0, "", nil},
			{17, exptrace.GoRunnable, exptrace.GoRunning, 9, "", nil},
			{17, exptrace.GoRunning, exptrace.GoNotExist, 20, "", nil}}, 1, 9},
		{"G13 a runtime goroutine that ends leaves the set and its wait is not counted", []gEvt{
			{18, exptrace.GoNotExist, exptrace.GoRunnable, 0, "", []string{"runtime.bgsweep"}},
			{18, exptrace.GoRunnable, exptrace.GoRunning, 5, "", nil},
			{18, exptrace.GoRunning, exptrace.GoNotExist, 10, "", nil}}, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var a accumulator
			feed(&a, tc.evs)
			s := a.summary()
			if s.RunnableWait.N != tc.wantN || s.RunnableWait.Total != tc.total {
				t.Errorf("RunnableWait N=%d Total=%v; want N=%d Total=%v", s.RunnableWait.N, s.RunnableWait.Total, tc.wantN, tc.total)
			}
		})
	}
}

// TestRuntimeGoroutineLeavesSet: a runtime goroutine leaves the set when it ends (GoNotExist), so the set holds no entry after the
// trace (RFC-0008 §10.1, BE-F5-014, G13).
func TestRuntimeGoroutineLeavesSet(t *testing.T) {
	t.Parallel()
	var a accumulator
	feed(&a, []gEvt{
		{18, exptrace.GoNotExist, exptrace.GoRunnable, 0, "", []string{"runtime.bgsweep"}},
		{18, exptrace.GoRunnable, exptrace.GoRunning, 5, "", nil},
		{18, exptrace.GoRunning, exptrace.GoNotExist, 10, "", nil}})
	if len(a.runtimeSet) != 0 {
		t.Errorf("runtimeSet holds %d goroutines after GoNotExist; want none", len(a.runtimeSet))
	}
}

// TestRuntimeGoroutineStacklessStatus: a runtime goroutine that shows a stackless status again, in a new generation, does not open a
// pending entry: it is still the runtime's, and its waits are left out (RFC-0008 §10.1, BE-F5-014).
func TestRuntimeGoroutineStacklessStatus(t *testing.T) {
	t.Parallel()
	var a accumulator
	feed(&a, []gEvt{
		{19, exptrace.GoNotExist, exptrace.GoRunnable, 0, "", []string{"runtime.bgsweep"}},
		{19, exptrace.GoRunnable, exptrace.GoRunning, 5, "", nil},
		{19, exptrace.GoUndetermined, exptrace.GoRunnable, 10, "", nil},
		{19, exptrace.GoRunnable, exptrace.GoRunning, 20, "", nil}})
	pending := len(a.pending) // before summary, which flushes the pending entries
	s := a.summary()
	if pending != 0 || a.droppedPending != 0 || s.RunnableWait.N != 0 {
		t.Errorf("pending=%d droppedPending=%d N=%d; want no pending entry and no wait counted for the runtime goroutine",
			pending, a.droppedPending, s.RunnableWait.N)
	}
}

// TestPendingKeptOnSecondStacklessStatus: a pending goroutine that shows a stackless status again keeps its entry and its waits, and the
// waits are counted at the end of the trace, because nothing classified the goroutine (RFC-0008 §10.1, BE-F5-014).
func TestPendingKeptOnSecondStacklessStatus(t *testing.T) {
	t.Parallel()
	var a accumulator
	feed(&a, []gEvt{
		{30, exptrace.GoUndetermined, exptrace.GoRunnable, 0, "", nil},
		{30, exptrace.GoRunnable, exptrace.GoRunning, 5, "", nil},
		{30, exptrace.GoUndetermined, exptrace.GoRunnable, 10, "", nil},
		{30, exptrace.GoRunnable, exptrace.GoRunning, 20, "", nil}})
	pending, waits := len(a.pending), a.pendingWaits // before summary, which flushes the pending entries
	s := a.summary()
	if pending != 1 || waits != 2 || a.droppedPending != 0 || s.RunnableWait.N != 2 {
		t.Errorf("pending=%d waits=%d droppedPending=%d N=%d; want 1 entry with 2 waits, none dropped, N=2",
			pending, waits, a.droppedPending, s.RunnableWait.N)
	}
}

// TestSystemEntry: the identity of a goroutine by its entry function (RFC-0008 §10.1, BE-F5-014): the runtime and the trace reader are
// the runtime's, except the five functions that the runtime runs for the user.
func TestSystemEntry(t *testing.T) {
	t.Parallel()
	for fn, want := range map[string]bool{
		"runtime.gcBgMarkWorker":                              true,
		"runtime.bgsweep":                                     true,
		"runtime.(*traceAdvancerState).start.func1":           true,
		"runtime/trace.(*traceMultiplexer).startLocked.func1": true,
		"runtime.main":                                        false,
		"runtime.corostart":                                   false,
		"runtime.handleAsyncEvent":                            false,
		"runtime.runFinalizers":                               false,
		"runtime.runCleanups":                                 false,
		"main.work":                                           false,
		"example.com/runtime.F":                               false,
	} {
		if got := systemEntry(fn); got != want {
			t.Errorf("systemEntry(%q) = %v; want %v", fn, got, want)
		}
	}
}

// TestGoroutineTableBounded: the set of the runtime goroutines and the table of the pending waits are bounded by maxEntries, and each
// refusal is counted in the Warning (RFC-0008 §3, §5 R5; PR #99 M2). Five thousand program goroutines leave no entry behind, and a
// runtime goroutine after them is not counted.
func TestGoroutineTableBounded(t *testing.T) {
	t.Parallel()
	t.Run("program goroutines are not stored and the runtime one leaves the histogram", func(t *testing.T) {
		t.Parallel()
		var a accumulator
		for i := range 5000 {
			id := exptrace.GoID(i)
			feed(&a, []gEvt{{id, exptrace.GoNotExist, exptrace.GoRunnable, exptrace.Time(i), "", []string{"main.w"}},
				{id, exptrace.GoRunnable, exptrace.GoRunning, exptrace.Time(i) + 1, "", nil}})
		}
		feed(&a, []gEvt{{5000, exptrace.GoNotExist, exptrace.GoRunnable, 6000, "", []string{"runtime.bgscavenge"}},
			{5000, exptrace.GoRunnable, exptrace.GoRunning, 6000 + exptrace.Time(30*time.Millisecond), "", nil}})
		s := a.summary()
		if s.RunnableWait.N != 5000 || len(a.runtimeSet) != 1 || len(a.pending) != 0 || s.Warning != "" {
			t.Errorf("N=%d set=%d pending=%d Warning=%q; want N=5000, one runtime goroutine, no pending entries and no Warning",
				s.RunnableWait.N, len(a.runtimeSet), len(a.pending), s.Warning)
		}
	})
	t.Run("runtime goroutines beyond maxEntries are counted and warned", func(t *testing.T) {
		t.Parallel()
		var a accumulator
		for i := range maxEntries + 10 {
			feed(&a, []gEvt{{exptrace.GoID(i), exptrace.GoNotExist, exptrace.GoRunnable, exptrace.Time(i), "", []string{"runtime.bgsweep"}},
				{exptrace.GoID(i), exptrace.GoRunnable, exptrace.GoRunning, exptrace.Time(i) + 1, "", nil}})
		}
		s := a.summary()
		if len(a.runtimeSet) != maxEntries || a.droppedRuntime != 10 || s.RunnableWait.N != 10 {
			t.Errorf("set=%d dropped=%d N=%d; want set %d, 10 dropped and their 10 waits counted", len(a.runtimeSet), a.droppedRuntime, s.RunnableWait.N, maxEntries)
		}
		if !strings.Contains(s.Warning, "10 runtime goroutine transitions not tracked") {
			t.Errorf("Warning = %q; want the count of the runtime goroutines not tracked", s.Warning)
		}
	})
	t.Run("pending waits beyond maxEntries are counted at once and warned", func(t *testing.T) {
		t.Parallel()
		var a accumulator
		evs := []gEvt{{1, exptrace.GoUndetermined, exptrace.GoRunnable, 0, "", nil}}
		for i := range maxEntries + 10 {
			evs = append(evs, gEvt{1, exptrace.GoRunning, exptrace.GoRunnable, exptrace.Time(i) * 10, "", nil},
				gEvt{1, exptrace.GoRunnable, exptrace.GoRunning, exptrace.Time(i)*10 + 1, "", nil})
		}
		feed(&a, evs)
		s := a.summary()
		if s.RunnableWait.N != maxEntries+10 || a.countedNow != 10 {
			t.Errorf("N=%d countedNow=%d; want every wait counted, 10 of them at once", s.RunnableWait.N, a.countedNow)
		}
		if !strings.Contains(s.Warning, "10 pending waits counted at once") {
			t.Errorf("Warning = %q; want the pending waits counted at once", s.Warning)
		}
	})
	t.Run("pending goroutines beyond maxEntries are not kept pending and warned", func(t *testing.T) {
		t.Parallel()
		var a accumulator
		for i := range maxEntries + 3 {
			feed(&a, []gEvt{{exptrace.GoID(i), exptrace.GoUndetermined, exptrace.GoRunnable, exptrace.Time(i), "", nil},
				{exptrace.GoID(i), exptrace.GoRunnable, exptrace.GoRunning, exptrace.Time(i) + 1, "", nil}})
		}
		s := a.summary()
		if a.droppedPending != 3 || s.RunnableWait.N != maxEntries+3 {
			t.Errorf("droppedPending=%d N=%d; want 3 goroutines not kept pending and all waits counted", a.droppedPending, s.RunnableWait.N)
		}
		if !strings.Contains(s.Warning, "3 goroutines not kept pending") {
			t.Errorf("Warning = %q; want the goroutines not kept pending", s.Warning)
		}
	})
}

// update rewrites the golden summaries of TestSummaryGolden from the code as it is. It is set only when the summary changes on purpose,
// and the change then goes in the PR with its reason (RFC-0008 §10.1, BE-F5-015).
var update = flag.Bool("update", false, "rewrite the golden summaries of TestSummaryGolden")

// TestSummaryGolden compares the whole Summary of each recorded trace, as JSON, with its golden file under testdata/golden (BE-F5-015).
// The traces are the Go 1.26 and 1.27 fixtures of tracex that are not damaged (hotpath and mutex-hot) and the recorded traces of
// detector/rt for the same versions. It catches a change in the content or in the order of TopWaits, TopRunnable and GCRanges, and
// in the sort of the waits by total. It does not catch a change in the bytes of a key that keeps the same order: the bytes of appendWaitKey
// are checked by TestAppendWaitKeyMatchesReference, and the use of the key by TestScratchNoAliasing and TestReadyKeyReused. Run with
// -update only to regenerate the goldens on purpose.
func TestSummaryGolden(t *testing.T) {
	type fixture struct{ ver, name, path string }
	var fixtures []fixture
	for _, ver := range []string{"go1.26", "go1.27"} {
		for _, name := range []string{"hotpath.trace", "mutex-hot.trace"} {
			fixtures = append(fixtures, fixture{ver, name, filepath.Join("testdata", ver, name)})
		}
		recs, err := filepath.Glob(filepath.Join("..", "detector", "rt", "testdata", "recorded", ver, "*.trace"))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range recs {
			fixtures = append(fixtures, fixture{ver, filepath.Base(p), p})
		}
	}
	for _, f := range fixtures {
		t.Run(f.ver+"/"+f.name, func(t *testing.T) {
			t.Parallel() // no heap measure here; safe only while the TestConstantMemory* tests stay sequential (top-level, no t.Parallel)
			data, err := os.ReadFile(f.path)
			if err != nil {
				t.Fatal(err)
			}
			s, err := Summarize(context.Background(), bytes.NewReader(data))
			if err != nil {
				t.Fatalf("Summarize(%s): %v", f.path, err)
			}
			got, err := json.MarshalIndent(s, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, '\n')
			golden := filepath.Join("testdata", "golden", f.ver+"-"+strings.TrimSuffix(f.name, ".trace")+".json")
			if *update {
				if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(golden, got, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("golden %s: %v (run with -update once, on purpose)", golden, err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("Summarize(%s) differs from %s", f.path, golden)
			}
		})
	}
}
