// File extcall_test.go checks io.slow_external_call (RFC-0007 §5 R1, §9 T5; PRJ-08 §3, first layer) on synthetic goroutine dumps.

package ioint

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// fetch is a goroutine waiting for a response: the poller, the HTTP round trip and the application call at line 12.
var fetch = netWait + httpClient + userFrame("cl.Fetch", 12)

// TestExtCallFires is R1: 60 goroutines waiting in the poller under an HTTP round trip give one finding on the application call, with
// confidence medium and the subtype http.
func TestExtCallFires(t *testing.T) {
	fs := run(t, extCall{}, dumpBundle(t, dumpText(blk{n: 60, state: "IO wait", stack: fetch})))
	if len(fs) != 1 {
		t.Fatalf("findings = %d, want 1: %+v", len(fs), fs)
	}
	f := fs[0]
	if f.Code != "io.slow_external_call" || f.Subtype != "http" || f.Confidence != report.ConfidenceMedium {
		t.Errorf("finding = %s/%s/%s, want io.slow_external_call/http/medium", f.Code, f.Subtype, f.Confidence)
	}
	if f.Location.Function != testModule+"/cl.Fetch" || f.Location.Line != 12 {
		t.Errorf("location = %s:%d, want cl.Fetch:12", f.Location.Function, f.Location.Line)
	}
	if e := evidence(t, f, "waiting_goroutines"); e.Value != 60 || e.Threshold != 50 {
		t.Errorf("waiting_goroutines = %v over %v, want 60 over 50", e.Value, e.Threshold)
	}
}

// TestExtCallNotFires is the threshold of R1: 50 goroutines is not above extcall_min_goroutines, and 49 is not either.
func TestExtCallNotFires(t *testing.T) {
	for _, n := range []int{49, 50} {
		fs := run(t, extCall{}, dumpBundle(t, dumpText(blk{n: n, state: "IO wait", stack: fetch})))
		if len(fs) != 0 {
			t.Errorf("%d goroutines: findings = %+v, want none", n, fs)
		}
	}
}

// TestExtCallByMinutes is the rule's second trigger: 3 goroutines that have waited 2 minutes have no timeout, and the note says so.
func TestExtCallByMinutes(t *testing.T) {
	fs := run(t, extCall{}, dumpBundle(t, dumpText(blk{n: 3, state: "IO wait", minutes: 2, stack: fetch})))
	if len(fs) != 1 {
		t.Fatalf("findings = %d, want 1: %+v", len(fs), fs)
	}
	if e := evidence(t, fs[0], "wait_minutes"); !strings.Contains(e.Note, "no timeout") {
		t.Errorf("note = %q, want it to say no timeout", e.Note)
	}
}

// TestExtCallSQL is the database destination: a wait under database/sql gives the subtype database.
func TestExtCallSQL(t *testing.T) {
	stack := netWait + sqlQuery + userFrame("repo.Load", 7)
	fs := run(t, extCall{}, dumpBundle(t, dumpText(blk{n: 60, state: "IO wait", stack: stack})))
	if len(fs) != 1 || fs[0].Subtype != "database" {
		t.Fatalf("findings = %+v, want one with subtype database", fs)
	}
}

// TestServerIdle is T5 of the rule: 200 server goroutines in IO wait, reading the next request, are not a slow external call.
func TestServerIdle(t *testing.T) {
	stack := netWait + httpServe + userFrame("app.Handle", 3)
	fs := run(t, extCall{}, dumpBundle(t, dumpText(blk{n: 200, state: "IO wait", stack: stack})))
	if len(fs) != 0 {
		t.Errorf("findings = %+v, want none for an idle server", fs)
	}
}

// TestExtCallNoDump is the state of a session without goroutine dump: the rule is not evaluable (RFC-0007 §6).
func TestExtCallNoDump(t *testing.T) {
	_, err := extCall{}.Detect(context.Background(), load(t), detector.DefaultThresholds())
	if !errors.Is(err, detector.ErrNotEvaluable) {
		t.Errorf("err = %v, want ErrNotEvaluable", err)
	}
}
