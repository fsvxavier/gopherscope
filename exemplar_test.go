// File exemplar_test.go checks, on synthetic labelled profiles, that the findings of the report get their exemplars from the samples at
// their location (RFC-0014 §5 R10 to R12), that a profile without labels gets none and says so (R11), and that a masked label is one group.

package gopherscope

import (
	"reflect"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/report"
)

// labelledCPU returns a cpu profile with main.spin at line 10: 6 samples with trace_id=aaa, 3 with trace_id=bbb and 1 without a label,
// each of 1 second.
func labelledCPU() analysis.Input {
	spin := []analysistest.Frame{{Function: "main.spin", File: "main.go", Line: 10}}
	var ss []analysistest.Sample
	for i := 0; i < 6; i++ {
		ss = append(ss, analysistest.Sample{Stack: spin, Value: 1e9, Labels: map[string][]string{"trace_id": {"aaa"}}})
	}
	for i := 0; i < 3; i++ {
		ss = append(ss, analysistest.Sample{Stack: spin, Value: 1e9, Labels: map[string][]string{"trace_id": {"bbb"}}})
	}
	ss = append(ss, analysistest.Sample{Stack: spin, Value: 1e9})
	return analysistest.CPU("svc", ss...)
}

// attachTo loads in and runs attachExemplars on the findings fs, as analyze does after the fusion; it returns the findings and the flag.
func attachTo(t *testing.T, s *Scope, in analysis.Input, fs []report.Finding) ([]report.Finding, bool) {
	t.Helper()
	b, err := analysis.Load([]analysis.Input{in}, analysis.Meta{}, analysis.Options{MaskedKeys: analysis.DefaultMaskedKeys})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	noCorr := s.attachExemplars(b.View, fs)
	return fs, noCorr
}

// TestExemplarsOnFinding (T6, root part): the cpu finding at main.spin:10 gets the identifiers in order of weight, with their shares.
func TestExemplarsOnFinding(t *testing.T) {
	s := newScope(t)
	fs, noCorr := attachTo(t, s, labelledCPU(), []report.Finding{{Profile: "cpu", Location: report.Location{Function: "main.spin", Line: 10}}})
	want := []report.Exemplar{
		{Label: "trace_id", Value: "aaa", Share: 0.6, Samples: 6},
		{Label: "trace_id", Value: "bbb", Share: 0.3, Samples: 3},
	}
	if noCorr {
		t.Error("a cpu finding must not raise the no-correlation warning")
	}
	if !reflect.DeepEqual(fs[0].Exemplars, want) {
		t.Errorf("Exemplars = %+v, want %+v", fs[0].Exemplars, want)
	}
}

// TestNoLabelNoList (R11): a heap finding gets no exemplars, and attachExemplars reports the missing correlation once.
func TestNoLabelNoList(t *testing.T) {
	s := newScope(t)
	heap := analysistest.Profile("heap", report.KindHeap, "inuse_space", "bytes", analysistest.Sample{
		Stack: []analysistest.Frame{{Function: "main.leak", File: "main.go", Line: 4}}, Value: 1024})
	fs, noCorr := attachTo(t, s, heap, []report.Finding{{Profile: "heap", Location: report.Location{Function: "main.leak", Line: 4}}})
	if fs[0].Exemplars != nil || !noCorr {
		t.Errorf("heap: Exemplars = %v, noCorrelation = %v; want nil and true", fs[0].Exemplars, noCorr)
	}
}

// TestExemplarMasked (R12): a label whose key is sensitive, here user_id, is masked before the exemplars are read, so its values form one
// group with the value ***.
func TestExemplarMasked(t *testing.T) {
	s, err := New(WithExemplarLabels("user_id"))
	if err != nil {
		t.Fatal(err)
	}
	spin := []analysistest.Frame{{Function: "main.spin", File: "main.go", Line: 10}}
	in := analysistest.CPU("svc",
		analysistest.Sample{Stack: spin, Value: 1e9, Labels: map[string][]string{"user_id": {"alice"}}},
		analysistest.Sample{Stack: spin, Value: 1e9, Labels: map[string][]string{"user_id": {"bob"}}})
	fs, _ := attachTo(t, s, in, []report.Finding{{Profile: "cpu", Location: report.Location{Function: "main.spin", Line: 10}}})
	if len(fs[0].Exemplars) != 1 || fs[0].Exemplars[0].Value != "***" || fs[0].Exemplars[0].Samples != 2 {
		t.Errorf("Exemplars = %+v, want one group ***", fs[0].Exemplars)
	}
}

// TestExemplarLabelsValidation (§6): WithExemplarLabels with no key, or with an empty key, makes New fail.
func TestExemplarLabelsValidation(t *testing.T) {
	if _, err := New(WithExemplarLabels()); err == nil {
		t.Error("WithExemplarLabels() accepted; want an error")
	}
	if _, err := New(WithExemplarLabels("")); err == nil {
		t.Error(`WithExemplarLabels("") accepted; want an error`)
	}
}
