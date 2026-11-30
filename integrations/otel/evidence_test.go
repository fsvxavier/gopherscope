// File evidence_test.go tests the evidence gauges of RFC-0014 §5 R14 and the tests T13 and T14 of §9. The providers are in memory, from
// harness_test.go.

package otelscope

import (
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/report"
)

// endWith runs one session with the findings and returns the harness of its metrics.
func endWith(t *testing.T, findings ...report.Finding) *harness {
	t.Helper()
	h := newHarness(t)
	obs := Observer(h.options()...)
	obs(event(gopherscope.EventSessionStart, t0))
	end := event(gopherscope.EventSessionEnd, t0.Add(time.Second))
	end.Report = &report.Report{Session: report.Session{ID: "sess-1", State: report.StateDone}, Findings: findings}
	obs(end)
	return h
}

// evFinding returns a finding of code with one evidence: the metric, its unit, its value and, when threshold is not 0, its threshold.
func evFinding(code, metric, unit string, value, threshold float64) report.Finding {
	return report.Finding{Code: code, Severity: report.SeverityMedium, Confidence: report.ConfidenceHigh, Profile: "cpu",
		Attribution: report.AttributionUser, Location: report.Location{Function: "main.hot", File: "main.go", Line: 7},
		Evidence: []report.Evidence{{Metric: metric, Unit: unit, Value: value, Threshold: threshold}}}
}

// gaugePoints returns the points of the gauge name, keyed by "metric/role" of their attributes, and fails when a key is repeated.
func gaugePoints(t *testing.T, h *harness, name string) map[string]float64 {
	t.Helper()
	m, ok := h.metrics(t)[name]
	if !ok {
		return nil
	}
	g, ok := m.Data.(metricdata.Gauge[float64])
	if !ok {
		t.Fatalf("%s is not a float64 gauge: %T", name, m.Data)
	}
	out := map[string]float64{}
	for _, dp := range g.DataPoints {
		mv, _ := dp.Attributes.Value(attribute.Key(attrEvidenceMetric))
		rv, _ := dp.Attributes.Value(attribute.Key(attrEvidenceRole))
		key := mv.AsString() + "/" + rv.AsString()
		if _, dup := out[key]; dup {
			t.Errorf("%s has two points with %s", name, key)
		}
		out[key] = dp.Value
	}
	return out
}

