// File trigger_test.go checks the automatic trigger of WithTrigger (RFC-0012 §5 R8, §9 T8): the goroutine exists only when it is configured,
// a condition fires one session with the cooldown and the minimum interval respected, a busy process skips the fire without an error,
// and Close ends the goroutine and cancels the session in progress. The clock, the ticks, the metrics and the recipes are replaced by the
// test, so no test waits for a real interval.

package gopherscope

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime"
	"runtime/metrics"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/httpapi"
	"github.com/fsvxavier/gopherscope/report"
)

// lockedBuf is a log sink that the trigger goroutine and the test can use at once.
type lockedBuf struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write appends p to the buffer under the lock.
func (b *lockedBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// String returns what was logged so far.
func (b *lockedBuf) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// testLookup resolves the recipes of the trigger tests. The real recipes have 30 s windows, too long for a test.
func testLookup(name string) (collector.Recipe, bool) {
	switch name {
	case "test-heap":
		return collector.Recipe{Name: name, Kinds: []report.Kind{report.KindHeap}}, true
	case "test-cpu-long":
		return collector.Recipe{Name: name, Window: 5 * time.Second, Kinds: []report.Kind{report.KindCPU}}, true
	case "test-bad":
		return collector.Recipe{Name: name, Window: -time.Second, Kinds: []report.Kind{report.KindHeap}}, true
	}
	return collector.Recipe{}, false
}

// triggerRig is a Scope with WithTrigger whose clock, ticks, metrics and recipes the test controls. exited is closed when the trigger
// goroutine returns, so a test can wait for the goroutine itself and not only for the goroutine count.
type triggerRig struct {
	s      *Scope
	tick   chan time.Time
	exited chan struct{}
	logBuf *lockedBuf
	mu     sync.Mutex
	at     time.Time
	events []Event
}

// newRig builds the Scope with tr and the given options, with the replaced package seams. The cleanup closes the Scope, waits for the
// trigger goroutine to end and then restores the seams, so no goroutine reads a seam after the test has changed it.
func newRig(t *testing.T, tr Trigger, extra ...Option) *triggerRig {
	t.Helper()
	r := &triggerRig{tick: make(chan time.Time, 64), exited: make(chan struct{}), logBuf: &lockedBuf{}, at: time.Unix(1_700_000_000, 0)}
	origNow, origRead, origTicker, origLookup := now, read, newTicker, lookupRecipe
	t.Cleanup(func() { now, read, newTicker, lookupRecipe = origNow, origRead, origTicker, origLookup })
	now = r.clock
	read = func() MetricsSnapshot { return MetricsSnapshot{HeapInuseBytes: 100, Goroutines: 10} }
	newTicker = func(time.Duration) (<-chan time.Time, func()) { return r.tick, func() { close(r.exited) } }
	lookupRecipe = testLookup
	opts := append([]Option{WithTrigger(tr), WithLogger(slog.New(slog.NewTextHandler(r.logBuf, nil))), WithObserver(r.observe)}, extra...)
	s, err := New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	r.s = s
	t.Cleanup(func() {
		_ = s.Close()
		<-r.exited
	})
	return r
}

// clock is the fake clock of the trigger.
func (r *triggerRig) clock() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.at
}

// advance moves the fake clock forward by d.
func (r *triggerRig) advance(d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.at = r.at.Add(d)
}

// observe records the events the Scope publishes, for the test that checks the trigger's events.
func (r *triggerRig) observe(e Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
}

// counter counts the calls of a Condition; the trigger goroutine calls it, the test reads it.
type counter struct {
	mu sync.Mutex
	n  int
}

// get returns how many times the condition was called.
func (c *counter) get() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}

// countCalls wraps fire as a Condition that counts its calls in c and passes the call number to fire.
func countCalls(c *counter, fire func(n int) (string, bool)) func(MetricsSnapshot) (string, bool) {
	return func(MetricsSnapshot) (string, bool) {
		c.mu.Lock()
		c.n++
		n := c.n
		c.mu.Unlock()
		return fire(n)
	}
}

// entries returns the sessions the trigger stored.
func (r *triggerRig) entries() []*httpapi.Entry {
	return r.s.cfg.store.List()
}

