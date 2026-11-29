// File runner_test.go checks the asynchronous session runner: it returns at once, ends in the six states of RFC-0002 §6,
// keeps the profiles of a failed session, refuses a second session while one runs, stops on Cancel and leaves no goroutine
// behind (RFC-0009 §5 R2, ADR-0006, BE-F2-001).

package httpapi

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
)

// fakeService is a Service whose Session blocks until release is closed or its context ends, then returns res. It sends the
// context of each call on ctxs, so a test knows the session has started. A non-nil panicV makes Session panic.
type fakeService struct {
	ctxs    chan context.Context
	release chan struct{}
	res     Result
	panicV  any
}

// newFake returns a fakeService that returns res once released.
func newFake(res Result) *fakeService {
	return &fakeService{ctxs: make(chan context.Context, 8), release: make(chan struct{}), res: res}
}

// Session implements Service for the fake.
func (f *fakeService) Session(ctx context.Context, _ collector.Recipe, _ Meta) Result {
	f.ctxs <- ctx
	if f.panicV != nil {
		panic(f.panicV)
	}
	select {
	case <-f.release:
	case <-ctx.Done():
	}
	return f.res
}

// testRecipe is a recipe with a window of 10 s and a pair gap of 2 s.
var testRecipe = collector.Recipe{Name: "test", Window: 10 * time.Second, PairGap: 2 * time.Second}

// newTestRunner returns a runner over svc with a store that keeps five sessions; busy is what the collector reports.
func newTestRunner(svc Service, busy bool) (*runner, Store) {
	store := NewMemStore(5, 64<<20)
	return newRunner(svc, store, func() bool { return busy }), store
}

// TestStartReturnsAtOnce: Start returns an identifier while the Service is still blocked, and the entry is collecting.
func TestStartReturnsAtOnce(t *testing.T) {
	f := newFake(Result{})
	r, store := newTestRunner(f, false)
	// The Service blocks until release, so a Start that returned proves it does not wait for the session; no clock is needed.
	id, err := r.Start(testRecipe, Meta{Actor: "ana"})
	if err != nil {
		t.Fatal(err)
	}
	<-f.ctxs
	e, ok := store.Get(id)
	if !ok || e.State != report.StateCollecting || e.Actor != "ana" || e.Recipe != "test" {
		t.Fatalf("Get(%q) = %+v, %v; want a collecting entry for actor ana", id, e, ok)
	}
	close(f.release)
	r.Wait()
}

// TestDone: a released Service with a report ends the session in done, with the report, the profiles and FinishedAt.
func TestDone(t *testing.T) {
	f := newFake(Result{Report: &report.Report{SchemaVersion: report.SchemaVersion},
		Raw: []collector.Raw{{Kind: report.KindCPU, Data: []byte{1}}}})
	close(f.release)
	r, store := newTestRunner(f, false)
	id, err := r.Start(testRecipe, Meta{})
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	e, _ := store.Get(id)
	if e.State != report.StateDone || e.Report == nil || len(e.Raw) != 1 || e.FinishedAt.IsZero() || e.Err != "" {
		t.Fatalf("entry = %+v; want done with report, one profile, FinishedAt and no error", e)
	}
}

// TestFailed: a Service error ends the session in failed with the error text, and the profiles it had collected are kept.
func TestFailed(t *testing.T) {
	f := newFake(Result{Err: errors.New("boom"), Raw: []collector.Raw{{Kind: report.KindHeap, Data: []byte{1, 2}}}})
	close(f.release)
	r, store := newTestRunner(f, false)
	id, _ := r.Start(testRecipe, Meta{})
	r.Wait()
	e, _ := store.Get(id)
	if e.State != report.StateFailed || e.Err != "boom" || len(e.Raw) != 1 {
		t.Fatalf("entry = %+v; want failed with Err boom and the one profile kept", e)
	}
}

// TestBusy: when the collector reports a session running, Start returns ErrBusy and creates no entry.
func TestBusy(t *testing.T) {
	f := newFake(Result{})
	r, store := newTestRunner(f, true)
	id, err := r.Start(testRecipe, Meta{})
	if !errors.Is(err, collector.ErrBusy) || id != "" {
		t.Fatalf("Start() = %q, %v; want ErrBusy and no identifier", id, err)
	}
	if n := len(store.List()); n != 0 {
		t.Fatalf("store has %d entries after a refused Start, want 0", n)
	}
}

// TestBusyFromService: when the Service itself returns ErrBusy (the collector slot was taken after Start), the session is failed.
func TestBusyFromService(t *testing.T) {
	f := newFake(Result{Err: collector.ErrBusy})
	close(f.release)
	r, store := newTestRunner(f, false)
	id, err := r.Start(testRecipe, Meta{})
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	e, _ := store.Get(id)
	if e.State != report.StateFailed || e.Err != collector.ErrBusy.Error() {
		t.Fatalf("entry = %+v; want failed with the ErrBusy text", e)
	}
}

// TestStartIDError: a failing random source stops Start before any session starts.
func TestStartIDError(t *testing.T) {
	saved := randRead
	randRead = func([]byte) (int, error) { return 0, errors.New("no entropy") }
	defer func() { randRead = saved }()
	f := newFake(Result{})
	r, store := newTestRunner(f, false)
	if _, err := r.Start(testRecipe, Meta{}); err == nil {
		t.Fatal("Start() returned no error with a failing random source")
	}
	if n := len(store.List()); n != 0 {
		t.Fatalf("store has %d entries, want 0", n)
	}
}