// TestEvidenceFirstInReport (RFC-0014 T13, R14 regra 2): two problems of the same code and of the same ratio metric; the first in the
// report has value 0.4 and threshold 0.3, the second has 0.7. The ratio gauge takes the first one only.
func TestEvidenceFirstInReport(t *testing.T) {
	h := endWith(t,
		evFinding("cpu.hot_path", "flat_share", "ratio", 0.4, 0.3),
		evFinding("cpu.hot_path", "flat_share", "ratio", 0.7, 0.3))
	got := gaugePoints(t, h, metricEvidenceRatio)
	want := map[string]float64{"flat_share/value": 0.4, "flat_share/threshold": 0.3}
	if len(got) != len(want) {
		t.Fatalf("points = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
}

// TestEvidenceNoThreshold (RFC-0014 T13, R14 regra 5): idle_share of conc.low_parallelism has no Threshold key in its literal, so only the
// value point is written.
func TestEvidenceNoThreshold(t *testing.T) {
	h := endWith(t, evFinding("conc.low_parallelism", "idle_share", "ratio", 0.6, 0))
	got := gaugePoints(t, h, metricEvidenceRatio)
	if len(got) != 1 || got["idle_share/value"] != 0.6 {
		t.Errorf("points = %v, want only idle_share/value 0.6", got)
	}
}

// TestEvidenceThresholdZero (R14 regra 5): a literal with the Threshold key keeps its threshold point even when the threshold is 0, because
// it is a real limit and not the absence of one.
func TestEvidenceThresholdZero(t *testing.T) {
	h := endWith(t, evFinding("cpu.hot_path", "flat_share", "ratio", 0.5, 0))
	got := gaugePoints(t, h, metricEvidenceRatio)
	if v, ok := got["flat_share/threshold"]; !ok || v != 0 {
		t.Errorf("points = %v, want flat_share/threshold 0", got)
	}
}

// TestEvidenceDurationSeconds (RFC-0014 T13, R14 regra 4 of the conversion): 1 500 000 000 ns of conc.mutex_contention/delay is 1.5 s on
// the duration gauge, without rounding.
func TestEvidenceDurationSeconds(t *testing.T) {
	h := endWith(t, evFinding("conc.mutex_contention", "delay", "nanoseconds", 1.5e9, 0))
	got := gaugePoints(t, h, metricEvidenceDuration)
	if got["delay/value"] != 1.5 {
		t.Errorf("duration points = %v, want delay/value 1.5", got)
	}
}

// TestEvidenceDurationThresholdSeconds (RFC-0014 R14): the threshold of a duration pair is converted like its value; rt.sched_latency
// runnable_wait_p99 of 20 ms against the default 10 ms is 0.02 s and 0.01 s on the duration gauge.
func TestEvidenceDurationThresholdSeconds(t *testing.T) {
	h := endWith(t, evFinding("rt.sched_latency", "runnable_wait_p99", "nanoseconds", 20e6, 10e6))
	got := gaugePoints(t, h, metricEvidenceDuration)
	if got["runnable_wait_p99/value"] != 0.02 || got["runnable_wait_p99/threshold"] != 0.01 {
		t.Errorf("duration points = %v, want value 0.02 and threshold 0.01", got)
	}
}

// TestEvidenceUnitRouting (RFC-0014 T13): each unit goes to its own gauge, and no other gauge receives it.
func TestEvidenceUnitRouting(t *testing.T) {
	h := endWith(t,
		evFinding("mem.leak", "inuse_first", "bytes", 2048, 0),
		evFinding("io.slow_external_call", "growth", "count", 7, 0),
		evFinding("cpu.hot_path", "cum_share", "ratio", 0.25, 0.1))
	cases := map[string]string{metricEvidenceSize: "inuse_first/value", metricEvidenceCount: "growth/value", metricEvidenceRatio: "cum_share/value"}
	for name, key := range cases {
		got := gaugePoints(t, h, name)
		if len(got) == 0 || got[key] == 0 {
			t.Errorf("%s points = %v, want %s", name, got, key)
		}
	}
	if got := gaugePoints(t, h, metricEvidenceDuration); len(got) != 0 {
		t.Errorf("duration points = %v, want none", got)
	}
}

// TestEvidenceClosedList (RFC-0014 T14, R14 regra 1): a detector of the user, a pair outside the list and a unit that differs from the
// list's each record nothing; the gauges only get the pairs of the list.
func TestEvidenceClosedList(t *testing.T) {
	h := endWith(t,
		evFinding("user.custom", "share", "ratio", 0.9, 0.5),
		evFinding("cpu.hot_path", "share", "ratio", 0.9, 0.5),
		evFinding("mem.leak", "inuse_first", "count", 3, 0))
	for _, name := range []string{metricEvidenceDuration, metricEvidenceSize, metricEvidenceCount, metricEvidenceRatio} {
		if got := gaugePoints(t, h, name); len(got) != 0 {
			t.Errorf("%s points = %v, want none", name, got)
		}
	}
}

// TestEvidenceCatalogue: the four gauges and the two attributes are in the catalogue of T7 (RFC-0014 §3).
func TestEvidenceCatalogue(t *testing.T) {
	for _, n := range []string{metricEvidenceDuration, metricEvidenceSize, metricEvidenceCount, metricEvidenceRatio,
		attrEvidenceMetric, attrEvidenceRole} {
		if !catalogNames[n] {
			t.Errorf("%q is not in the catalogue of T7", n)
		}
	}
}

// TestEvidenceGaugeForUnknownUnit: a unit outside the four of DER-01 §1 item 3 has no gauge, and a gauge the SDK refused is nil, so its
// records are dropped without a panic (R14 regra 1; metrics.go).
func TestEvidenceGaugeForUnknownUnit(t *testing.T) {
	o := &observer{}
	if g := o.gaugeFor("hours"); g != nil {
		t.Errorf("gaugeFor(hours) = %v, want nil", g)
	}
	if g := o.gaugeFor("ratio"); g != nil {
		t.Errorf("gaugeFor(ratio) with the SDK refusal = %v, want nil", g)
	}
}
