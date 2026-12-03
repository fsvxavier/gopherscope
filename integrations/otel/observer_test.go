// File observer_test.go tests the translation of the session events into spans, metrics and log records (RFC-0014 §3, §5 R1 to R7,
// §9 T1 to T3, T7 to T10). The providers are in memory, from harness_test.go.

package otelscope

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/integrations/otel/otelscopetest"
	"github.com/fsvxavier/gopherscope/report"
)

// t0 is the instant of the first event of every test session.
var t0 = time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)

// event returns an event of kind for session "sess-1", recipe "cpu-high", trigger "manual", at the given instant.
func event(kind gopherscope.EventKind, at time.Time) gopherscope.Event {
	return gopherscope.Event{Kind: kind, Time: at, SessionID: "sess-1", Recipe: "cpu-high", Trigger: "manual"}
}

// finding returns a finding with the given code and severity, located at line of main.go.
func finding(code string, sev report.Severity, line int) report.Finding {
	return report.Finding{Code: code, Severity: sev, Confidence: report.ConfidenceHigh, Profile: "cpu", Attribution: report.AttributionUser,
		Location: report.Location{Function: "main.hot", File: "main.go", Line: line},
		Evidence: []report.Evidence{{Metric: "share", Value: 0.42, Unit: "ratio", Threshold: 0.1}}}
}

// fullSession returns the events of a session with a collect step and an analyze step, which ends at t0 plus 2.5 s with two findings:
// cpu.hot_path (high) and mem.leak (low).
func fullSession(id string) []gopherscope.Event {
	at := func(d time.Duration) time.Time { return t0.Add(d) }
	start := event(gopherscope.EventSessionStart, at(0))
	collect := event(gopherscope.EventStepEnd, at(2*time.Second))
	collect.Step = &gopherscope.StepInfo{Name: "collect:cpu", Start: at(0), End: at(2 * time.Second)}
	analyze := event(gopherscope.EventStepEnd, at(2500*time.Millisecond))
	analyze.Step = &gopherscope.StepInfo{Name: "analyze", Start: at(2 * time.Second), End: at(2500 * time.Millisecond)}
	end := event(gopherscope.EventSessionEnd, at(2500*time.Millisecond))
	end.Report = &report.Report{
		Session:  report.Session{ID: "sess-1", State: report.StateDone, Recipe: "cpu-high", Trigger: "manual"},
		Findings: []report.Finding{finding("cpu.hot_path", report.SeverityHigh, 12), finding("mem.leak", report.SeverityLow, 0)},
		Summary:  report.Summary{MaxSeverity: report.SeverityHigh},
	}
	evs := []gopherscope.Event{start, collect, analyze, end}
	for i := range evs {
		evs[i].SessionID = id
	}
	return evs
}

// intSum returns the sum of the points of an int64 sum metric.
func intSum(t *testing.T, m metricdata.Metrics) int64 {
	t.Helper()
	s, ok := m.Data.(metricdata.Sum[int64])
	if !ok {
		t.Fatalf("%s is not an int64 sum: %T", m.Name, m.Data)
	}
	var total int64
	for _, dp := range s.DataPoints {
		total += dp.Value
	}
	return total
}

// attrOf returns the value of key in the attributes of a span, if any.
func attrOf(s sdktrace.ReadOnlySpan, key string) (attribute.Value, bool) {
	for _, kv := range s.Attributes() {
		if string(kv.Key) == key {
			return kv.Value, true
		}
	}
	return attribute.Value{}, false
}

