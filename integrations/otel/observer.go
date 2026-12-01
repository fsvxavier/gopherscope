// File observer.go holds Observer, the function that WithObserver receives (RFC-0014 §4.1, §5 R1 to R3, R6): its options, the table of the
// open sessions and the dispatch of each event. The spans, the metrics and the log records are in traces.go, metrics.go and logs.go.

package otelscope

import (
	"context"
	"runtime/pprof"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
)

// maxSessions bounds the sessions the observer keeps open. When a new one would exceed it, the oldest is ended with the error "abandoned",
// so a session whose end never comes does not grow the memory of the application (RFC-0014 §7, review focus of BE-F3-010).
const maxSessions = 64

// config holds what Observer was given: the three providers and the signals to emit.
type config struct {
	tp      trace.TracerProvider
	mp      metric.MeterProvider
	lp      log.LoggerProvider
	traces  bool
	metrics bool
	logs    bool
	// minSeverity is the lowest severity of a finding that becomes a log record (R7).
	minSeverity report.Severity
}

// Option configures Observer.
type Option func(*config)

// WithTracerProvider sets the provider of the spans. Without it, Observer uses otel.GetTracerProvider (R3).
func WithTracerProvider(tp trace.TracerProvider) Option {
	return func(c *config) { c.tp = tp }
}

// WithMeterProvider sets the provider of the metrics. Without it, Observer uses otel.GetMeterProvider (R3).
func WithMeterProvider(mp metric.MeterProvider) Option {
	return func(c *config) { c.mp = mp }
}

// WithLoggerProvider sets the provider of the log records. Without it, Observer uses otel.GetLoggerProvider (R3).
func WithLoggerProvider(lp log.LoggerProvider) Option {
	return func(c *config) { c.lp = lp }
}

// WithoutTraces turns the spans off; the metrics and the log records stay on.
func WithoutTraces() Option {
	return func(c *config) { c.traces = false }
}

// WithoutMetrics turns the metrics off; the spans and the log records stay on.
func WithoutMetrics() Option {
	return func(c *config) { c.metrics = false }
}

// WithoutLogs turns the log records off; the spans and the metrics stay on.
func WithoutLogs() Option {
	return func(c *config) { c.logs = false }
}

// WithMinSeverity sets the lowest severity of a finding that becomes a log record (R7). The default is info, which logs every finding.
// It does not change the counters: gopherscope.findings counts all the findings.
func WithMinSeverity(s report.Severity) Option {
	return func(c *config) { c.minSeverity = s }
}

// Observer returns the function to give to gopherscope.WithObserver. For each session it opens and closes a span, adds to the counters
// and writes one log record per finding (RFC-0014 §4.1, Parte A). Observer returns no error: a failure to emit is handled by the SDK of
// the application (RFC-0014 §6). The observer is called in the goroutine of the session and must return quickly (RFC-0014 §10.1).
//
// Example: gopherscope.New(gopherscope.WithObserver(otelscope.Observer())) sends the telemetry to the global providers of the API.
func Observer(opts ...Option) func(gopherscope.Event) {
	return newObserver(opts...).handle
}

// observer is the state behind Observer: the providers, the instruments created once, and the table of the open sessions.
type observer struct {
	cfg    config
	base   context.Context // carries the label of the observer, so that its CPU stays out of the analysis (RFC-0014 §5 R2)
	tracer trace.Tracer
	logger log.Logger
	table  sessionTable

	// The instruments are nil when the traces or the metrics are off, or when the SDK refused to create one (see metrics.go).
	sessionsCounter   metric.Int64Counter
	durationHistogram metric.Float64Histogram
	findingsCounter   metric.Int64Counter
	deniedCounter     metric.Int64Counter
	// The evidence gauges, one per unit (RFC-0014 §5 R14); see gaugeFor.
	evidenceDuration metric.Float64Gauge
	evidenceSize     metric.Float64Gauge
	evidenceCount    metric.Float64Gauge
	evidenceRatio    metric.Float64Gauge
}

