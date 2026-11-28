// File coverage_test.go tests the edges of the observer that the scenario tests do not reach: a session without report, a repeated
// session id, an instrument the SDK refused, a finding without catalogue text and a stack of an unexpected shape (RFC-0014 §7).

package otelscope

import (
	"fmt"
	"testing"

	"go.opentelemetry.io/otel/codes"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/report"
)

// TestEndWithoutReport: an end event without report closes the span and counts nothing.
func TestEndWithoutReport(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options()...)
	obs(event(gopherscope.EventSessionStart, t0))
	obs(event(gopherscope.EventSessionEnd, t0.Add(1)))
	if got := len(h.endedNamed(spanSession)); got != 1 {
		t.Errorf("session spans = %d, want 1", got)
	}
	if _, ok := h.metrics(t)[metricSessions]; ok {
		t.Error("an end without report was counted as a session")
	}
}

// TestDuplicateSessionAbandoned: a second start with the id of an open session ends the first span with the error "abandoned".
func TestDuplicateSessionAbandoned(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options()...)
	obs(event(gopherscope.EventSessionStart, t0))
	obs(event(gopherscope.EventSessionStart, t0.Add(1)))
	ended := h.endedNamed(spanSession)
	if len(ended) != 1 || ended[0].Status().Code != codes.Error || ended[0].Status().Description != "abandoned" {
		t.Fatalf("ended session spans = %v, want one with the status error abandoned", ended)
	}
}

// TestAbandonWithoutTraces: with the traces off, the eviction of the oldest sessions has no span to end and does not panic.
func TestAbandonWithoutTraces(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options(WithoutTraces())...)
	for i := 0; i < maxSessions+2; i++ {
		ev := event(gopherscope.EventSessionStart, t0)
		ev.SessionID = fmt.Sprintf("s%d", i)
		obs(ev)
	}
	if len(h.spans.Ended()) != 0 {
		t.Errorf("spans with the traces off = %d, want 0", len(h.spans.Ended()))
	}
}

// TestNilInstruments: an instrument the SDK refused stays nil, and the records that would go to it are dropped without a panic.
func TestNilInstruments(t *testing.T) {
	h := newHarness(t)
	o := newObserver(h.options()...)
	o.findingsCounter, o.deniedCounter = nil, nil
	o.handle(event(gopherscope.EventSessionStart, t0))
	end := event(gopherscope.EventSessionEnd, t0.Add(1))
	end.Report = &report.Report{Session: report.Session{State: report.StateDone}, Findings: []report.Finding{finding("cpu.hot_path", report.SeverityHigh, 1)}}
	o.handle(end)
	den := event(gopherscope.EventDenied, t0)
	den.Reason = "rate_limited"
	o.handle(den)
	m := h.metrics(t)
	if _, ok := m[metricFindings]; ok {
		t.Error("findings counted without the instrument")
	}
	if _, ok := m[metricDenied]; ok {
		t.Error("denied counted without the instrument")
	}
	if _, ok := m[metricSessions]; !ok {
		t.Error("the sessions counter was lost")
	}
}

// TestTitleFallback: a code without catalogue text has its code as the body of the log record.
func TestTitleFallback(t *testing.T) {
	if got := titleEN(report.Finding{Code: "no.such.code"}); got != "no.such.code" {
		t.Errorf("titleEN = %q, want the code", got)
	}
}

// TestParseGoid: a stack with fewer than two fields gives 0, and a well-formed one gives its number.
func TestParseGoid(t *testing.T) {
	if got := parseGoid([]byte("x")); got != 0 {
		t.Errorf("parseGoid(short) = %d, want 0", got)
	}
	if got := parseGoid([]byte("goroutine 42 [running]:")); got != 42 {
		t.Errorf("parseGoid = %d, want 42", got)
	}
}
