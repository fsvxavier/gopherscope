// File logs.go holds the log record of each finding (RFC-0014 §3, R7): its event name, its severity mapped to the levels of the API, and the
// title in en-US as the body. The record carries the context of the session span, so the SDK correlates it with the trace.

package otelscope

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/log"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/report"
)

// emitFindings writes one log record per finding whose severity reaches the minimum of WithMinSeverity (R7). ctx carries the session span,
// so the record gets its trace_id and span_id. A finding whose first exemplar is a trace_id also gets that trace as an attribute (R6).
func (o *observer) emitFindings(ctx context.Context, ev gopherscope.Event, rep *report.Report) {
	for _, f := range rep.Findings {
		if f.Severity.Rank() < o.cfg.minSeverity.Rank() {
			continue
		}
		var r log.Record
		r.SetEventName(logFinding)
		r.SetTimestamp(ev.Time)
		r.SetSeverity(severityLevel(f.Severity))
		r.SetSeverityText(string(f.Severity))
		r.SetBody(attribute.StringValue(titleEN(f)))
		attrs := []attribute.KeyValue{
			attribute.String(attrFindingCode, f.Code),
			attribute.String(attrFindingSeverity, string(f.Severity)),
			attribute.String(attrFindingConfidence, string(f.Confidence)),
			attribute.String(attrSessionID, ev.SessionID),
			attribute.String(attrFindingProfile, f.Profile),
			attribute.String(attrFindingAttribution, string(f.Attribution)),
			attribute.String(attrCodeFunction, f.Location.Function),
			attribute.String(attrCodeFile, f.Location.File),
		}
		if f.Location.Line > 0 {
			attrs = append(attrs, attribute.Int(attrCodeLine, f.Location.Line))
		}
		if len(f.Exemplars) > 0 && f.Exemplars[0].Label == exemplarLabelTraceID {
			attrs = append(attrs, attribute.String(attrFindingExemplarTraceID, f.Exemplars[0].Value))
		}
		r.AddAttributes(attrs...)
		o.logger.Emit(ctx, r)
	}
}

// severityLevel maps the severity of a finding to the level of its log record (R7): critical and high are ERROR, medium is WARN, and low
// and info are INFO.
func severityLevel(s report.Severity) log.Severity {
	switch s {
	case report.SeverityCritical, report.SeverityHigh:
		return log.SeverityError
	case report.SeverityMedium:
		return log.SeverityWarn
	default:
		return log.SeverityInfo
	}
}

// titleEN returns the title of a finding in en-US, as report.RenderText gives it (RFC-0015 §4.1). When the catalogue has no text for the
// code, the code itself is the body.
func titleEN(f report.Finding) string {
	t, err := report.RenderText(f, "en-US")
	if err != nil {
		return f.Code
	}
	return t.Title
}
