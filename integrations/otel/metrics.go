// File metrics.go holds the instruments of the module and the counting of an ended session and of a denied request (RFC-0014 §3, R6). An
// instrument the SDK refused to create stays nil, and the records that would go to it are dropped.

package otelscope

import (
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/fsvxavier/gopherscope"
)

// createInstruments creates the four instruments of the catalogue (RFC-0014 §3) on m.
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
}

// countSessionEnd counts an ended session: one session, its duration when its start event was seen, and one finding per problem of
// the report (R6). The attributes are enum values only, so the cardinality stays bounded (RFC-0014 §3).
func (o *observer) countSessionEnd(s *session, ev gopherscope.Event) {
	ctx := o.base
	rep := ev.Report
	state := attribute.String(attrSessionState, string(rep.Session.State))
	recipe := attribute.String(attrRecipe, ev.Recipe)
	if o.sessionsCounter != nil {
		o.sessionsCounter.Add(ctx, 1, metric.WithAttributes(recipe, state, attribute.String(attrTrigger, ev.Trigger)))
	}
	if s != nil && o.durationHistogram != nil {
		o.durationHistogram.Record(ctx, ev.Time.Sub(s.started).Seconds(), metric.WithAttributes(recipe, state))
	}
	if o.findingsCounter == nil {
		return
	}
	for _, f := range rep.Findings {
		o.findingsCounter.Add(ctx, 1, metric.WithAttributes(
			attribute.String(attrFindingCode, f.Code),
			attribute.String(attrFindingSeverity, string(f.Severity)),
			attribute.String(attrFindingConfidence, string(f.Confidence)),
		))
	}
}

// countDenied adds one to gopherscope.denied, by the reason of the refusal (R6).
func (o *observer) countDenied(ev gopherscope.Event) {
	if o.deniedCounter == nil {
		return
	}
	o.deniedCounter.Add(o.base, 1, metric.WithAttributes(attribute.String(attrDeniedReason, ev.Reason)))
}