// newObserver builds an observer from opts, with the global providers where none was given, and creates its instruments.
func newObserver(opts ...Option) *observer {
	c := config{traces: true, metrics: true, logs: true, minSeverity: report.SeverityInfo}
	for _, opt := range opts {
		opt(&c)
	}
	if c.tp == nil {
		c.tp = otel.GetTracerProvider()
	}
	if c.mp == nil {
		c.mp = otel.GetMeterProvider()
	}
	if c.lp == nil {
		c.lp = otel.GetLoggerProvider()
	}
	o := &observer{
		cfg:    c,
		base:   pprof.WithLabels(context.Background(), pprof.Labels(analysis.SelfLabel, "1")),
		tracer: c.tp.Tracer(ScopeName, trace.WithInstrumentationVersion(ScopeVersion)),
		logger: c.lp.Logger(ScopeName, log.WithInstrumentationVersion(ScopeVersion)),
		table:  sessionTable{m: map[string]*session{}},
	}
	if c.metrics {
		o.createInstruments(c.mp.Meter(ScopeName, metric.WithInstrumentationVersion(ScopeVersion)))
	}
	return o
}

// handle dispatches one event to the function of its kind (RFC-0014 §3). Kinds it does not know are ignored.
func (o *observer) handle(ev gopherscope.Event) {
	switch ev.Kind {
	case gopherscope.EventSessionStart:
		o.start(ev)
	case gopherscope.EventStepEnd:
		o.step(ev)
	case gopherscope.EventSessionEnd:
		o.end(ev)
	case gopherscope.EventDenied:
		o.onDenied(ev)
	}
}

// end closes the span of the session, counts it, and writes its findings (RFC-0014 §3, R4, R6, R7). An event without report has no
// result to count, so only the span is closed.
func (o *observer) end(ev gopherscope.Event) {
	s := o.table.take(ev.SessionID)
	if ev.Report == nil {
		o.closeSpan(s, ev, nil)
		return
	}
	o.closeSpan(s, ev, ev.Report)
	if o.cfg.metrics {
		o.countSessionEnd(s, ev)
	}
	if o.cfg.logs {
		ctx := o.base
		if s != nil && s.span != nil {
			ctx = trace.ContextWithSpan(o.base, s.span)
		}
		o.emitFindings(ctx, ev, ev.Report)
	}
}

// onDenied counts a request the API refused, by reason. It opens no span and writes no log record (R6).
func (o *observer) onDenied(ev gopherscope.Event) {
	if o.cfg.metrics {
		o.countDenied(ev)
	}
}

// sessionTable holds the sessions that started and did not end yet, by id, and the order in which they started. Its lock covers the
// map and the order; the spans are ended outside of it.
type sessionTable struct {
	mu    sync.Mutex
	m     map[string]*session
	order []string // ids, the oldest first
}

// session is an open session: its span (nil when the traces are off) and the instant it started, for the duration.
type session struct {
	span    trace.Span
	started time.Time
}

// put stores s under id and returns the sessions that must be abandoned: the one that had the same id, and the oldest ones beyond
// maxSessions.
func (t *sessionTable) put(id string, s *session) []*session {
	t.mu.Lock()
	defer t.mu.Unlock()
	var evicted []*session
	if old, dup := t.m[id]; dup {
		evicted = append(evicted, old)
		t.removeID(id)
	}
	t.m[id] = s
	t.order = append(t.order, id)
	for len(t.order) > maxSessions {
		oldest := t.order[0]
		t.order = t.order[1:]
		evicted = append(evicted, t.m[oldest])
		delete(t.m, oldest)
	}
	return evicted
}

// take removes the session with id and returns it, or nil when it is not open.
func (t *sessionTable) take(id string) *session {
	t.mu.Lock()
	defer t.mu.Unlock()
	s, ok := t.m[id]
	if !ok {
		return nil
	}
	delete(t.m, id)
	t.removeID(id)
	return s
}

// get returns the open session with id, or nil.
func (t *sessionTable) get(id string) *session {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.m[id]
}

// removeID deletes id from the order. The caller holds the lock.
func (t *sessionTable) removeID(id string) {
	for i, x := range t.order {
		if x == id {
			t.order = append(t.order[:i], t.order[i+1:]...)
			return
		}
	}
}
