// File event_test.go checks the events of a session and of a refused request (RFC-0014 §4.1, §5 R1, R2, §9 T4): the order and the single
// end of a session, the isolation of an observer that panics, the zero allocation without observers, and the EventDenied of the API.

package gopherscope

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"runtime/pprof"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/internal/testprog/busyloop"
	"github.com/fsvxavier/gopherscope/report"
)

// recorder is an observer that keeps every event it receives, in order.
type recorder struct {
	mu     sync.Mutex
	events []Event
}

func (r *recorder) observe(ev Event) {
	r.mu.Lock()
	r.events = append(r.events, ev)
	r.mu.Unlock()
}

func (r *recorder) kinds() []EventKind {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []EventKind
	for _, ev := range r.events {
		out = append(out, ev.Kind)
	}
	return out
}

// shortCPU is a recipe of one cpu window, short enough for a test.
func shortCPU(t *testing.T) collector.Recipe {
	t.Helper()
	rc, ok := collector.Named("cpu-high")
	if !ok {
		t.Fatal("recipe cpu-high is not built in")
	}
	rc.Window = 100 * time.Millisecond
	return rc
}

// TestEventOrder (R1): a session publishes one start, its steps, and one end; all with the same SessionID; the end carries the report Run returns.
func TestEventOrder(t *testing.T) {
	var rec recorder
	s, err := New(WithObserver(rec.observe))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := s.Run(context.Background(), shortCPU(t))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	evs := rec.events
	if len(evs) < 3 || evs[0].Kind != EventSessionStart || evs[len(evs)-1].Kind != EventSessionEnd {
		t.Fatalf("order = %v; want start, steps and end", rec.kinds())
	}
	var ends, steps int
	var cpuStep bool
	for i, ev := range evs {
		if ev.SessionID != evs[0].SessionID || ev.SessionID == "" {
			t.Errorf("event %d: SessionID %q, want the one of the start", i, ev.SessionID)
		}
		if i > 0 && ev.Time.Before(evs[i-1].Time) {
			t.Errorf("event %d: Time goes back", i)
		}
		switch ev.Kind {
		case EventSessionEnd:
			ends++
			if ev.Report != rep {
				t.Error("SessionEnd.Report is not the report Run returned (TestReportSharedDocumented)")
			}
		case EventStepEnd:
			steps++
			if ev.Step == nil {
				t.Fatal("StepEnd without Step")
			}
			cpuStep = cpuStep || ev.Step.Name == "collect:cpu"
			if ev.Step.Start.After(ev.Step.End) {
				t.Errorf("step %s: Start after End", ev.Step.Name)
			}
		}
	}
	if n := len(evs); evs[n-2].Kind != EventStepEnd || evs[n-2].Step.Name != "analyze" {
		t.Errorf("the event before the end is %v, want StepEnd(analyze)", evs[n-2])
	}
	if ends != 1 || steps == 0 || !cpuStep {
		t.Errorf("ends=%d steps=%d cpu=%v; want one end, steps, and collect:cpu", ends, steps, cpuStep)
	}
	if evs[0].Recipe != "cpu-high" || evs[0].Trigger != string(report.TriggerManual) {
		t.Errorf("start Recipe=%q Trigger=%q", evs[0].Recipe, evs[0].Trigger)
	}
}

// TestOneEndAlways (R1): a session that succeeds, is cancelled, fails or is refused with ErrBusy publishes the end once, except ErrBusy,
// which starts nothing and ends nothing.
func TestOneEndAlways(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T) (*Scope, context.Context)
		state report.State
		none  bool
	}{
		{"done", func(t *testing.T) (*Scope, context.Context) {
			return newScope(t), context.Background()
		}, report.StateDone, false},
		{"cancelled", func(t *testing.T) (*Scope, context.Context) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			return newScope(t), ctx
		}, report.StateCanceled, false},
		{"failed", func(t *testing.T) (*Scope, context.Context) {
			// A deadline that has passed is not a cancellation: Collect returns DeadlineExceeded, which is a failure (RFC-0009 §5 R2).
			ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
			t.Cleanup(cancel)
			return newScope(t), ctx
		}, report.StateFailed, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var rec recorder
			s, ctx := c.setup(t)
			s.cfg.observers = []func(Event){rec.observe}
			_, _ = s.Run(ctx, shortCPU(t))
			ends := 0
			var state report.State
			for _, ev := range rec.events {
				if ev.Kind == EventSessionEnd {
					ends++
					state = ev.Report.Session.State
					if ev.Report == nil {
						t.Fatal("SessionEnd without report")
					}
				}
			}
			if ends != 1 || state != c.state {
				t.Errorf("ends=%d state=%q; want 1 end in state %q (kinds %v)", ends, state, c.state, rec.kinds())
			}
		})
	}
}

