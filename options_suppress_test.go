// File options_suppress_test.go checks the public options of BE-F4-002 (RFC-0001 §4.1, RFC-0003 §4.1, §5 R9; PRJ-03 FR-027, FR-028):
// WithSuppression validates its rule, a detector of the user is run and validated like a native one, a panic in it does not end the
// session, its threshold is configurable, and the silenced problems stay in Report.Suppressed with their reason and rule.

package gopherscope

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// acmeMaxBody is the threshold of the test detector. It is declared once for the test binary, as a detector of the user does in its init.
func init() {
	detector.DeclareThreshold("acme.max_body", 1e6, "nanoseconds", detector.Domain{Min: 0, Max: 1e18})
}

// userDetector is a detector of the user for the tests: its code, what it returns, and whether it panics.
type userDetector struct {
	code   string
	detect func(b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error)
}

// Code returns the code of the test detector.
func (d userDetector) Code() string { return d.code }

// Needs asks for the cpu profile, which the test sessions always carry.
func (d userDetector) Needs() []report.Kind { return []report.Kind{report.KindCPU} }

// Detect calls the function of the test.
func (d userDetector) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	return d.detect(b, t)
}

// bigResponse is the detector of the example of the user: it reports every function whose flat cpu time passes acme.max_body.
func bigResponse(b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	v, ok := b.View(report.KindCPU)
	if !ok {
		return nil, nil
	}
	stats, err := v.TopFlat("cpu", 5)
	if err != nil {
		return nil, err
	}
	var out []report.Finding
	for _, s := range stats {
		if float64(s.Value) <= t.Get("acme.max_body") {
			continue
		}
		out = append(out, report.Finding{
			Code: "acme.big_response", Severity: report.SeverityHigh, Confidence: report.ConfidenceHigh,
			Attribution: report.AttributionUser, Profile: string(report.KindCPU),
			Location: report.Location{Function: s.Function, File: "handler.go", Line: 12},
			Evidence: []report.Evidence{{Metric: "cpu.flat", Value: float64(s.Value), Unit: "nanoseconds", Threshold: t.Get("acme.max_body")}},
			Title:    "Resposta grande montada em um laço", Why: "A função gasta muito tempo de CPU em cada resposta.", Fix: "Monte a resposta em partes.",
		})
	}
	return out, nil
}

// heavyCPU is a cpu profile with one function that spends 2 ms of flat time, above the default acme.max_body of 1 ms.
func heavyCPU() analysis.Input {
	return analysistest.CPU("cpu", analysistest.Sample{
		Stack: []analysistest.Frame{{Function: "example.com/app.handler", File: "handler.go", Line: 12}}, Value: 2e6,
	})
}

// TestSuppressionNeedsReason: a silencing without a justification is an error of New that names it (FR-028).
func TestSuppressionNeedsReason(t *testing.T) {
	_, err := New(WithSuppression("cpu.hot_path", "x.", ""))
	if err == nil || !strings.Contains(err.Error(), "justification") {
		t.Fatalf("New with an empty reason: err = %v, want an error that names the justification (error messages are in English, as in the other options)", err)
	}
}

// TestSuppressionTooBroad: a rule with no code silences the whole report, and a code that is neither in the catalog nor in
// WithDetectors is a typo. Both are errors of New.
func TestSuppressionTooBroad(t *testing.T) {
	if _, err := New(WithSuppression("", "", "motivo")); err == nil {
		t.Fatal("New with an empty code: no error, the rule would silence the whole report")
	}
	if _, err := New(WithSuppression("acme.nope", "", "motivo")); err == nil {
		t.Fatal("New with a code that exists nowhere: no error")
	}
}