// TestSessionTelemetry (T1): a session with two findings and two steps becomes one session span with its children, the counters and the
// histogram of the catalogue, and one log record per finding, correlated with the session span.
func TestSessionTelemetry(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options()...)
	for _, ev := range fullSession("sess-1") {
		obs(ev)
	}

	sessions := h.endedNamed(spanSession)
	if len(sessions) != 1 {
		t.Fatalf("session spans = %d, want 1", len(sessions))
	}
	sess := sessions[0]
	for key, want := range map[string]string{"gopherscope.session.id": "sess-1", "gopherscope.recipe": "cpu-high",
		"gopherscope.trigger": "manual", "gopherscope.session.state": "done", "gopherscope.max_severity": "high"} {
		if v, ok := attrOf(sess, key); !ok || v.AsString() != want {
			t.Errorf("session attribute %s = %q (present %v), want %q", key, v.AsString(), ok, want)
		}
	}
	if v, ok := attrOf(sess, "gopherscope.findings.count"); !ok || v.AsInt64() != 2 {
		t.Errorf("findings.count = %v, want 2", v.AsInt64())
	}

	collects := h.endedNamed(spanCollect)
	analyzes := h.endedNamed(spanAnalyze)
	if len(collects) != 1 || len(analyzes) != 1 {
		t.Fatalf("step spans: collect %d, analyze %d, want 1 and 1", len(collects), len(analyzes))
	}
	for _, c := range []sdktrace.ReadOnlySpan{collects[0], analyzes[0]} {
		if c.Parent().SpanID() != sess.SpanContext().SpanID() {
			t.Errorf("step span %s is not a child of the session span", c.Name())
		}
	}
	if v, _ := attrOf(collects[0], "gopherscope.profile.kind"); v.AsString() != "cpu" {
		t.Errorf("profile.kind = %q, want cpu", v.AsString())
	}

	m := h.metrics(t)
	if got := intSum(t, m[metricSessions]); got != 1 {
		t.Errorf("sessions = %d, want 1", got)
	}
	if got := intSum(t, m[metricFindings]); got != 2 {
		t.Errorf("findings = %d, want 2", got)
	}
	hist, ok := m[metricSessionDuration].Data.(metricdata.Histogram[float64])
	if !ok || len(hist.DataPoints) != 1 || hist.DataPoints[0].Count != 1 {
		t.Fatalf("session.duration = %+v, want one point", m[metricSessionDuration].Data)
	}
	if got := hist.DataPoints[0].Sum; got != 2.5 {
		t.Errorf("session.duration sum = %v s, want 2.5", got)
	}

	logs := h.logs.records()
	if len(logs) != 2 {
		t.Fatalf("log records = %d, want 2", len(logs))
	}
	for _, r := range logs {
		if r.EventName() != logFinding {
			t.Errorf("event name = %q, want %q", r.EventName(), logFinding)
		}
		if r.TraceID() != sess.SpanContext().TraceID() || r.SpanID() != sess.SpanContext().SpanID() {
			t.Errorf("log record is not correlated with the session span")
		}
	}
}

// TestSpanTimestamps (R4): the session span starts and ends at the instants of its events, not at the clock of the test.
func TestSpanTimestamps(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options()...)
	for _, ev := range fullSession("sess-1") {
		obs(ev)
	}
	s := h.endedNamed(spanSession)[0]
	if !s.StartTime().Equal(t0) {
		t.Errorf("session start = %v, want %v", s.StartTime(), t0)
	}
	if want := t0.Add(2500 * time.Millisecond); !s.EndTime().Equal(want) {
		t.Errorf("session end = %v, want %v", s.EndTime(), want)
	}
}

// TestParentIsLink (T2): a parent with a valid span context gives the session span a new trace, no parent and one link to that context.
func TestParentIsLink(t *testing.T) {
	h := newHarness(t)
	ctx, req := h.tp.Tracer("request").Start(context.Background(), "GET /")
	defer req.End()

	evs := fullSession("sess-1")
	evs[0].Parent = ctx
	obs := Observer(h.options()...)
	for _, ev := range evs {
		obs(ev)
	}
	s := h.endedNamed(spanSession)[0]
	if s.SpanContext().TraceID() == req.SpanContext().TraceID() {
		t.Error("session span has the trace of the request; it must start a new trace (R4)")
	}
	if s.Parent().IsValid() {
		t.Error("session span has a parent; it must be a root (R4)")
	}
	if links := s.Links(); len(links) != 1 || links[0].SpanContext.TraceID() != req.SpanContext().TraceID() {
		t.Errorf("links = %+v, want one link to the request", links)
	}
}