// waitFor polls ok until it holds, and fails the test after ten seconds. It is the only wait of these tests: it waits for an observable
// effect, not for a fixed time.
func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// always is a Condition that fires test-heap on every observation.
func always(MetricsSnapshot) (string, bool) { return "test-heap", true }

// TestNoTriggerNoGoroutine proves ADR-0006: without WithTrigger, New starts no goroutine.
func TestNoTriggerNoGoroutine(t *testing.T) {
	before := runtime.NumGoroutine()
	if _, err := New(WithService("svc")); err != nil {
		t.Fatal(err)
	}
	if after := runtime.NumGoroutine(); after > before {
		t.Fatalf("New without WithTrigger left %d goroutines", after-before)
	}
}

// TestFiresOnce proves T8: a condition that is true on the third observation runs exactly one session, with the trigger recipe, the report
// kept in the store, the start and end records with trigger=auto, and the events of the trigger.
func TestFiresOnce(t *testing.T) {
	var c counter
	r := newRig(t, Trigger{Every: 30 * time.Second, Condition: countCalls(&c, func(n int) (string, bool) { return "test-heap", n == 3 })})
	for range 3 {
		r.tick <- r.clock()
	}
	waitFor(t, "the one session", func() bool { return len(r.entries()) == 1 })
	waitFor(t, "the third observation", func() bool { return c.get() == 3 })
	if n := len(r.entries()); n != 1 {
		t.Fatalf("sessions %d, want exactly 1", n)
	}
	e := r.entries()[0]
	if e.Recipe != "test-heap" || e.Report == nil || e.Report.Session.Trigger != report.TriggerAuto {
		t.Fatalf("session recipe %q trigger %v report %v, want test-heap, auto and a report", e.Recipe, e.Report, e.Report != nil)
	}
	if !strings.Contains(r.logBuf.String(), "gopherscope.session.start") || !strings.Contains(r.logBuf.String(), "trigger=auto") {
		t.Fatalf("no session.start with trigger=auto:\n%s", r.logBuf.String())
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var starts, ends int
	for _, ev := range r.events {
		if ev.Trigger != "auto" {
			t.Fatalf("event %s with trigger %q, want auto", ev.Kind, ev.Trigger)
		}
		switch ev.Kind {
		case EventSessionStart:
			starts++
		case EventSessionEnd:
			ends++
		}
	}
	if starts != 1 || ends != 1 {
		t.Fatalf("events: %d starts and %d ends, want 1 and 1", starts, ends)
	}
}

// TestCooldown proves T8: a condition that stays true fires once in twenty observations of Every, and fires again only when the cooldown
// has passed on the fake clock.
func TestCooldown(t *testing.T) {
	var c counter
	r := newRig(t, Trigger{Every: 30 * time.Second, Cooldown: 10 * time.Minute, Condition: countCalls(&c, func(int) (string, bool) { return "test-heap", true })})
	for range 20 {
		r.tick <- r.clock()
	}
	waitFor(t, "twenty observations", func() bool { return c.get() == 20 })
	waitFor(t, "the first session", func() bool { return len(r.entries()) == 1 })
	if n := len(r.entries()); n != 1 {
		t.Fatalf("20 observations inside the cooldown fired %d sessions, want 1", n)
	}
	r.advance(10 * time.Minute)
	r.tick <- r.clock()
	waitFor(t, "the second session", func() bool { return len(r.entries()) == 2 })
}

// TestBusySkips proves that a condition that fires while a manual session runs is skipped without an error, is logged as denied with
// trigger=auto, and does not start the cooldown: the next observation fires.
func TestBusySkips(t *testing.T) {
	r := newRig(t, Trigger{Every: 30 * time.Second, Condition: always})
	done := make(chan error, 1)
	go func() {
		_, err := r.s.Run(context.Background(), collector.Recipe{Name: "manual", Window: 300 * time.Millisecond, Kinds: []report.Kind{report.KindCPU}})
		done <- err
	}()
	waitFor(t, "the manual session", func() bool { return r.s.coll.Busy() })
	r.tick <- r.clock()
	waitFor(t, "the busy record", func() bool { return strings.Contains(r.logBuf.String(), "reason=busy") })
	if !strings.Contains(r.logBuf.String(), "trigger=auto") {
		t.Fatalf("busy record without trigger=auto:\n%s", r.logBuf.String())
	}
	if err := <-done; err != nil {
		t.Fatalf("manual session: %v", err)
	}
	r.tick <- r.clock()
	waitFor(t, "the session after the manual one", func() bool { return len(r.entries()) == 1 })
}

// TestMinIntervalRespected proves that the trigger keeps the MinInterval of the limits: the cooldown of Every has passed but the minimum
// interval since the end of the last session has not, so the observation is denied as rate_limited, and the next one fires.
func TestMinIntervalRespected(t *testing.T) {
	r := newRig(t, Trigger{Every: 30 * time.Second, Condition: always}, WithLimits(Limits{MinInterval: time.Minute}))
	r.tick <- r.clock()
	waitFor(t, "the first session", func() bool { return len(r.entries()) == 1 })
	r.advance(30 * time.Second)
	r.tick <- r.clock()
	waitFor(t, "the rate_limited record", func() bool { return strings.Contains(r.logBuf.String(), "reason=rate_limited") })
	if n := len(r.entries()); n != 1 {
		t.Fatalf("a session started inside MinInterval: %d entries", n)
	}
	r.advance(30 * time.Second)
	r.tick <- r.clock()
	waitFor(t, "the session after MinInterval", func() bool { return len(r.entries()) == 2 })
}

// TestCloseStopsTrigger proves T8: Close ends the trigger goroutine within a second, and the goroutine count returns to its value before
// New.
func TestCloseStopsTrigger(t *testing.T) {
	before := runtime.NumGoroutine()
	r := newRig(t, Trigger{Every: time.Minute, Condition: always})
	start := time.Now()
	if err := r.s.Close(); err != nil {
		t.Fatal(err)
	}
	<-r.exited
	for runtime.NumGoroutine() > before {
		if time.Since(start) > time.Second {
			t.Fatalf("trigger goroutine still running %v after Close", time.Since(start))
		}
		time.Sleep(time.Millisecond)
	}
}

// TestAutoCloseCancelsSession proves that Close during an automatic session cancels it: the stored session ends canceled, not done.
func TestAutoCloseCancelsSession(t *testing.T) {
	r := newRig(t, Trigger{Every: 30 * time.Second, Condition: func(MetricsSnapshot) (string, bool) { return "test-cpu-long", true }})
	r.tick <- r.clock()
	waitFor(t, "the automatic session", func() bool { return r.s.coll.Busy() })
	if err := r.s.Close(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the canceled session", func() bool { return len(r.entries()) == 1 })
	<-r.exited
	if st := r.entries()[0].State; st != report.StateCanceled {
		t.Fatalf("state %q, want canceled", st)
	}
}

// TestConditionPanic proves that a Condition that panics is recovered and logged, and the next observation runs normally.
func TestConditionPanic(t *testing.T) {
	r := newRig(t, Trigger{Every: 30 * time.Second, Condition: panicThenFire(t)})
	r.tick <- r.clock()
	waitFor(t, "the panic record", func() bool { return strings.Contains(r.logBuf.String(), "gopherscope.trigger.panic") })
	r.tick <- r.clock()
	waitFor(t, "the session after the panic", func() bool { return len(r.entries()) == 1 })
}

// panicThenFire returns a Condition that panics on its first call and fires on the second.
func panicThenFire(t *testing.T) func(MetricsSnapshot) (string, bool) {
	t.Helper()
	var mu sync.Mutex
	n := 0
	return func(MetricsSnapshot) (string, bool) {
		mu.Lock()
		n++
		first := n == 1
		mu.Unlock()
		if first {
			panic("condition boom")
		}
		return "test-heap", true
	}
}

// TestUnknownRecipe proves that a Condition naming a recipe that does not exist logs one error and starts no session, however many times
// it fires.
func TestUnknownRecipe(t *testing.T) {
	var c counter
	r := newRig(t, Trigger{Every: 30 * time.Second, Condition: countCalls(&c, func(int) (string, bool) { return "missing", true })})
	r.tick <- r.clock()
	waitFor(t, "the recipe record", func() bool { return strings.Contains(r.logBuf.String(), "gopherscope.trigger.recipe") })
	r.tick <- r.clock()
	r.tick <- r.clock()
	waitFor(t, "three observations", func() bool { return c.get() == 3 })
	if n := strings.Count(r.logBuf.String(), "gopherscope.trigger.recipe"); n != 1 {
		t.Fatalf("unknown recipe logged %d times, want 1", n)
	}
	if n := len(r.entries()); n != 0 {
		t.Fatalf("unknown recipe started %d sessions", n)
	}
}

// TestFailedSession proves that a session the collector refuses (here an invalid recipe) is stored as failed, with its error.
func TestFailedSession(t *testing.T) {
	r := newRig(t, Trigger{Every: 30 * time.Second, Condition: func(MetricsSnapshot) (string, bool) { return "test-bad", true }})
	r.tick <- r.clock()
	waitFor(t, "the failed session", func() bool { return len(r.entries()) == 1 })
	e := r.entries()[0]
	if e.State != report.StateFailed || e.Err == "" {
		t.Fatalf("state %q err %q, want failed with an error", e.State, e.Err)
	}
}

// TestHistory proves that the snapshot carries the last ten earlier observations, oldest first, and that they carry no History of their own.
func TestHistory(t *testing.T) {
	var mu sync.Mutex
	var seen []MetricsSnapshot
	var c counter
	cond := countCalls(&c, func(int) (string, bool) { return "", false })
	r := newRig(t, Trigger{Every: 30 * time.Second, Condition: func(m MetricsSnapshot) (string, bool) {
		mu.Lock()
		seen = append(seen, m)
		mu.Unlock()
		return cond(m)
	}})
	reads := 0 // read runs only in the trigger goroutine, and the ticks below order it after this write
	read = func() MetricsSnapshot { reads++; return MetricsSnapshot{Goroutines: reads} }
	for range 12 {
		r.tick <- r.clock()
	}
	waitFor(t, "twelve observations", func() bool { return c.get() == 12 })
	mu.Lock()
	defer mu.Unlock()
	last := seen[11]
	if len(last.History) != 10 {
		t.Fatalf("history of the twelfth observation has %d entries, want 10", len(last.History))
	}
	if last.History[0].Goroutines != 2 || last.History[9].Goroutines != 11 {
		t.Fatalf("history runs %d..%d, want 2..11, oldest first", last.History[0].Goroutines, last.History[9].Goroutines)
	}
	for i, h := range last.History {
		if h.History != nil {
			t.Fatalf("history entry %d carries its own History", i)
		}
	}
}

// TestHeapAbove proves the strict comparison of HeapAbove and the recipe it returns.
func TestHeapAbove(t *testing.T) {
	c := HeapAbove(100, "memory-growth")
	if rc, ok := c(MetricsSnapshot{HeapInuseBytes: 101}); !ok || rc != "memory-growth" {
		t.Fatalf("above: %q %v", rc, ok)
	}
	if _, ok := c(MetricsSnapshot{HeapInuseBytes: 100}); ok {
		t.Fatal("exactly the value fired")
	}
}

// TestGoroutinesAbove proves the strict comparison of GoroutinesAbove.
func TestGoroutinesAbove(t *testing.T) {
	c := GoroutinesAbove(10, "goroutine-growth")
	if rc, ok := c(MetricsSnapshot{Goroutines: 11}); !ok || rc != "goroutine-growth" {
		t.Fatalf("above: %q %v", rc, ok)
	}
	if _, ok := c(MetricsSnapshot{Goroutines: 10}); ok {
		t.Fatal("exactly the value fired")
	}
}

// TestGrowingFor proves GrowingFor: n observations, the history plus the current one, strictly increasing; a drop in the middle, too short
// a history, or n below two does not fire.
func TestGrowingFor(t *testing.T) {
	grow := func(vals ...uint64) MetricsSnapshot {
		var m MetricsSnapshot
		for i, v := range vals {
			if i < len(vals)-1 {
				m.History = append(m.History, MetricsSnapshot{HeapInuseBytes: v})
			} else {
				m.HeapInuseBytes = v
			}
		}
		return m
	}
	c := GrowingFor(5, "memory-growth")
	if _, ok := c(grow(1, 2, 3, 4, 5)); !ok {
		t.Fatal("five strictly increasing observations did not fire")
	}
	if _, ok := c(grow(1, 2, 2, 4, 5)); ok {
		t.Fatal("a plateau fired")
	}
	if _, ok := c(MetricsSnapshot{HeapInuseBytes: 9}); ok {
		t.Fatal("an empty history fired")
	}
	if _, ok := c(MetricsSnapshot{HeapInuseBytes: 9, History: []MetricsSnapshot{{HeapInuseBytes: 1}, {HeapInuseBytes: 2}}}); ok {
		t.Fatal("a history shorter than n-1 fired")
	}
	if _, ok := GrowingFor(1, "x")(grow(1, 2)); ok {
		t.Fatal("n below two fired")
	}
}

// TestAnyOf proves that AnyOf returns the recipe of the first condition that fires, in order.
func TestAnyOf(t *testing.T) {
	c := AnyOf(
		func(MetricsSnapshot) (string, bool) { return "a", false },
		func(MetricsSnapshot) (string, bool) { return "b", true },
		func(MetricsSnapshot) (string, bool) { return "c", true },
	)
	if rc, ok := c(MetricsSnapshot{}); !ok || rc != "b" {
		t.Fatalf("got %q %v, want b true", rc, ok)
	}
	none := AnyOf(func(MetricsSnapshot) (string, bool) { return "a", false })
	if _, ok := none(MetricsSnapshot{}); ok {
		t.Fatal("no condition fires, yet AnyOf fired")
	}
}

// TestValidation proves the checks of WithTrigger, which New reports: a nil Condition, an Every below five seconds, a negative or too short
// Cooldown; and that an Every of zero becomes thirty seconds and a Cooldown of zero becomes Every.
func TestValidation(t *testing.T) {
	bad := map[string]Trigger{
		"nil condition":  {Every: time.Minute},
		"every too low":  {Every: time.Second, Condition: always},
		"negative every": {Every: -time.Second, Condition: always},
		"cooldown short": {Every: time.Minute, Cooldown: 30 * time.Second, Condition: always},
		"cooldown neg":   {Every: time.Minute, Cooldown: -time.Second, Condition: always},
	}
	for name, tr := range bad {
		if _, err := New(WithTrigger(tr)); err == nil {
			t.Errorf("%s: New accepted it", name)
		}
	}
	s, err := New(WithTrigger(Trigger{Condition: always}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if s.cfg.trigger.Every != 30*time.Second || s.cfg.trigger.Cooldown != 30*time.Second {
		t.Fatalf("defaults: every %v cooldown %v, want 30s and 30s", s.cfg.trigger.Every, s.cfg.trigger.Cooldown)
	}
}

// TestMetricNamesExist proves PRJ-12 §2 V13: every name the snapshot reads is listed by metrics.All in the Go version in use.
func TestMetricNamesExist(t *testing.T) {
	if miss := missingMetrics(metricNames); len(miss) != 0 {
		t.Fatalf("metrics missing in this Go version: %v", miss)
	}
}

// TestMissingMetricWarns proves that New warns, with the name, about a metric this Go version lacks; the field then stays at zero.
func TestMissingMetricWarns(t *testing.T) {
	orig := metricNames
	t.Cleanup(func() { metricNames = orig })
	metricNames = []string{"/nope/absent:bytes"}
	r := newRig(t, Trigger{Every: time.Minute, Condition: always})
	if !strings.Contains(r.logBuf.String(), "gopherscope.trigger.metric_missing") || !strings.Contains(r.logBuf.String(), "/nope/absent:bytes") {
		t.Fatalf("no warning about the missing metric:\n%s", r.logBuf.String())
	}
}

// TestReadMetricsCheap proves that a read allocates at most two objects, so the observation stays cheap (RFC-0012 §5 R8).
func TestReadMetricsCheap(t *testing.T) {
	if allocs := testing.AllocsPerRun(100, func() { _ = readMetrics() }); allocs > 2 {
		t.Fatalf("readMetrics allocates %v objects per call, want at most 2", allocs)
	}
	if m := readMetrics(); m.HeapInuseBytes == 0 || m.Goroutines == 0 {
		t.Fatalf("readMetrics returned an empty snapshot: %+v", m)
	}
}

// TestSampleKinds proves that a value of another kind, or a missing one, reads as zero and never panics.
func TestSampleKinds(t *testing.T) {
	if sampleUint(metrics.Value{}) != 0 || sampleFloat(metrics.Value{}) != 0 {
		t.Fatal("a missing metric did not read as zero")
	}
}

// TestTickAfterCloseDoesNothing proves that a tick that arrives after Close starts no session.
func TestTickAfterCloseDoesNothing(t *testing.T) {
	r := newRig(t, Trigger{Every: 30 * time.Second, Condition: always})
	if err := r.s.Close(); err != nil {
		t.Fatal(err)
	}
	<-r.exited
	r.tick <- r.clock()
	if n := len(r.entries()); n != 0 {
		t.Fatalf("a tick after Close started %d sessions", n)
	}
}

// TestBusyRaceSkips proves the race between the busy check and the session: when the slot is taken after runAuto looked at it, the session
// returns ErrBusy, the fire is denied as busy, and no entry is stored for it.
func TestBusyRaceSkips(t *testing.T) {
	origBusy := isBusy
	t.Cleanup(func() { isBusy = origBusy })
	isBusy = func(*Scope) bool { return false } // the check passes although a manual session holds the slot
	r := newRig(t, Trigger{Every: 30 * time.Second, Condition: always})
	done := make(chan error, 1)
	go func() {
		_, err := r.s.Run(context.Background(), collector.Recipe{Name: "manual", Window: 300 * time.Millisecond, Kinds: []report.Kind{report.KindCPU}})
		done <- err
	}()
	waitFor(t, "the manual session", func() bool { return r.s.coll.Busy() })
	r.tick <- r.clock()
	waitFor(t, "the busy record", func() bool { return strings.Contains(r.logBuf.String(), "reason=busy") })
	if n := len(r.entries()); n != 0 {
		t.Fatalf("a refused session left %d entries", n)
	}
	if err := <-done; err != nil {
		t.Fatalf("manual session: %v", err)
	}
}

// postSession starts a session of the recipe with the given window through the HTTP API of s and returns the response.
func postSession(s *Scope) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/sessions", strings.NewReader(`{"recipe":"cpu-high","window":"200ms"}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	return rr
}

// TestMinIntervalAfterAuto proves RFC-0012 §5 R2 across the two paths: a manual session through the API right after an automatic one is
// refused with 429, because the interval counts from the end of any session of the Scope.
func TestMinIntervalAfterAuto(t *testing.T) {
	r := newRig(t, Trigger{Every: 30 * time.Second, Condition: always},
		WithAuthorizer(func(*http.Request) error { return nil }), WithLimits(Limits{MinInterval: time.Hour}))
	r.mu.Lock()
	r.at = time.Now() // the API runner reads the real clock, so the stamp of the session must be real too
	r.mu.Unlock()
	r.tick <- r.clock()
	waitFor(t, "the automatic session", func() bool { return len(r.entries()) == 1 })
	if rr := postSession(r.s); rr.Code != http.StatusTooManyRequests {
		t.Fatalf("POST /sessions after an automatic session = %d, want 429; body %s", rr.Code, rr.Body)
	}
}

// TestMinIntervalAfterAPI proves the other way: a fire right after a session of the API is denied as rate_limited, and fires once the
// interval has passed.
func TestMinIntervalAfterAPI(t *testing.T) {
	r := newRig(t, Trigger{Every: 30 * time.Second, Condition: always},
		WithAuthorizer(func(*http.Request) error { return nil }), WithLimits(Limits{MinInterval: time.Minute}))
	if rr := postSession(r.s); rr.Code != http.StatusAccepted {
		t.Fatalf("POST /sessions = %d, want 202; body %s", rr.Code, rr.Body)
	}
	waitFor(t, "the API session to end", func() bool { return !r.s.lastSessionEnd().IsZero() && !r.s.coll.Busy() })
	r.tick <- r.clock()
	waitFor(t, "the rate_limited record", func() bool { return strings.Contains(r.logBuf.String(), "reason=rate_limited") })
	r.advance(2 * time.Minute)
	r.tick <- r.clock()
	waitFor(t, "the automatic session", func() bool {
		for _, e := range r.entries() {
			if e.Recipe == "test-heap" {
				return true
			}
		}
		return false
	})
}
