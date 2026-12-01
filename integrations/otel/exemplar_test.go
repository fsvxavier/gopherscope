// File exemplar_test.go tests the link between a finding and a trace: the exemplar of gopherscope.findings and the log attribute
// gopherscope.finding.exemplar.trace_id (RFC-0014 T11, T12; RFC-0017 §5 R5, R6). It runs with the default exemplar filter of the SDK, which
// keeps only the sampled contexts (RFC-0017 F7).

package otelscope

import (
	"encoding/hex"
	"slices"
	"testing"

	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/report"
)

// reqTrace is a valid trace id of 32 hexadecimal digits, the one of a request.
const reqTrace = "4bf92f3577b34da6a3ce929d0e0e4736"

// sessionWithExemplars returns fullSession whose first finding carries ex as its exemplars.
func sessionWithExemplars(ex []report.Exemplar) []gopherscope.Event {
	evs := fullSession("sess-1")
	evs[3].Report.Findings[0].Exemplars = ex
	return evs
}

// findingExemplars returns the trace ids, in hexadecimal, of the exemplars of every point of gopherscope.findings.
func findingExemplars(t *testing.T, h *harness) []string {
	t.Helper()
	m, ok := h.metrics(t)[metricFindings]
	if !ok {
		return nil
	}
	sum, ok := m.Data.(metricdata.Sum[int64])
	if !ok {
		t.Fatalf("%s is %T, want an int64 sum", metricFindings, m.Data)
	}
	var out []string
	for _, dp := range sum.DataPoints {
		for _, e := range dp.Exemplars {
			out = append(out, hex.EncodeToString(e.TraceID))
		}
	}
	return out
}

// TestFindingExemplarFromRequestTrace (T11): a finding whose first exemplar is a trace_id makes its point of gopherscope.findings carry
// the exemplar of that trace.
func TestFindingExemplarFromRequestTrace(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options()...)
	for _, ev := range sessionWithExemplars([]report.Exemplar{{Label: "trace_id", Value: reqTrace}}) {
		obs(ev)
	}
	// cpu.hot_path carries the request trace; mem.leak has no exemplar and takes the session trace (R5 step 2).
	got := findingExemplars(t, h)
	if !slices.Contains(got, reqTrace) {
		t.Fatalf("exemplars of gopherscope.findings = %v, want %s among them", got, reqTrace)
	}
}

// TestFindingExemplarFromSession (T11): a finding without exemplar takes the trace of the sampled session span.
func TestFindingExemplarFromSession(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options()...)
	for _, ev := range fullSession("sess-1") {
		obs(ev)
	}
	sessions := h.endedNamed(spanSession)
	if len(sessions) != 1 {
		t.Fatalf("session spans = %d, want 1", len(sessions))
	}
	want := sessions[0].SpanContext().TraceID().String()
	got := findingExemplars(t, h)
	if len(got) == 0 {
		t.Fatalf("no exemplar on gopherscope.findings, want the session trace %s", want)
	}
	for _, id := range got {
		if id != want {
			t.Errorf("exemplar trace = %s, want the session trace %s", id, want)
		}
	}
}

// TestFindingNoExemplarWithoutTrace (T11): with the spans off and no exemplar, the points carry no exemplar.
func TestFindingNoExemplarWithoutTrace(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options(WithoutTraces())...)
	for _, ev := range fullSession("sess-1") {
		obs(ev)
	}
	if got := findingExemplars(t, h); len(got) != 0 {
		t.Fatalf("exemplars = %v, want none", got)
	}
}

// TestFindingBadExemplarFallsBack (T11): a trace_id that is not hexadecimal of 32 digits falls back to the session trace, without a panic.
func TestFindingBadExemplarFallsBack(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options()...)
	for _, ev := range sessionWithExemplars([]report.Exemplar{{Label: "trace_id", Value: "xyz"}}) {
		obs(ev)
	}
	sessions := h.endedNamed(spanSession)
	if len(sessions) != 1 {
		t.Fatalf("session spans = %d, want 1", len(sessions))
	}
	want := sessions[0].SpanContext().TraceID().String()
	got := findingExemplars(t, h)
	if len(got) == 0 {
		t.Fatalf("no exemplar, want the session trace %s", want)
	}
	for _, id := range got {
		if id != want {
			t.Errorf("exemplar trace = %s, want the session trace %s", id, want)
		}
	}
}

// TestLogExemplarTraceID (T12): the log record of a finding carries gopherscope.finding.exemplar.trace_id only when its first exemplar is
// labelled trace_id.
func TestLogExemplarTraceID(t *testing.T) {
	h := newHarness(t)
	evs := fullSession("sess-1")
	evs[3].Report.Findings[0].Exemplars = []report.Exemplar{{Label: "trace_id", Value: reqTrace}}
	evs[3].Report.Findings[1].Exemplars = []report.Exemplar{{Label: "route", Value: "/pay"}}
	obs := Observer(h.options()...)
	for _, ev := range evs {
		obs(ev)
	}
	recs := h.logs.records()
	if len(recs) != 2 {
		t.Fatalf("log records = %d, want 2", len(recs))
	}
	v, ok := attrOf2(&recs[0], attrFindingExemplarTraceID)
	if !ok || v.AsString() != reqTrace {
		t.Errorf("record of cpu.hot_path: %s = %q (present %v), want %q", attrFindingExemplarTraceID, v.AsString(), ok, reqTrace)
	}
	if _, ok := attrOf2(&recs[1], attrFindingExemplarTraceID); ok {
		t.Errorf("record of mem.leak carries %s without a trace_id exemplar", attrFindingExemplarTraceID)
	}
}