// TestParentNil (T2): a nil parent or a parent without span gives no link and no panic.
func TestParentNil(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options()...)
	evs := fullSession("nil-parent")
	evs[0].Parent = nil
	evs2 := fullSession("no-span")
	evs2[0].Parent = context.Background()
	for _, ev := range append(evs, evs2...) {
		obs(ev)
	}
	for _, s := range h.endedNamed(spanSession) {
		if len(s.Links()) != 0 {
			t.Errorf("session span %v has links without a span context", s.Attributes())
		}
	}
}

// TestFailedAndCanceled (T3): a failed session marks its span with an error and counts state failed; a cancelled one counts state
// canceled and its span carries no error.
func TestFailedAndCanceled(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options()...)
	for _, state := range []report.State{report.StateFailed, report.StateCanceled} {
		id := string(state)
		evs := fullSession(id)
		evs[3].Report.Session.State = state
		for _, ev := range evs {
			obs(ev)
		}
	}
	byID := map[string]sdktrace.ReadOnlySpan{}
	for _, s := range h.endedNamed(spanSession) {
		v, _ := attrOf(s, "gopherscope.session.id")
		byID[v.AsString()] = s
	}
	if byID["failed"].Status().Code != codes.Error {
		t.Errorf("failed session status = %v, want Error", byID["failed"].Status().Code)
	}
	if byID["canceled"].Status().Code == codes.Error {
		t.Errorf("canceled session has an error status")
	}
	m := h.metrics(t)
	seen := map[string]bool{}
	for _, dp := range m[metricSessions].Data.(metricdata.Sum[int64]).DataPoints {
		v, _ := dp.Attributes.Value("gopherscope.session.state")
		seen[v.AsString()] = true
	}
	if !seen["failed"] || !seen["canceled"] {
		t.Errorf("sessions counter states = %v, want failed and canceled", seen)
	}
}

// TestSkippedStep (R5): a skipped step carries gopherscope.step.skipped with the reason.
func TestSkippedStep(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options()...)
	ev := event(gopherscope.EventStepEnd, t0)
	ev.Step = &gopherscope.StepInfo{Name: "collect:heap", Start: t0, End: t0, Skipped: "profile disabled"}
	obs(ev)
	s := h.endedNamed(spanCollect)[0]
	if v, ok := attrOf(s, "gopherscope.step.skipped"); !ok || v.AsString() != "profile disabled" {
		t.Errorf("step.skipped = %q (present %v), want the reason", v.AsString(), ok)
	}
}

// TestDeniedMetric (R6): a denied request adds to gopherscope.denied with its reason, and creates neither a span nor a log record.
func TestDeniedMetric(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options()...)
	ev := event(gopherscope.EventDenied, t0)
	ev.Reason = "rate_limited"
	obs(ev)

	m := h.metrics(t)
	if got := intSum(t, m[metricDenied]); got != 1 {
		t.Errorf("denied = %d, want 1", got)
	}
	dp := m[metricDenied].Data.(metricdata.Sum[int64]).DataPoints[0]
	if v, _ := dp.Attributes.Value("gopherscope.denied.reason"); v.AsString() != "rate_limited" {
		t.Errorf("denied.reason = %q, want rate_limited", v.AsString())
	}
	if len(h.spans.Ended()) != 0 {
		t.Errorf("a denied request created %d spans, want none", len(h.spans.Ended()))
	}
	if len(h.logs.records()) != 0 {
		t.Errorf("a denied request created log records, want none")
	}
}

