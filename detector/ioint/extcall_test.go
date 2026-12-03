// File extcall_test.go checks io.slow_external_call (RFC-0007 §5 R1, §9 T5; PRJ-08 §3, first layer) on synthetic goroutine dumps.

package ioint

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// fetch is a goroutine waiting for a response: the poller, the HTTP round trip and the application call at line 12.
var fetch = netWait + httpClient + userFrame("cl.Fetch", 12)

// TestExtCallFires is R1: 60 goroutines waiting in the poller under an HTTP round trip give one finding on the application call, with
// the subtype http. A single portrait does not say growth, so the confidence is low (RFC-0007 §5 R1, 2026-11-26).
func TestExtCallFires(t *testing.T) {
	fs := run(t, extCall{}, dumpBundle(t, dumpText(blk{n: 60, state: "IO wait", stack: fetch})))
	if len(fs) != 1 {
		t.Fatalf("findings = %d, want 1: %+v", len(fs), fs)
	}
	f := fs[0]
	if f.Code != "io.slow_external_call" || f.Subtype != "http" || f.Confidence != report.ConfidenceLow {
		t.Errorf("finding = %s/%s/%s, want io.slow_external_call/http/low", f.Code, f.Subtype, f.Confidence)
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

// TestExtCallGrowth is the growth of R1 with a pair of portraits: the group had 10 goroutines in the first and 60 in the second, so the
// evidence says it grew by 50, and the second portrait's dump gives the count of the finding.
func TestExtCallGrowth(t *testing.T) {
	t0 := time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)
	first := analysistest.Profile("goroutine", report.KindGoroutine, "goroutine", "count", growthSample(10))
	first.TakenAt = t0
	second := analysistest.Profile("goroutine", report.KindGoroutine, "goroutine", "count", growthSample(60))
	second.TakenAt = t0.Add(2 * time.Second)
	second.Text = dumpText(blk{n: 60, state: "IO wait", stack: fetch})
	fs := run(t, extCall{}, load(t, first, second))
	if len(fs) != 1 {
		t.Fatalf("findings = %+v, want 1", fs)
	}
	if e := evidence(t, fs[0], "growth"); e.Value != 50 || !strings.Contains(e.Note, "grew") {
		t.Errorf("growth = %v note %q, want 50 and grew", e.Value, e.Note)
	}
}

// TestExtCallNoGrowthWithoutPair is the single portrait: no growth evidence, because a portrait does not say growth (PRJ-04 §6 rule 2).
func TestExtCallNoGrowthWithoutPair(t *testing.T) {
	fs := run(t, extCall{}, dumpBundle(t, dumpText(blk{n: 60, state: "IO wait", stack: fetch})))
	if len(fs) != 1 {
		t.Fatalf("findings = %+v, want 1", fs)
	}
	for _, e := range fs[0].Evidence {
		if e.Metric == "growth" {
			t.Errorf("growth evidence with one portrait: %+v", e)
		}
	}
}

// TestExtCallGrowthWithoutValue is the state of a pair whose profile has no goroutine value: the growth is not said, and the rule still
// fires on the dump.
func TestExtCallGrowthWithoutValue(t *testing.T) {
	t0 := time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)
	first := analysistest.Profile("goroutine", report.KindGoroutine, "other", "count", growthSample(10))
	first.TakenAt = t0
	second := analysistest.Profile("goroutine", report.KindGoroutine, "other", "count", growthSample(60))
	second.TakenAt = t0.Add(2 * time.Second)
	second.Text = dumpText(blk{n: 60, state: "IO wait", stack: fetch})
	fs := run(t, extCall{}, load(t, first, second))
	if len(fs) != 1 {
		t.Fatalf("findings = %+v, want 1", fs)
	}
	for _, e := range fs[0].Evidence {
		if e.Metric == "growth" {
			t.Errorf("growth without a goroutine value: %+v", e)
		}
	}
}

// TestExtCallHandlerCall is the common server case: a request handler (under net/http.(*conn).serve) waiting for the response of an
// outbound HTTP call is a slow external call at the handler's line, not an idle server (RFC-0007 §5 R1, §9 T5).
func TestExtCallHandlerCall(t *testing.T) {
	stack := netWait + httpClient + userFrame("cl.Fetch", 12) + userFrame("app.Handle", 3) + httpServe
	fs := run(t, extCall{}, dumpBundle(t, dumpText(blk{n: 60, state: "IO wait", stack: stack})))
	if len(fs) != 1 || fs[0].Location.Function != testModule+"/cl.Fetch" {
		t.Fatalf("findings = %+v, want one on cl.Fetch", fs)
	}
}

