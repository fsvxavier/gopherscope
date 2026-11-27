// File options_flight_test.go checks the flight recorder option and the life cycle of the Scope that holds it: WithFlightRecorder starts
// the recorder in New, Close stops it and cancels the session in progress, the trace is not served for download (RFC-0008 §5 R6, §7,
// §9 T6; RFC-0009 §4.2; ADR-0006).

package gopherscope

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"runtime/trace"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/collector"
)

// flightCfg is the configuration the flight tests give WithFlightRecorder.
var flightCfg = trace.FlightRecorderConfig{MinAge: 2 * time.Second}

// startableAgain reports whether the runtime accepts a new flight recorder now, and stops the one it started.
func startableAgain(t *testing.T) bool {
	t.Helper()
	fr := trace.NewFlightRecorder(flightCfg)
	if err := fr.Start(); err != nil {
		return false
	}
	fr.Stop()
	return true
}

// TestWithFlightRecorder checks that New starts the recorder, and that Close stops it so the runtime can start another (RFC-0008 §5 R6).
func TestWithFlightRecorder(t *testing.T) {
	s, err := New(WithFlightRecorder(flightCfg))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if s.flight == nil {
		t.Fatal("New did not start the flight recorder")
	}
	if startableAgain(t) {
		t.Fatal("the runtime accepted a second recorder while the Scope holds one")
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !startableAgain(t) {
		t.Fatal("the runtime still refuses a recorder after Close")
	}
}

// TestWithFlightRecorderTwice checks that a second Scope with the option fails with ErrFlightActive, and leaks nothing (RFC-0008 §5 R6).
func TestWithFlightRecorderTwice(t *testing.T) {
	first, err := New(WithFlightRecorder(flightCfg))
	if err != nil {
		t.Fatalf("first New: %v", err)
	}
	defer func() { _ = first.Close() }()
	before := runtime.NumGoroutine()
	_, err = New(WithFlightRecorder(flightCfg))
	if !errors.Is(err, collector.ErrFlightActive) {
		t.Fatalf("second New: err = %v, want ErrFlightActive", err)
	}
	if n := runtime.NumGoroutine(); n > before {
		t.Errorf("NumGoroutine = %d after the failed New, was %d", n, before)
	}
}

// TestWithFlightRecorderInvalid checks that a negative MinAge is refused by the option, and names it (RFC-0008 §5 R6).
func TestWithFlightRecorderInvalid(t *testing.T) {
	_, err := New(WithFlightRecorder(trace.FlightRecorderConfig{MinAge: -time.Second}))
	if err == nil || !strings.Contains(err.Error(), "WithFlightRecorder") {
		t.Fatalf("New with a negative MinAge: err = %v, want the option named", err)
	}
	if !startableAgain(t) {
		t.Fatal("a refused option left a recorder running")
	}
}

// TestCloseStopsFlight checks that Close brings the goroutine count back to what it was before New (ADR-0006).
func TestCloseStopsFlight(t *testing.T) {
	before := runtime.NumGoroutine()
	s, err := New(WithFlightRecorder(flightCfg))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		runtime.Gosched()
	}
	if n := runtime.NumGoroutine(); n > before {
		t.Fatalf("NumGoroutine = %d after Close, want at most %d", n, before)
	}
}

// TestCloseIdempotent checks that Close can be called twice, with and without a recorder (edge case).
func TestCloseIdempotent(t *testing.T) {
	s, err := New(WithFlightRecorder(flightCfg))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	plain, err := New(WithInsecureNoAuth())
	if err != nil {
		t.Fatalf("New without recorder: %v", err)
	}
	if err := plain.Close(); err != nil {
		t.Fatalf("Close without recorder: %v", err)
	}
}

