// File limits_test.go checks the limits of the API (RFC-0012 §5 R2, R3, R4; RFC-0009 §9 T3): the interval between two sessions answers
// 429 with Retry-After, a window above its maximum is refused with 400 and not cut, and a second session during the first one is 409.

package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeClock is the clock of the rate tests. It moves only when the test moves it, and the session goroutine reads it too.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

// Now returns the instant of the clock.
func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

// Set moves the clock to t.
func (c *fakeClock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = t
}

// waitTick pauses between two polls of a session.
func waitTick() { time.Sleep(20 * time.Millisecond) }

// TestRateLimited (T3, R2): a session that ended at t0 makes a start at t0+10 s wait 50 s more, and 429 rate_limited says so in
// Retry-After; a start at t0+60 s, the MinInterval after the end, is accepted.
func TestRateLimited(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)}
	t0 := clk.Now()
	cfg := testCfg()
	cfg.MinInterval = 60 * time.Second
	cfg.Now = clk.Now
	h := New(fakeSvc{}, cfg)

	first := post(h, `{"recipe":"cpu-high","window":"1s"}`)
	if first.Code != http.StatusAccepted {
		t.Fatalf("first session: status %d, want 202", first.Code)
	}
	waitAccepted(t, h, first, "done")

	clk.Set(t0.Add(10 * time.Second))
	rec := post(h, `{"recipe":"cpu-high","window":"1s"}`)
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), `"code":"rate_limited"`) {
		t.Fatalf("status %d body %q, want 429 rate_limited", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Retry-After"); got != "50" {
		t.Errorf("Retry-After %q, want 50", got)
	}

	clk.Set(t0.Add(60 * time.Second))
	if rec := post(h, `{"recipe":"cpu-high","window":"1s"}`); rec.Code != http.StatusAccepted {
		t.Errorf("start at MinInterval after the end: status %d, want 202", rec.Code)
	}
}

// TestRetryAfterRoundsUp (R2): a remaining time of 50.2 s is written as 51, a whole number of seconds that is never shorter than the wait.
func TestRetryAfterRoundsUp(t *testing.T) {
	if got := retryAfterSeconds(50*time.Second + 200*time.Millisecond); got != 51 {
		t.Errorf("retryAfterSeconds(50.2 s) = %d, want 51", got)
	}
	if got := retryAfterSeconds(50 * time.Second); got != 50 {
		t.Errorf("retryAfterSeconds(50 s) = %d, want 50", got)
	}
}