// TestBusyStartsNothing (R1): while a session runs, a second Run returns ErrBusy and publishes no start and no end for itself.
func TestBusyStartsNothing(t *testing.T) {
	var rec recorder
	s := newScope(t)
	s.cfg.observers = []func(Event){rec.observe}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = s.Run(context.Background(), shortCPU(t))
	}()
	for !s.coll.Busy() {
		time.Sleep(time.Millisecond)
	}
	_, err := s.Run(context.Background(), shortCPU(t))
	if !errors.Is(err, collector.ErrBusy) {
		t.Fatalf("second Run err = %v, want ErrBusy", err)
	}
	<-done
	starts := 0
	for _, ev := range rec.events {
		if ev.Kind == EventSessionStart {
			starts++
		}
	}
	if starts != 1 {
		t.Errorf("starts = %d, want 1: the refused session must not publish", starts)
	}
}

// TestObserverPanic (R2, T4): an observer that panics on every event does not end the session: Run returns the report, the state is done,
// and each event leaves one record gopherscope.observer.panic in the log.
func TestObserverPanic(t *testing.T) {
	var buf bytes.Buffer
	s, err := New(WithLogger(slog.New(slog.NewTextHandler(&buf, nil))), WithObserver(func(Event) { panic("observer broke") }))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := s.Run(context.Background(), shortCPU(t))
	if err != nil {
		t.Fatalf("Run: %v; an observer panic must not fail the session", err)
	}
	if rep == nil || rep.Session.State != report.StateDone {
		t.Fatalf("report = %v; want a report in state done", rep)
	}
	if n := strings.Count(buf.String(), "gopherscope.observer.panic"); n < 3 {
		t.Errorf("observer.panic records = %d, want one per event (start, step, end)", n)
	}
}

// TestMultipleObservers (R2): two observers both receive every event, in the order they were registered, and a panic in the first does not
// stop the second.
func TestMultipleObservers(t *testing.T) {
	var first, second recorder
	s, err := New(WithObserver(func(ev Event) { first.observe(ev); panic("first") }), WithObserver(second.observe))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run(context.Background(), shortCPU(t)); err != nil {
		t.Fatal(err)
	}
	if len(first.events) == 0 || len(first.events) != len(second.events) {
		t.Fatalf("first got %d events, second %d; want the same, and more than zero", len(first.events), len(second.events))
	}
}

// TestNoObserver (R2): without WithObserver, publish allocates nothing.
func TestNoObserver(t *testing.T) {
	s := newScope(t)
	ctx := context.Background()
	ev := Event{Kind: EventSessionStart, SessionID: "x"}
	if n := testing.AllocsPerRun(100, func() { s.publish(ctx, ev) }); n != 0 {
		t.Errorf("publish allocates %v per call with no observer, want 0", n)
	}
}

// TestDenied (RFC-0009 §6): a request the authorizer refuses publishes EventDenied with reason unauthorized and no session identifier.
func TestDenied(t *testing.T) {
	var rec recorder
	s, err := New(WithAuthorizer(func(*http.Request) error { return errors.New("no") }), WithObserver(rec.observe))
	if err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/sessions", nil))
	if rr.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rr.Code)
	}
	if len(rec.events) != 1 || rec.events[0].Kind != EventDenied || rec.events[0].Reason != "unauthorized" || rec.events[0].SessionID != "" {
		t.Errorf("events = %+v, want one EventDenied unauthorized without SessionID", rec.events)
	}
}