// TestExtCallPairNoGrowthNoFire is the count of R1 in a pair of portraits: 60 goroutines in roundTrip in both, with no minutes, is high
// concurrency in flight, not a slow call. With a pair, a count fires only when the group grew or has waited the minutes (RFC-0007 §5 R1).
func TestExtCallPairNoGrowthNoFire(t *testing.T) {
	t0 := time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)
	first := analysistest.Profile("goroutine", report.KindGoroutine, "goroutine", "count", growthSample(60))
	first.TakenAt = t0
	second := analysistest.Profile("goroutine", report.KindGoroutine, "goroutine", "count", growthSample(60))
	second.TakenAt = t0.Add(2 * time.Second)
	second.Text = dumpText(blk{n: 60, state: "IO wait", stack: fetch})
	fs := run(t, extCall{}, load(t, first, second))
	if len(fs) != 0 {
		t.Errorf("findings = %+v, want none: a pair with no growth and no minutes", fs)
	}
}

// TestExtCallHandlerGrowth is the growth of the handler case: the growth of cl.Fetch, which the pair measures at the same site as the
// dump (the first user frame), reaches the finding of a handler waiting for an outbound call.
func TestExtCallHandlerGrowth(t *testing.T) {
	t0 := time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)
	first := analysistest.Profile("goroutine", report.KindGoroutine, "goroutine", "count", growthSample(10))
	first.TakenAt = t0
	second := analysistest.Profile("goroutine", report.KindGoroutine, "goroutine", "count", growthSample(60))
	second.TakenAt = t0.Add(2 * time.Second)
	stack := netWait + httpClient + userFrame("cl.Fetch", 12) + userFrame("app.Handle", 3) + httpServe
	second.Text = dumpText(blk{n: 60, state: "IO wait", stack: stack})
	fs := run(t, extCall{}, load(t, first, second))
	if len(fs) != 1 || fs[0].Location.Function != testModule+"/cl.Fetch" {
		t.Fatalf("findings = %+v, want one on cl.Fetch", fs)
	}
	if e := evidence(t, fs[0], "growth"); e.Value != 50 {
		t.Errorf("growth = %v, want 50 on the handler's call site", e.Value)
	}
}

// TestExtCallMinutesExact is the boundary of R1's time trigger: a wait of exactly extcall_min_minutes (1) is enough, because the
// comparison is >=. The group has no timeout, so the note says so.
func TestExtCallMinutesExact(t *testing.T) {
	fs := run(t, extCall{}, dumpBundle(t, dumpText(blk{n: 3, state: "IO wait", minutes: 1, stack: fetch})))
	if len(fs) != 1 {
		t.Fatalf("findings = %d, want 1 at exactly 1 minute: %+v", len(fs), fs)
	}
}

// TestExtCallZeroMinutesThreshold is the time trigger with extcall_min_minutes set to 0: a group that waited no minute does not
// trigger by time, because the wait must be above zero.
func TestExtCallZeroMinutesThreshold(t *testing.T) {
	b := dumpBundle(t, dumpText(blk{n: 3, state: "IO wait", stack: fetch}))
	th := detector.DefaultThresholds()
	th[thExtMinutes] = 0
	fs, err := extCall{}.Detect(context.Background(), b, th)
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if len(fs) != 0 {
		t.Errorf("findings = %+v, want none for a zero wait under a zero threshold", fs)
	}
}

// TestGrowthEvidenceNoGrowth is the boundary of the growth note: zero goroutines gained is not growth (the rule is n > 0).
func TestGrowthEvidenceNoGrowth(t *testing.T) {
	if e := growthEvidence(0); !strings.Contains(e.Note, "did not grow") {
		t.Errorf("note = %q for 0 gained, want it to say the group did not grow", e.Note)
	}
	if e := growthEvidence(2); !strings.Contains(e.Note, "grew between") {
		t.Errorf("note = %q for 2 gained, want it to say the group grew", e.Note)
	}
}

// TestDestinationNote names the destination of the wait: HTTP for the http subtype, database for any other.
func TestDestinationNote(t *testing.T) {
	if got := destinationNote("http"); !strings.Contains(got, "HTTP") {
		t.Errorf("destinationNote(http) = %q, want HTTP", got)
	}
	if got := destinationNote("database"); !strings.Contains(got, "database") {
		t.Errorf("destinationNote(database) = %q, want database", got)
	}
}

// TestSiteOfAllRuntime is the state without an application frame: a stack of runtime frames only has no site to open.
func TestSiteOfAllRuntime(t *testing.T) {
	stack := []analysis.Frame{
		{Function: "runtime.gopark", Origin: report.OriginRuntime},
		{Function: "runtime.chanrecv", Origin: report.OriginRuntime},
	}
	if _, _, ok := siteOf(stack); ok {
		t.Errorf("siteOf(runtime-only stack): ok = true, want false")
	}
}
