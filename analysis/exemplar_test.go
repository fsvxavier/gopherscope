// File exemplar_test.go checks the exemplars of a finding on synthetic samples (RFC-0014 §9 T6, analysis part): the shares, the order
// with ties, the maximum, the minimum share, the first label present, and which kinds carry labels (R11).

package analysis

import (
	"reflect"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// labelledView builds a view with n samples at the location fn:10, each with one value, and the labels given per sample.
func labelledView(samples ...StackSample) *ProfileView {
	return &ProfileView{kind: report.KindCPU, values: []ValueType{{Name: "samples", Unit: "count"}}, samples: samples}
}

// at returns a sample whose stack is fn:10 with the labels given, one value of 1.
func at(labels map[string][]string) StackSample {
	return StackSample{Stack: []Frame{{Function: "fn", Line: 10}}, Values: []int64{1}, Labels: labels, UserFrame: -1}
}

var locFn = report.Location{Function: "fn", Line: 10}

// TestExemplarsCPU (T6, analysis part): 100 samples at the location: 60 with trace_id=aaa, 30 with trace_id=bbb, 10 without a label.
func TestExemplarsCPU(t *testing.T) {
	var ss []StackSample
	for i := 0; i < 60; i++ {
		ss = append(ss, at(map[string][]string{"trace_id": {"aaa"}}))
	}
	for i := 0; i < 30; i++ {
		ss = append(ss, at(map[string][]string{"trace_id": {"bbb"}}))
	}
	for i := 0; i < 10; i++ {
		ss = append(ss, at(nil))
	}
	got := Exemplars(labelledView(ss...), locFn, []string{"trace_id", "span_id"}, 5, 0.01)
	want := []report.Exemplar{
		{Label: "trace_id", Value: "aaa", Share: 0.6, Samples: 60},
		{Label: "trace_id", Value: "bbb", Share: 0.3, Samples: 30},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Exemplars = %+v, want %+v", got, want)
	}
}

// TestExemplarOrder (R13): a tie on the weight is ordered by the identifier, and the result is the same in 20 runs.
func TestExemplarOrder(t *testing.T) {
	var ss []StackSample
	for _, id := range []string{"zzz", "mmm", "aaa"} {
		for i := 0; i < 10; i++ {
			ss = append(ss, at(map[string][]string{"trace_id": {id}}))
		}
	}
	v := labelledView(ss...)
	first := Exemplars(v, locFn, []string{"trace_id"}, 5, 0)
	for run := 0; run < 20; run++ {
		if got := Exemplars(v, locFn, []string{"trace_id"}, 5, 0); !reflect.DeepEqual(got, first) {
			t.Fatalf("run %d = %+v, first = %+v: order changes", run, got, first)
		}
	}
	var order []string
	for _, e := range first {
		order = append(order, e.Value)
	}
	if want := []string{"aaa", "mmm", "zzz"}; !reflect.DeepEqual(order, want) {
		t.Errorf("order = %v, want %v", order, want)
	}
}

// TestMaxExemplars: eight identifiers and a maximum of five keep the five with the largest weight.
func TestMaxExemplars(t *testing.T) {
	var ss []StackSample
	for i := 1; i <= 8; i++ {
		for j := 0; j < i; j++ {
			ss = append(ss, at(map[string][]string{"trace_id": {string(rune('a' + i - 1))}}))
		}
	}
	got := Exemplars(labelledView(ss...), locFn, []string{"trace_id"}, 5, 0)
	if len(got) != 5 || got[0].Value != "h" || got[4].Value != "d" {
		t.Errorf("got %d exemplars, first %q, last %q; want 5 from h down to d", len(got), got[0].Value, got[len(got)-1].Value)
	}
}

// TestMinShare: an identifier with half a percent of the samples at the location is left out when the minimum is 0.01.
func TestMinShare(t *testing.T) {
	var ss []StackSample
	for i := 0; i < 199; i++ {
		ss = append(ss, at(map[string][]string{"trace_id": {"big"}}))
	}
	ss = append(ss, at(map[string][]string{"trace_id": {"rare"}}))
	got := Exemplars(labelledView(ss...), locFn, []string{"trace_id"}, 5, 0.01)
	if len(got) != 1 || got[0].Value != "big" {
		t.Errorf("got %+v, want only big", got)
	}
}

// TestFirstLabelPresent (R10): a sample with trace_id is grouped by it, and a sample with only span_id by span_id; both are one each.
func TestFirstLabelPresent(t *testing.T) {
	ss := []StackSample{at(map[string][]string{"span_id": {"s1"}}), at(map[string][]string{"trace_id": {"t1"}, "span_id": {"s2"}})}
	got := Exemplars(labelledView(ss...), locFn, []string{"trace_id", "span_id"}, 5, 0)
	want := []report.Exemplar{
		{Label: "span_id", Value: "s1", Share: 0.5, Samples: 1},
		{Label: "trace_id", Value: "t1", Share: 0.5, Samples: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Exemplars = %+v, want %+v", got, want)
	}
}

// TestCarriesLabels (R11): cpu, goroutine and goroutineleak carry labels; the other kinds do not.
func TestCarriesLabels(t *testing.T) {
	for _, k := range []report.Kind{report.KindCPU, report.KindGoroutine, report.KindGoroutineLeak} {
		if !CarriesLabels(k) {
			t.Errorf("CarriesLabels(%s) = false, want true", k)
		}
	}
	for _, k := range []report.Kind{report.KindHeap, report.KindAllocs, report.KindBlock, report.KindMutex, report.KindThreadCreate, report.KindTrace} {
		if CarriesLabels(k) {
			t.Errorf("CarriesLabels(%s) = true, want false", k)
		}
	}
}