// TestSeverityMapping (T10): critical and high are ERROR, medium WARN, low and info INFO; SeverityText keeps the original value; the body
// is the title in en-US; code.line.number is absent when the line is 0.
func TestSeverityMapping(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options()...)
	end := event(gopherscope.EventSessionEnd, t0)
	end.Report = &report.Report{Session: report.Session{State: report.StateDone}, Findings: []report.Finding{
		finding("cpu.hot_path", report.SeverityCritical, 3),
		finding("cpu.hot_path", report.SeverityHigh, 0),
		finding("cpu.hot_path", report.SeverityMedium, 3),
		finding("cpu.hot_path", report.SeverityLow, 3),
		finding("cpu.hot_path", report.SeverityInfo, 3),
	}}
	obs(end)

	wantText := []string{"critical", "high", "medium", "low", "info"}
	wantLevel := []log.Severity{log.SeverityError, log.SeverityError, log.SeverityWarn, log.SeverityInfo, log.SeverityInfo}
	logs := h.logs.records()
	if len(logs) != len(wantText) {
		t.Fatalf("records = %d, want %d", len(logs), len(wantText))
	}
	for i, r := range logs {
		if r.Severity() != wantLevel[i] {
			t.Errorf("record %d level = %v, want %v", i, r.Severity(), wantLevel[i])
		}
		if r.SeverityText() != wantText[i] {
			t.Errorf("record %d severity text = %q, want %q", i, r.SeverityText(), wantText[i])
		}
	}
	title, err := report.RenderText(end.Report.Findings[0], "en-US")
	if err != nil {
		t.Fatalf("RenderText: %v", err)
	}
	if got := logs[0].Body().AsString(); got != title.Title {
		t.Errorf("body = %q, want the en-US title %q", got, title.Title)
	}
	if _, ok := attrOf2(&logs[1], "code.line.number"); ok {
		t.Error("code.line.number present for line 0; it must be absent (R7)")
	}
	if _, ok := attrOf2(&logs[0], "code.line.number"); !ok {
		t.Error("code.line.number absent for line 3; it must be present (R7)")
	}
}

// attrOf2 returns the value of key in the attributes of a log record, if any.
func attrOf2(r interface {
	WalkAttributes(func(attribute.KeyValue) bool)
}, key string) (attribute.Value, bool) {
	var out attribute.Value
	found := false
	r.WalkAttributes(func(kv attribute.KeyValue) bool {
		if string(kv.Key) == key {
			out, found = kv.Value, true
			return false
		}
		return true
	})
	return out, found
}

// TestMinSeverity (T10): WithMinSeverity(high) turns only high and critical findings into log records; the counters do not change.
func TestMinSeverity(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options(WithMinSeverity(report.SeverityHigh))...)
	for _, ev := range fullSession("sess-1") {
		obs(ev)
	}
	if got := len(h.logs.records()); got != 1 {
		t.Errorf("log records = %d, want 1 (only the high finding)", got)
	}
	if got := intSum(t, h.metrics(t)[metricFindings]); got != 2 {
		t.Errorf("findings = %d, want 2 (the counter ignores the filter)", got)
	}
}

// TestWithout (T10): WithoutTraces, WithoutMetrics and WithoutLogs each switch off one signal and leave the others.
func TestWithout(t *testing.T) {
	cases := []struct {
		name                 string
		opt                  Option
		spans, metrics, logs bool
	}{
		{"WithoutTraces", WithoutTraces(), false, true, true},
		{"WithoutMetrics", WithoutMetrics(), true, false, true},
		{"WithoutLogs", WithoutLogs(), true, true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			obs := Observer(h.options(c.opt)...)
			for _, ev := range fullSession("sess-1") {
				obs(ev)
			}
			if got := len(h.spans.Ended()) > 0; got != c.spans {
				t.Errorf("spans present = %v, want %v", got, c.spans)
			}
			if got := len(h.metrics(t)) > 0; got != c.metrics {
				t.Errorf("metrics present = %v, want %v", got, c.metrics)
			}
			if got := len(h.logs.records()) > 0; got != c.logs {
				t.Errorf("logs present = %v, want %v", got, c.logs)
			}
		})
	}
}

