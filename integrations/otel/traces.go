// File traces.go holds the spans of a session (RFC-0014 §3 Parte A, §5 R4, R5): the session span, opened at its start event and closed at
// its end event, and one span for each finished step, as its child.

package otelscope

import (
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/report"
)

// start opens the span of a session at the instant of its start event (R4). The span is the root of a new trace even when the event
// carries a parent: the session does not run inside the request, so the context of the parent becomes a link, not the parent.
func (o *observer) start(ev gopherscope.Event) {
	s := &session{started: ev.Time}
	if o.cfg.traces {
		opts := []trace.SpanStartOption{
			trace.WithNewRoot(),
			trace.WithTimestamp(ev.Time),
			trace.WithAttributes(attribute.String(attrSessionID, ev.SessionID), attribute.String(attrRecipe, ev.Recipe),
				attribute.String(attrTrigger, ev.Trigger)),
		}
		if ev.Parent != nil {
			if sc := trace.SpanContextFromContext(ev.Parent); sc.IsValid() {
				opts = append(opts, trace.WithLinks(trace.Link{SpanContext: sc}))
			}
		}
		_, s.span = o.tracer.Start(o.base, spanSession, opts...)
	}
	for _, old := range o.table.put(ev.SessionID, s) {
		o.abandon(old)
	}
}

// abandon ends a session that never got its end event, with the error "abandoned" (RFC-0014 §7). A session without span is a no-op.
func (o *observer) abandon(s *session) {
	if s == nil || s.span == nil {
		return
	}
	s.span.SetStatus(codes.Error, "abandoned")
	s.span.End()
}

// closeSpan sets the result of the session on its span, marks a failed session with an error, and ends the span at the instant of the end
// event (R4). With a nil report it only ends the span. A nil session or a session without span (traces off) is a no-op.
func (o *observer) closeSpan(s *session, ev gopherscope.Event, rep *report.Report) {
	if s == nil || s.span == nil {
		return
	}
	if rep != nil {
		attrs := []attribute.KeyValue{
			attribute.String(attrSessionState, string(rep.Session.State)),
			attribute.Int(attrFindingsCount, len(rep.Findings)),
		}
		if rep.Summary.MaxSeverity != "" {
			attrs = append(attrs, attribute.String(attrMaxSeverity, string(rep.Summary.MaxSeverity)))
		}
		s.span.SetAttributes(attrs...)
		if rep.Session.State == report.StateFailed {
			s.span.SetStatus(codes.Error, "session failed")
		}
	}
	s.span.End(trace.WithTimestamp(ev.Time))
}

// step opens and closes the span of a finished step as a child of the session span, with the instants of the step (R5). A step named
// collect:<kind> is gopherscope.collect with its profile kind; any other is gopherscope.analyze. A skipped step carries the reason.
// The count of detectors is not in the event (RFC-0014 §4.1), so the span does not carry gopherscope.detectors.count.
func (o *observer) step(ev gopherscope.Event) {
	if !o.cfg.traces || ev.Step == nil {
		return
	}
	parent := o.base
	if s := o.table.get(ev.SessionID); s != nil && s.span != nil {
		parent = trace.ContextWithSpan(o.base, s.span)
	}
	name := spanAnalyze
	var attrs []attribute.KeyValue
	if kind, ok := strings.CutPrefix(ev.Step.Name, "collect:"); ok {
		name = spanCollect
		attrs = append(attrs, attribute.String(attrProfileKind, kind))
	}
	if ev.Step.Skipped != "" {
		attrs = append(attrs, attribute.String(attrStepSkipped, ev.Step.Skipped))
	}
	_, sp := o.tracer.Start(parent, name, trace.WithTimestamp(ev.Step.Start), trace.WithAttributes(attrs...))
	sp.End(trace.WithTimestamp(ev.Step.End))
}