// TestCloseCancelsSession checks that Close ends a session in progress: Run returns the cancellation at once, not after the window
// (RFC-0008 §5 R6; the trace of the session stops with it).
func TestCloseCancelsSession(t *testing.T) {
	s, err := New(WithInsecureNoAuth())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	rc, _ := collector.Named("cpu-high")
	rc.Window = 10 * time.Second
	done := make(chan error, 1)
	go func() {
		_, err := s.Run(context.Background(), rc)
		done <- err
	}()
	time.Sleep(100 * time.Millisecond)
	start := time.Now()
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run after Close: err = %v, want context.Canceled", err)
		}
		if took := time.Since(start); took > 5*time.Second {
			t.Fatalf("Run returned after %v, want at once", took)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Run did not return after Close")
	}
}

// TestRunTraceRecipe checks that a session with the trace runs end to end: the trace is kept out of the profile analysis (pprof parse)
// and raises no warning, and the other profiles are analysed (RFC-0008 §5 R6; BE-F3-007 reads the trace).
func TestRunTraceRecipe(t *testing.T) {
	s, err := New(WithInsecureNoAuth())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	rc, _ := collector.Named("gc-latency")
	rc.TraceWindow = 300 * time.Millisecond
	rep, err := s.Run(context.Background(), rc)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if rep == nil {
		t.Fatal("Run returned no report")
	}
	for _, w := range rep.Warnings {
		if strings.Contains(w, "trace") {
			t.Errorf("warning about the trace: %q", w)
		}
	}
}

// TestTraceDownload checks that the trace of a session is not served for download: GET .../profiles/trace answers 404 not_found, the
// same as a kind the session did not take, while the allocation profile of the same session still downloads (RFC-0008 §7 with the
// decision of RFC-0012 §10.1; RFC-0009 §10.1).
func TestTraceDownload(t *testing.T) {
	s, err := New(WithInsecureNoAuth())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	resp, err := srv.Client().Post(srv.URL+"/sessions", "application/json", strings.NewReader(`{"recipe":"gc-latency","window":"1s"}`))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST /sessions: status %d, want 202", resp.StatusCode)
	}
	waitDone(t, srv, out.ID)

	trResp, err := srv.Client().Get(srv.URL + "/sessions/" + out.ID + "/profiles/trace")
	if err != nil {
		t.Fatal(err)
	}
	_ = trResp.Body.Close()
	if trResp.StatusCode != http.StatusNotFound {
		t.Fatalf("GET profiles/trace: status %d, want 404", trResp.StatusCode)
	}
	allocResp, err := srv.Client().Get(srv.URL + "/sessions/" + out.ID + "/profiles/allocs")
	if err != nil {
		t.Fatal(err)
	}
	_ = allocResp.Body.Close()
	if allocResp.StatusCode != http.StatusOK {
		t.Fatalf("GET profiles/allocs: status %d, want 200", allocResp.StatusCode)
	}
}

// TestTraceWindowLimit checks that a trace recipe whose window is above MaxTraceWindow is refused with 400 invalid_window, and not cut
// (RFC-0012 §5 R3).
func TestTraceWindowLimit(t *testing.T) {
	s, err := New(WithInsecureNoAuth())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	resp, err := srv.Client().Post(srv.URL+"/sessions", "application/json", strings.NewReader(`{"recipe":"gc-latency","window":"31s"}`))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), `"code":"invalid_window"`) {
		t.Fatalf("status %d, body %s; want 400 invalid_window", resp.StatusCode, body)
	}
}

// TestRunRecentTraceSkipped checks that a session that asks for the recent trace without a recorder still ends with a report and no
// warning: the skipped trace goes to the analysis without bytes, so only its reason is kept (BE-F3-006 review).
func TestRunRecentTraceSkipped(t *testing.T) {
	s, err := New(WithInsecureNoAuth())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	rep, err := s.Run(context.Background(), collector.Recipe{Name: "recent", Kinds: []collector.Kind{"trace", "allocs"}, RecentTrace: true})
	if err != nil || rep == nil {
		t.Fatalf("Run: rep=%v err=%v", rep, err)
	}
	if len(rep.Warnings) != 0 {
		t.Errorf("Warnings = %v, want none", rep.Warnings)
	}
}