// TestGlobalProviders (R3): without a provider option, the observer uses the global providers of the API, which the test swaps and
// restores.
func TestGlobalProviders(t *testing.T) {
	h := newHarness(t)
	prevTP, prevMP := otel.GetTracerProvider(), otel.GetMeterProvider()
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetMeterProvider(prevMP)
	})
	otel.SetTracerProvider(h.tp)
	otel.SetMeterProvider(h.mp)
	obs := Observer()
	for _, ev := range fullSession("sess-1") {
		obs(ev)
	}
	if len(h.endedNamed(spanSession)) != 1 {
		t.Error("the global tracer provider received no session span")
	}
	if got := intSum(t, h.metrics(t)[metricSessions]); got != 1 {
		t.Errorf("the global meter provider got sessions = %d, want 1", got)
	}
}

// catalogNames is the table of RFC-0014 §3, fixed here: every span, metric, event and attribute name the module may emit.
var catalogNames = map[string]bool{
	"gopherscope.session": true, "gopherscope.collect": true, "gopherscope.analyze": true,
	"gopherscope.sessions": true, "gopherscope.session.duration": true, "gopherscope.findings": true, "gopherscope.denied": true,
	"gopherscope.finding":    true,
	"gopherscope.session.id": true, "gopherscope.recipe": true, "gopherscope.trigger": true, "gopherscope.session.state": true,
	"gopherscope.findings.count": true, "gopherscope.max_severity": true, "gopherscope.profile.kind": true,
	"gopherscope.step.skipped": true, "gopherscope.detectors.count": true, "gopherscope.finding.code": true,
	"gopherscope.finding.severity": true, "gopherscope.finding.confidence": true, "gopherscope.denied.reason": true,
	"gopherscope.finding.profile": true, "gopherscope.finding.attribution": true,
	"gopherscope.finding.exemplar.trace_id": true,
	"gopherscope.finding.evidence.duration": true, "gopherscope.finding.evidence.size": true,
	"gopherscope.finding.evidence.count": true, "gopherscope.finding.evidence.ratio": true,
	"gopherscope.evidence.metric": true, "gopherscope.evidence.role": true,
	"code.function.name": true, "code.file.path": true, "code.line.number": true,
}

// TestCatalogClosed (T7): every name the module emits in a full run, with a denial, is in the table of RFC-0014 §3.
func TestCatalogClosed(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options()...)
	for _, ev := range fullSession("sess-1") {
		obs(ev)
	}
	denied := event(gopherscope.EventDenied, t0)
	denied.Reason = "busy"
	obs(denied)

	var spans, metrics, logs []string
	for _, s := range h.spans.Ended() {
		spans = append(spans, s.Name())
		for _, kv := range s.Attributes() {
			spans = append(spans, string(kv.Key))
		}
	}
	for name, m := range h.metrics(t) {
		metrics = append(metrics, name)
		switch d := m.Data.(type) {
		case metricdata.Sum[int64]:
			for _, dp := range d.DataPoints {
				iterSet(dp.Attributes, func(kv attribute.KeyValue) bool {
					metrics = append(metrics, string(kv.Key))
					return true
				})
			}
		case metricdata.Histogram[float64]:
			for _, dp := range d.DataPoints {
				iterSet(dp.Attributes, func(kv attribute.KeyValue) bool {
					metrics = append(metrics, string(kv.Key))
					return true
				})
			}
		}
	}
	for _, r := range h.logs.records() {
		logs = append(logs, r.EventName())
		r.WalkAttributes(func(kv attribute.KeyValue) bool {
			logs = append(logs, string(kv.Key))
			return true
		})
	}
	for _, name := range otelscopetest.Names(spans, metrics, logs) {
		if !catalogNames[name] {
			t.Errorf("name %q is outside the catalogue of RFC-0014 §3", name)
		}
	}
}