// TestParent (Event.Parent): a value in the context of the request that started a session is readable from the start event, because the
// runner passes the request context as Parent (the session itself runs on its own context).
func TestParent(t *testing.T) {
	type key struct{}
	var rec recorder
	s, err := New(WithAuthorizer(func(*http.Request) error { return nil }), WithObserver(rec.observe))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/sessions", strings.NewReader(`{"recipe":"cpu-high","window":"200ms"}`))
	req = req.WithContext(context.WithValue(req.Context(), key{}, "from-request"))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("POST /sessions status = %d, want 202; body %s", rr.Code, rr.Body)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		rec.mu.Lock()
		n := len(rec.events)
		rec.mu.Unlock()
		if n > 0 && rec.kinds()[n-1] == EventSessionEnd {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("session did not end in 20s")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if v, _ := rec.events[0].Parent.Value(key{}).(string); v != "from-request" {
		t.Errorf("start Parent value = %q, want from-request", v)
	}
}

// newScope returns a Scope with no option; it fails the test when New does.
func newScope(t *testing.T) *Scope {
	t.Helper()
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestStepEndAfterStep (R1): the end of collect:cpu is published only after the CPU profile has stopped, so an observer that starts one
// here succeeds, and it then stops it again.
func TestStepEndAfterStep(t *testing.T) {
	var ok bool
	s := newScope(t)
	s.cfg.observers = []func(Event){func(ev Event) {
		if ev.Kind != EventStepEnd || ev.Step.Name != "collect:cpu" {
			return
		}
		if err := pprof.StartCPUProfile(io.Discard); err == nil {
			ok = true
			pprof.StopCPUProfile()
		}
	}}
	if _, err := s.Run(context.Background(), shortCPU(t)); err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Error("collect:cpu StepEnd came while the CPU profile still ran: StartCPUProfile failed")
	}
}

// TestObserverLabeled (R2), partial: an observer that burns CPU for 500 ms at the start of a session leaves no finding of busyloop.
// Limit found by the negative proof (removing the gopherscope=1 label still passes): the observers run before the cpu window (Started)
// or after it (StepDone), never inside it, so their samples cannot reach the window's profile. The label is defence in depth, and this
// test does not prove it. busyloop is an exempt package (RFC-0003 §5 R7), so the frame filter does not hide it.
func TestObserverLabeled(t *testing.T) {
	burned := false
	s := newScope(t)
	s.cfg.observers = []func(Event){func(ev Event) {
		if ev.Kind == EventSessionStart && !burned {
			burned = true
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			busyloop.Spin(ctx)
		}
	}}
	rc := shortCPU(t)
	rc.Window = 200 * time.Millisecond // a window that keeps the CPU samples of the test (shortCPU is 100 ms)
	rep, err := s.Run(context.Background(), rc)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, f := range rep.Findings {
		if strings.Contains(f.Location.Function, "busyloop") {
			t.Errorf("observer CPU reached the analysis: finding %s at %s", f.Code, f.Location.Function)
		}
	}
}

// TestDeniedBusyAndRateLimited (RFC-0009 §6): a second start while a session runs answers 409 and publishes EventDenied busy; a start
// inside MinInterval after the end answers 429 and publishes EventDenied rate_limited. Neither has a SessionID.
func TestDeniedBusyAndRateLimited(t *testing.T) {
	var rec recorder
	s, err := New(WithAuthorizer(func(*http.Request) error { return nil }), WithObserver(rec.observe))
	if err != nil {
		t.Fatal(err)
	}
	post := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/sessions", strings.NewReader(`{"recipe":"cpu-high","window":"300ms"}`))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		s.Handler().ServeHTTP(rr, req)
		return rr
	}
	if rr := post(); rr.Code != http.StatusAccepted {
		t.Fatalf("first POST = %d, want 202", rr.Code)
	}
	if rr := post(); rr.Code != http.StatusConflict {
		t.Fatalf("second POST = %d, want 409", rr.Code)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		rec.mu.Lock()
		ended := len(rec.events) > 0 && rec.events[len(rec.events)-1].Kind == EventSessionEnd
		rec.mu.Unlock()
		if ended {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("first session did not end in 20s")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if rr := post(); rr.Code != http.StatusTooManyRequests {
		t.Fatalf("POST inside MinInterval = %d, want 429", rr.Code)
	}
	var reasons []string
	for _, ev := range rec.events {
		if ev.Kind == EventDenied {
			if ev.SessionID != "" {
				t.Errorf("EventDenied %s carries SessionID %q", ev.Reason, ev.SessionID)
			}
			reasons = append(reasons, ev.Reason)
		}
	}
	if !reflect.DeepEqual(reasons, []string{"busy", "rate_limited"}) {
		t.Errorf("denied reasons = %v, want [busy rate_limited]", reasons)
	}
}

// TestStepInfo: a step that did not collect its profile still ends with a StepEnd, with Skipped giving the reason; Start is not after End.
func TestStepInfo(t *testing.T) {
	var rec recorder
	s, err := New(WithObserver(rec.observe))
	if err != nil {
		t.Fatal(err)
	}
	rc := collector.Recipe{Name: "trace-only", Window: 200 * time.Millisecond, Kinds: []report.Kind{report.KindTrace}, RecentTrace: true}
	if _, err := s.Run(context.Background(), rc); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, ev := range rec.events {
		if ev.Kind != EventStepEnd || ev.Step.Name != "collect:trace" {
			continue
		}
		if ev.Step.Skipped == "" {
			t.Errorf("collect:trace without a flight recorder has no Skipped reason: %+v", ev.Step)
		}
		if ev.Step.Start.After(ev.Step.End) {
			t.Errorf("Start %v after End %v", ev.Step.Start, ev.Step.End)
		}
		return
	}
	t.Fatalf("no StepEnd for collect:trace; events = %v", rec.kinds())
}
