// File metrics.go holds the instruments of the module and the counting of an ended session and of a denied request (RFC-0014 §3, R6). An
// instrument the SDK refused to create stays nil, and the records that would go to it are dropped.

package otelscope

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/report"
)

// createInstruments creates the instruments of the catalogue (RFC-0014 §3 and §5 R14) on m.
func (o *observer) createInstruments(m metric.Meter) {
	// shortcut: a constructor error leaves its instrument nil and the records are dropped; the SDK reports the error through otel.Handle.
	o.sessionsCounter, _ = m.Int64Counter(metricSessions, metric.WithUnit("{session}"),
		metric.WithDescription("Sessions that ended, by recipe, state and trigger."))
	o.durationHistogram, _ = m.Float64Histogram(metricSessionDuration, metric.WithUnit("s"),
		metric.WithDescription("Duration of a session, from its start to its end."))
	o.findingsCounter, _ = m.Int64Counter(metricFindings, metric.WithUnit("{finding}"),
		metric.WithDescription("Findings of the sessions, by code, severity and confidence."))
	o.deniedCounter, _ = m.Int64Counter(metricDenied, metric.WithUnit("{request}"),
		metric.WithDescription("Requests refused by the API, by reason."))
	o.evidenceDuration, _ = m.Float64Gauge(metricEvidenceDuration, metric.WithUnit("s"),
		metric.WithDescription("Value and threshold of the evidence of a finding that is measured in time, by code and metric."))
	o.evidenceSize, _ = m.Float64Gauge(metricEvidenceSize, metric.WithUnit("By"),
		metric.WithDescription("Value and threshold of the evidence of a finding that is measured in bytes, by code and metric."))
	o.evidenceCount, _ = m.Float64Gauge(metricEvidenceCount, metric.WithUnit("{item}"),
		metric.WithDescription("Value and threshold of the evidence of a finding that is counted, by code and metric."))
	o.evidenceRatio, _ = m.Float64Gauge(metricEvidenceRatio, metric.WithUnit("1"),
		metric.WithDescription("Value and threshold of the evidence of a finding that is a ratio, by code and metric."))
}

// measureCtx returns the context of one measure (RFC-0017 §5 R5). For a finding (f not nil) the trace of its first exemplar comes first, when
// it is a trace_id that trace.TraceIDFromHex accepts; then the session span, when it is sampled; then the base context. The SDK keeps an
// exemplar only from a sampled context (RFC-0017 F7), so the first two rules are what lets the measure link to a trace.
func (o *observer) measureCtx(s *session, f *report.Finding) context.Context {
	if f != nil && len(f.Exemplars) > 0 && f.Exemplars[0].Label == exemplarLabelTraceID {
		if tid, err := trace.TraceIDFromHex(f.Exemplars[0].Value); err == nil {
			return trace.ContextWithRemoteSpanContext(o.base, trace.NewSpanContext(trace.SpanContextConfig{
				TraceID: tid, TraceFlags: trace.FlagsSampled}))
		}
	}
	if s != nil && s.span != nil && s.span.SpanContext().IsSampled() {
		return trace.ContextWithSpan(o.base, s.span)
	}
	return o.base
}

// countSessionEnd counts an ended session: one session, its duration when its start event was seen, and one finding per problem of
// the report (R6). The attributes are enum values only, so the cardinality stays bounded (RFC-0014 §3). The session measures take the
// context of the session span; each finding takes its own (measureCtx).
func (o *observer) countSessionEnd(s *session, ev gopherscope.Event) {
	ctx := o.measureCtx(s, nil)
	rep := ev.Report
	state := attribute.String(attrSessionState, string(rep.Session.State))
	recipe := attribute.String(attrRecipe, ev.Recipe)
	if o.sessionsCounter != nil {
		o.sessionsCounter.Add(ctx, 1, metric.WithAttributes(recipe, state, attribute.String(attrTrigger, ev.Trigger)))
	}
	if s != nil && o.durationHistogram != nil {
		o.durationHistogram.Record(ctx, ev.Time.Sub(s.started).Seconds(), metric.WithAttributes(recipe, state))
	}
	if o.findingsCounter != nil {
		for _, f := range rep.Findings {
			o.findingsCounter.Add(o.measureCtx(s, &f), 1, metric.WithAttributes(
				attribute.String(attrFindingCode, f.Code),
				attribute.String(attrFindingSeverity, string(f.Severity)),
				attribute.String(attrFindingConfidence, string(f.Confidence)),
			))
		}
	}
	o.recordEvidence(s, rep.Findings)
}

// countDenied adds one to gopherscope.denied, by the reason of the refusal (R6).
func (o *observer) countDenied(ev gopherscope.Event) {
	if o.deniedCounter == nil {
		return
	}
	o.deniedCounter.Add(o.base, 1, metric.WithAttributes(attribute.String(attrDeniedReason, ev.Reason)))
}