// TestMetricCardinality (T9): no metric point carries an attribute outside the enum set of RFC-0014 §3.
func TestMetricCardinality(t *testing.T) {
	allowed := map[string]bool{"gopherscope.recipe": true, "gopherscope.session.state": true, "gopherscope.trigger": true,
		"gopherscope.finding.code": true, "gopherscope.finding.severity": true, "gopherscope.finding.confidence": true,
		"gopherscope.denied.reason": true}
	h := newHarness(t)
	obs := Observer(h.options()...)
	for _, ev := range fullSession("sess-1") {
		obs(ev)
	}
	denied := event(gopherscope.EventDenied, t0)
	denied.Reason = "rate_limited"
	obs(denied)
	for name, m := range h.metrics(t) {
		var sets []attribute.Set
		switch d := m.Data.(type) {
		case metricdata.Sum[int64]:
			for _, dp := range d.DataPoints {
				sets = append(sets, dp.Attributes)
			}
		case metricdata.Histogram[float64]:
			for _, dp := range d.DataPoints {
				sets = append(sets, dp.Attributes)
			}
		}
		for _, set := range sets {
			iterSet(set, func(kv attribute.KeyValue) bool {
				if !allowed[string(kv.Key)] {
					t.Errorf("metric %s has attribute %s, outside the enum set", name, kv.Key)
				}
				return true
			})
		}
	}
}

// TestScopeName: the three signals use ScopeName and ScopeVersion as the instrumentation scope.
func TestScopeName(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options()...)
	for _, ev := range fullSession("sess-1") {
		obs(ev)
	}
	if got := h.endedNamed(spanSession)[0].InstrumentationScope(); got.Name != ScopeName || got.Version != ScopeVersion {
		t.Errorf("span scope = %s %s, want %s %s", got.Name, got.Version, ScopeName, ScopeVersion)
	}
	if got := h.logs.records()[0].InstrumentationScope(); got.Name != ScopeName || got.Version != ScopeVersion {
		t.Errorf("log scope = %s %s, want %s %s", got.Name, got.Version, ScopeName, ScopeVersion)
	}
}

// TestSessionMapBounded (Foco de revisão, RFC-0014 §7): 10 thousand starts without an end keep at most maxSessions sessions; the oldest
// ones are ended with the error "abandoned", so a session that never ends does not leak memory.
func TestSessionMapBounded(t *testing.T) {
	h := newHarness(t)
	o := newObserver(h.options()...)
	const total = 10000
	for i := 0; i < total; i++ {
		o.handle(event2(gopherscope.EventSessionStart, t0, fmt.Sprint(i)))
	}
	if got := len(o.table.m); got > maxSessions {
		t.Errorf("open sessions = %d, want at most %d", got, maxSessions)
	}
	abandoned := 0
	for _, s := range h.spans.Ended() {
		if s.Status().Code == codes.Error && s.Status().Description == "abandoned" {
			abandoned++
		}
	}
	if want := total - maxSessions; abandoned != want {
		t.Errorf("abandoned spans = %d, want %d", abandoned, want)
	}
}

// event2 is event with the given session id.
func event2(kind gopherscope.EventKind, at time.Time, id string) gopherscope.Event {
	ev := event(kind, at)
	ev.SessionID = id
	return ev
}

// TestConcurrentEvents: sessions of different ids run in parallel and the observer stays race-free (run with -race).
func TestConcurrentEvents(t *testing.T) {
	h := newHarness(t)
	obs := Observer(h.options()...)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			for _, ev := range fullSession(id) {
				obs(ev)
			}
		}(fmt.Sprint("s", i))
	}
	wg.Wait()
	if got := len(h.endedNamed(spanSession)); got != 8 {
		t.Errorf("session spans = %d, want 8", got)
	}
}

// TestNoSDKInModule (T8): the packages of this module, without their tests, do not depend on the SDK or on an exporter.
func TestNoSDKInModule(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	for _, dep := range strings.Fields(string(out)) {
		if strings.Contains(dep, "otel/sdk") || strings.Contains(dep, "exporters") {
			t.Errorf("the module depends on %s; only the API is allowed (ADR-0016)", dep)
		}
	}
}

// iterSet calls fn for each attribute of set, in order, until fn returns false.
func iterSet(set attribute.Set, fn func(attribute.KeyValue) bool) {
	for _, kv := range set.ToSlice() {
		if !fn(kv) {
			return
		}
	}
}