// TestSuppressedKept: a silenced finding leaves Findings, goes to Suppressed with its reason and its rule, and the JSON shows the
// two new fields only on that finding; the active findings have no such key.
func TestSuppressedKept(t *testing.T) {
	s, err := New(WithDetectors(userDetector{code: "acme.big_response", detect: bigResponse}),
		WithSuppression("acme.big_response", "example.com/app.", "resposta grande aceita aqui"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Analyze(context.Background(), []analysis.Input{heavyCPU()})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 0 || len(r.Suppressed) != 1 {
		t.Fatalf("findings = %d, suppressed = %d; want 0 and 1", len(r.Findings), len(r.Suppressed))
	}
	sup := r.Suppressed[0]
	if sup.SuppressReason != "resposta grande aceita aqui" || sup.SuppressRule == "" || sup.Title == "" {
		t.Fatalf("suppressed finding lacks reason, rule or text: %+v", sup)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"suppress_reason":"resposta grande aceita aqui"`) {
		t.Fatal("JSON has no suppress_reason of the silenced finding")
	}
	if n := strings.Count(string(data), `"suppress_rule"`); n != 1 {
		t.Fatalf("suppress_rule appears %d times, want only on the silenced finding", n)
	}
}

// TestActiveFindingsHaveNoSuppressFields: with no rule, or with a rule that matches nothing, no key suppress_* is in the JSON (DER-02 §3).
func TestActiveFindingsHaveNoSuppressFields(t *testing.T) {
	for name, opts := range map[string][]Option{
		"no rule":       {WithDetectors(userDetector{code: "acme.big_response", detect: bigResponse})},
		"rule no match": {WithDetectors(userDetector{code: "acme.big_response", detect: bigResponse}), WithSuppression("acme.big_response", "other.pkg.", "x")},
	} {
		s, err := New(opts...)
		if err != nil {
			t.Fatal(err)
		}
		r, err := s.Analyze(context.Background(), []analysis.Input{heavyCPU()})
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(r)
		if len(r.Findings) != 1 || strings.Contains(string(data), "suppress_") {
			t.Fatalf("%s: findings = %d, JSON has suppress_ key: %v", name, len(r.Findings), strings.Contains(string(data), "suppress_"))
		}
	}
}

// TestEmptyFindingsIsEmptyArray: a report with no problem has "findings": [], never null (DER-02 §1).
func TestEmptyFindingsIsEmptyArray(t *testing.T) {
	s, err := New(WithSuppression("cpu.hot_path", "", "x"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Analyze(context.Background(), []analysis.Input{heavyCPU()})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(r)
	if !strings.Contains(string(data), `"findings":[]`) {
		t.Fatalf("empty findings is not []: %s", data)
	}
}

// TestSummaryExcludesSuppressed: the counts by severity ignore the silenced problems, so the summary matches the main list.
func TestSummaryExcludesSuppressed(t *testing.T) {
	s, err := New(WithDetectors(userDetector{code: "acme.big_response", detect: bigResponse}),
		WithSuppression("acme.big_response", "", "aceito"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Analyze(context.Background(), []analysis.Input{heavyCPU()})
	if err != nil {
		t.Fatal(err)
	}
	if n := r.Summary.Counts[string(report.SeverityHigh)]; n != 0 {
		t.Fatalf("summary counts high = %d, want 0 for a silenced problem", n)
	}
}

// TestCustomDetector: a detector of the user runs with the native ones, its finding is in the report with the texts it brought,
// and its runbook is empty because the catalog has no guide for its code.
func TestCustomDetector(t *testing.T) {
	s, err := New(WithDetectors(userDetector{code: "acme.big_response", detect: bigResponse}))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Analyze(context.Background(), []analysis.Input{heavyCPU()})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 1 {
		t.Fatalf("findings = %d, want 1", len(r.Findings))
	}
	f := r.Findings[0]
	if f.Code != "acme.big_response" || f.Title != "Resposta grande montada em um laço" || f.Runbook != "" {
		t.Fatalf("finding = %+v, want the user texts and an empty runbook", f)
	}
}

// TestCustomDetectorMixedWithNative: WithDetectors(append(detector.Default(), mine)...) is accepted, and the session runs the native
// rules and the rule of the user together: the user finding is reported and the native rules that lack their profile are listed in
// NotEvaluated, which proves they ran in the same session (RFC-0003 §4.1, §5 R10).
func TestCustomDetectorMixedWithNative(t *testing.T) {
	mine := userDetector{code: "acme.big_response", detect: bigResponse}
	s, err := New(WithDetectors(append(detector.Default(), mine)...))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Analyze(context.Background(), []analysis.Input{heavyCPU()})
	if err != nil {
		t.Fatal(err)
	}
	user := 0
	for _, f := range r.Findings {
		if f.Code == "acme.big_response" {
			user++
		}
	}
	if user != 1 {
		t.Fatalf("user findings = %d, want 1 (findings %+v)", user, r.Findings)
	}
	native := false
	for _, n := range r.NotEvaluated {
		if n.Code != "" && n.Code != "acme.big_response" {
			native = true
		}
	}
	if !native {
		t.Fatalf("no native rule ran beside the user rule: not evaluated = %+v", r.NotEvaluated)
	}
}

// TestWithDetectorsRefusals: a code repeated in the list and a user detector that reuses a native code are errors of New.
func TestWithDetectorsRefusals(t *testing.T) {
	mine := userDetector{code: "acme.big_response", detect: bigResponse}
	if _, err := New(WithDetectors(mine, mine)); err == nil {
		t.Fatal("New with a repeated code: no error")
	}
	if _, err := New(WithDetectors(append(detector.Default(), userDetector{code: "cpu.hot_path", detect: bigResponse})...)); err == nil {
		t.Fatal("New with a user detector that reuses a native code: no error")
	}
	if _, err := New(WithDetectors(append(detector.Default(), detector.Default()[0])...)); err == nil {
		t.Fatal("New with a native detector twice: no error")
	}
}

// TestCustomDetectorValidation: a user code that is in the catalog is an error of New; a finding without title, location or evidence
// is discarded with a warning in the report (PRJ-04 §6).
func TestCustomDetectorValidation(t *testing.T) {
	if _, err := New(WithDetectors(userDetector{code: "cpu.hot_path", detect: bigResponse})); err == nil {
		t.Fatal("New with a code of the catalog: no error")
	}
	bad := func(b *analysis.Bundle, _ detector.Thresholds) ([]report.Finding, error) {
		return []report.Finding{
			{Code: "acme.big_response", Severity: report.SeverityHigh, Confidence: report.ConfidenceHigh, Attribution: report.AttributionUser,
				Profile: "cpu", Location: report.Location{Function: "a.F"}, Evidence: []report.Evidence{{Unit: "count"}}},
			{Code: "acme.big_response", Severity: report.SeverityHigh, Confidence: report.ConfidenceHigh, Attribution: report.AttributionUser,
				Profile: "cpu", Title: "t", Location: report.Location{Function: "a.F"}, Evidence: []report.Evidence{{Unit: "count"}}},
			{Code: "acme.big_response", Severity: report.SeverityHigh, Confidence: report.ConfidenceHigh, Attribution: report.AttributionUser,
				Profile: "cpu", Title: "t", Evidence: []report.Evidence{{Unit: "count"}}},
		}, nil
	}
	s, err := New(WithDetectors(userDetector{code: "acme.big_response", detect: bad}))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Analyze(context.Background(), []analysis.Input{heavyCPU()})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 0 || len(r.Warnings) == 0 {
		t.Fatalf("findings = %d, warnings = %q; want the three discarded with a warning", len(r.Findings), r.Warnings)
	}
}

// TestCustomDetectorPanic: a detector of the user that panics does not end the process or the session: its rule is listed as not
// evaluated with the panic, and the other rules still run.
func TestCustomDetectorPanic(t *testing.T) {
	boom := func(*analysis.Bundle, detector.Thresholds) ([]report.Finding, error) { panic("boom") }
	s, err := New(WithDetectors(userDetector{code: "acme.panics", detect: boom}, userDetector{code: "acme.big_response", detect: bigResponse}))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Analyze(context.Background(), []analysis.Input{heavyCPU()})
	if err != nil {
		t.Fatalf("Analyze after a panic in a detector: %v", err)
	}
	if len(r.NotEvaluated) != 1 || r.NotEvaluated[0].Code != "acme.panics" || !strings.Contains(r.NotEvaluated[0].Reason, "boom") {
		t.Fatalf("notEvaluated = %+v, want acme.panics with the panic", r.NotEvaluated)
	}
	if len(r.Findings) != 1 {
		t.Fatalf("the other detector did not run: findings = %d", len(r.Findings))
	}
}

// TestCustomThreshold: the threshold a detector of the user declares changes with WithThresholds.
func TestCustomThreshold(t *testing.T) {
	cpu := analysistest.CPU("cpu", analysistest.Sample{
		Stack: []analysistest.Frame{{Function: "example.com/app.handler", File: "handler.go", Line: 12}}, Value: 5e5,
	})
	s, err := New(WithDetectors(userDetector{code: "acme.big_response", detect: bigResponse}))
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Analyze(context.Background(), []analysis.Input{cpu})
	if err != nil || len(r.Findings) != 0 {
		t.Fatalf("default threshold: findings = %d, err = %v; want none", len(r.Findings), err)
	}
	s, err = New(WithDetectors(userDetector{code: "acme.big_response", detect: bigResponse}),
		WithThresholds(detector.Thresholds{"acme.max_body": 1e5}))
	if err != nil {
		t.Fatal(err)
	}
	r, err = s.Analyze(context.Background(), []analysis.Input{cpu})
	if err != nil || len(r.Findings) != 1 {
		t.Fatalf("lowered threshold: findings = %d, err = %v; want 1", len(r.Findings), err)
	}
}