// TestDetachedContext: the Service context is alive after Start has returned, even when the goroutine that called Start is gone.
// Start takes no caller context (RFC-0009 §10.1), so detachment comes from the signature; this test checks the consequence.
func TestDetachedContext(t *testing.T) {
	f := newFake(Result{})
	r, _ := newTestRunner(f, false)
	done := make(chan struct{})
	go func() {
		_, _ = r.Start(testRecipe, Meta{})
		close(done)
	}()
	<-done
	ctx := <-f.ctxs
	if err := ctx.Err(); err != nil {
		t.Fatalf("session context ended on its own: %v", err)
	}
	close(f.release)
	r.Wait()
}

// TestDeadline: the session context ends at Window + PairGap + 30 s after Start (RFC-0009 §5 R2).
func TestDeadline(t *testing.T) {
	f := newFake(Result{})
	r, _ := newTestRunner(f, false)
	before := time.Now()
	if _, err := r.Start(testRecipe, Meta{}); err != nil {
		t.Fatal(err)
	}
	after := time.Now()
	ctx := <-f.ctxs
	dl, ok := ctx.Deadline()
	if !ok {
		t.Fatal("session context has no deadline")
	}
	// The deadline is taken inside Start, so it lies in [before, after] + 42 s whatever the load (window 10 s + pair gap 2 s + 30 s).
	const want = 42 * time.Second
	if dl.Before(before.Add(want)) || dl.After(after.Add(want)) {
		t.Fatalf("deadline %v, want within [%v, %v]", dl, before.Add(want), after.Add(want))
	}
	close(f.release)
	r.Wait()
}

// TestCancel: Cancel stops a running session, which ends in canceled; a second Cancel on the finished id reports false.
func TestCancel(t *testing.T) {
	f := newFake(Result{Err: context.Canceled}) // a Service that honours the cancel returns the context error
	r, store := newTestRunner(f, false)
	id, _ := r.Start(testRecipe, Meta{})
	<-f.ctxs
	if !r.Cancel(id) {
		t.Fatal("Cancel of a running session = false")
	}
	r.Wait()
	e, _ := store.Get(id)
	if e.State != report.StateCanceled {
		t.Fatalf("state = %s after Cancel, want canceled", e.State)
	}
	if e.Err != "" {
		t.Fatalf("Err = %q for a canceled session, want empty: DER-02 §2 sets error only when failed", e.Err)
	}
	if r.Cancel(id) {
		t.Fatal("Cancel of a finished session = true")
	}
}

// TestGoroutineEnds: after Wait, the number of goroutines is back to its value before Start (ADR-0006).
func TestGoroutineEnds(t *testing.T) {
	before := runtime.NumGoroutine()
	f := newFake(Result{})
	r, _ := newTestRunner(f, false)
	if _, err := r.Start(testRecipe, Meta{}); err != nil {
		t.Fatal(err)
	}
	<-f.ctxs
	close(f.release)
	r.Wait()
	// The goroutine has called Done but may still be on its way out; under load the scheduler can take longer than a fixed number of
	// yields, so the wait has a deadline instead (the test failed once, under load, with Gosched only).
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline) && runtime.NumGoroutine() > before; {
		time.Sleep(5 * time.Millisecond)
	}
	if n := runtime.NumGoroutine(); n > before {
		t.Fatalf("goroutines = %d after the session, want %d (no session goroutine left)", n, before)
	}
}

// TestPanicInService: a panic in the Service ends the session in failed with the panic text; the test process lives on.
func TestPanicInService(t *testing.T) {
	f := newFake(Result{})
	f.panicV = "boom"
	r, store := newTestRunner(f, false)
	id, _ := r.Start(testRecipe, Meta{})
	r.Wait()
	e, _ := store.Get(id)
	if e.State != report.StateFailed || e.Err != "panic: boom" {
		t.Fatalf("entry = %+v; want failed with Err \"panic: boom\"", e)
	}
}

// TestCancelUnknown: Cancel of an identifier that never ran reports false and starts nothing.
func TestCancelUnknown(t *testing.T) {
	r, _ := newTestRunner(newFake(Result{}), false)
	if r.Cancel("nope") {
		t.Fatal("Cancel of an unknown id = true")
	}
}

// spyStore records the state of every entry put, so a test sees each state the runner writes.
type spyStore struct {
	Store
	mu     sync.Mutex
	states []report.State
}

// Put records the state of e and forwards it.
func (s *spyStore) Put(e *Entry) {
	s.mu.Lock()
	s.states = append(s.states, e.State)
	s.mu.Unlock()
	s.Store.Put(e)
}

// TestRunnerWritesOnlyCollectingAndFinal: the runner never writes pending or analyzing (those belong to the Service side);
// it writes collecting at Start and one final state at the end (RFC-0002 §6).
func TestRunnerWritesOnlyCollectingAndFinal(t *testing.T) {
	f := newFake(Result{})
	close(f.release)
	spy := &spyStore{Store: NewMemStore(5, 64<<20)}
	r := newRunner(f, spy, func() bool { return false })
	if _, err := r.Start(testRecipe, Meta{}); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	want := []report.State{report.StateCollecting, report.StateDone}
	if len(spy.states) != 2 || spy.states[0] != want[0] || spy.states[1] != want[1] {
		t.Fatalf("states written = %v, want %v", spy.states, want)
	}
}