// TestWindowAboveMax (T4, R3): a window above MaxCPUWindow is refused with 400 invalid_window that names the maximum, and not cut; the
// default window of a recipe is checked too; a trace recipe has its own maximum.
func TestWindowAboveMax(t *testing.T) {
	cfg := testCfg()
	cfg.MaxCPUWindow = 120 * time.Second
	cfg.MaxTraceWindow = 30 * time.Second
	h := New(fakeSvc{}, cfg)

	refused := []struct{ body, why string }{
		{`{"recipe":"cpu-high","window":"121s"}`, "window above MaxCPUWindow"},
		{`{"recipe":"gc-latency","window":"31s"}`, "trace window above MaxTraceWindow"},
	}
	for _, c := range refused {
		rec := post(h, c.body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"invalid_window"`) {
			t.Errorf("%s: status %d body %q, want 400 invalid_window", c.why, rec.Code, rec.Body.String())
		}
	}
	if rec := post(h, `{"recipe":"cpu-high","window":"121s"}`); !strings.Contains(rec.Body.String(), "2m0s") {
		t.Errorf("the refusal does not name the maximum: %q", rec.Body.String())
	}

	// The recipe's own default (30 s for cpu-high) is above a lowered maximum, and it is refused too.
	low := testCfg()
	low.MaxCPUWindow = 10 * time.Second
	if rec := post(New(fakeSvc{}, low), `{"recipe":"cpu-high"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("default window above MaxCPUWindow: status %d, want 400", rec.Code)
	}

	// The trace of gc-latency lasts its own 5 s TraceWindow, whatever "window" says: a lower MaxTraceWindow refuses it (BE-F3-006 review).
	short := testCfg()
	short.MaxTraceWindow = 2 * time.Second
	if rec := post(New(fakeSvc{}, short), `{"recipe":"gc-latency","window":"1s"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("TraceWindow above MaxTraceWindow: status %d, want 400", rec.Code)
	}

	for _, body := range []string{`{"recipe":"cpu-high","window":"120s"}`, `{"recipe":"gc-latency","window":"30s"}`} {
		rec := post(h, body)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("%s: status %d, want 202", body, rec.Code)
		}
		waitAccepted(t, h, rec, "done")
	}
}

// TestBusyIs409 (R4): a second session while one runs gets 409 busy, and the refusal is logged at Warn with the reason busy.
func TestBusyIs409(t *testing.T) {
	var logs syncBuf
	svc := newFake(Result{})
	cfg := testCfg()
	cfg.Logger = newJSONLogger(&logs)
	h := New(svc, cfg)
	first := post(h, `{"recipe":"cpu-high","window":"1s"}`)
	if first.Code != http.StatusAccepted {
		t.Fatalf("first session: status %d, want 202", first.Code)
	}
	second := post(h, `{"recipe":"cpu-high","window":"1s"}`)
	if second.Code != http.StatusConflict || !strings.Contains(second.Body.String(), `"code":"busy"`) {
		t.Errorf("second session: status %d body %q, want 409 busy", second.Code, second.Body.String())
	}
	denied := logRecords(t, logs.String(), "gopherscope.denied")
	if len(denied) != 1 || denied[0]["reason"] != "busy" || denied[0]["level"] != "WARN" {
		t.Errorf("gopherscope.denied = %v, want one Warn record with reason busy", denied)
	}
	close(svc.release)
}

// newJSONLogger returns a JSON logger at Info that writes to w.
func newJSONLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo}))
}

// TestLimiterStates (R2): the limiter asks for a wait only while the interval since the last end has not passed, and a zero interval
// or a session that never ended asks for none.
func TestLimiterStates(t *testing.T) {
	end := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	l := limiter{minInterval: 60 * time.Second}
	if got := l.retryAfter(end); got != 0 {
		t.Errorf("no session ended yet: wait %s, want 0", got)
	}
	l.ended(end)
	if got := l.retryAfter(end.Add(10 * time.Second)); got != 50*time.Second {
		t.Errorf("10 s after the end: wait %s, want 50s", got)
	}
	if got := l.retryAfter(end.Add(70 * time.Second)); got != 0 {
		t.Errorf("70 s after the end: wait %s, want 0", got)
	}
	off := limiter{}
	off.ended(end)
	if got := off.retryAfter(end); got != 0 {
		t.Errorf("zero interval: wait %s, want 0", got)
	}
}

// TestRateLimitedErrorText: the error names the time left, so a log of the refusal says how long the caller waits.
func TestRateLimitedErrorText(t *testing.T) {
	err := &rateLimitedError{retryAfter: 50 * time.Second}
	if !strings.Contains(err.Error(), "50s") {
		t.Errorf("Error() = %q, want the time left", err.Error())
	}
}

// TestNewPanicsWithoutStore: a handler with no store is a programming error, so New panics at once and names the field.
func TestNewPanicsWithoutStore(t *testing.T) {
	defer func() {
		v := recover()
		if s, ok := v.(string); !ok || !strings.Contains(s, "Config.Store") {
			t.Errorf("New without a store panicked with %v, want a message that names Config.Store", v)
		}
	}()
	New(fakeSvc{}, Config{Authorize: allowAll})
}

// TestRateLimitedByLastEnd (R2): a session that ended outside the API, reported by Config.LastEnd, makes a start inside MinInterval
// answer 429 with the time left, and a start after it is accepted.
func TestRateLimitedByLastEnd(t *testing.T) {
	clk := &fakeClock{t: time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)}
	end := clk.Now()
	cfg := testCfg()
	cfg.MinInterval = 60 * time.Second
	cfg.Now = clk.Now
	cfg.LastEnd = func() time.Time { return end }
	h := New(fakeSvc{}, cfg)

	clk.Set(end.Add(10 * time.Second))
	rec := post(h, `{"recipe":"cpu-high","window":"1s"}`)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "50" {
		t.Fatalf("status %d Retry-After %q, want 429 and 50", rec.Code, rec.Header().Get("Retry-After"))
	}
	clk.Set(end.Add(60 * time.Second))
	if rec := post(h, `{"recipe":"cpu-high","window":"1s"}`); rec.Code != http.StatusAccepted {
		t.Errorf("start after the interval: status %d, want 202", rec.Code)
	}
}
