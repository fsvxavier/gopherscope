// File evidence.go records the value and the threshold of the evidence of the findings of an ended session on the evidence gauges
// (RFC-0014 §5 R14). It is the only place where a finding's number reaches a metric, so the cardinality of the gauges is the closed list of
// evidence_names.go and nothing else.

package otelscope

import (
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/fsvxavier/gopherscope/report"
)

// evidenceFor returns the entry of the closed list for the pair (code, metric), and whether the pair is in the list (R14 regra 1).
func evidenceFor(code, metricName string) (evidenceEntry, bool) {
	for _, e := range evidenceNames {
		if e.code == code && e.metric == metricName {
			return e, true
		}
	}
	return evidenceEntry{}, false
}

// gaugeFor returns the evidence gauge of unit u, or nil when the unit is not one of the four of DER-01 §1 item 3 or the SDK refused the
// gauge. The records that would go to a nil gauge are dropped.
func (o *observer) gaugeFor(u string) metric.Float64Gauge {
	switch u {
	case "nanoseconds":
		return o.evidenceDuration
	case "bytes":
		return o.evidenceSize
	case "count":
		return o.evidenceCount
	case "ratio":
		return o.evidenceRatio
	}
	return nil
}

// recordEvidence records, for each pair of the closed list met in the findings of the session, the value of its first evidence and, when
// the list says that the literal carries a threshold, the threshold (RFC-0014 §5 R14 regras 1 to 3). The findings come in report order
// (RFC-0003 §5 R9), so the first one is the most severe; the pair is then marked seen even when its unit differs, so that a later
// finding cannot record it. A nanosecond value and its threshold are converted to seconds by 10^9, without rounding (RFC-0015 §5 R3).
func (o *observer) recordEvidence(s *session, findings []report.Finding) {
	seen := map[[2]string]bool{}
	for _, f := range findings {
		for _, e := range f.Evidence {
			key := [2]string{f.Code, e.Metric}
			entry, ok := evidenceFor(f.Code, e.Metric)
			if !ok || seen[key] {
				continue
			}
			seen[key] = true
			g := o.gaugeFor(entry.unit)
			if g == nil || e.Unit != entry.unit {
				continue
			}
			ctx := o.measureCtx(s, &f)
			attrs := func(role string) metric.RecordOption {
				return metric.WithAttributes(
					attribute.String(attrFindingCode, f.Code),
					attribute.String(attrEvidenceMetric, e.Metric),
					attribute.String(attrEvidenceRole, role),
				)
			}
			scale := 1.0
			if entry.unit == "nanoseconds" {
				scale = 1e9
			}
			g.Record(ctx, e.Value/scale, attrs(roleValue))
			if entry.threshold {
				g.Record(ctx, e.Threshold/scale, attrs(roleThreshold))
			}
		}
	}
}
