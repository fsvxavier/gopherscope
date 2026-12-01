// File feed.go sends the synthetic telemetry of RFC-0017 §9 T9 through otelscope.Observer and the OTLP/HTTP exporters to the collector.
// It runs from cmd/feed, in the background, while the tests run: the tests only read the backends (AGENTS.md §3: the HTTP calls go through
// tests/live/pkg/stack).

// Package feed sends the synthetic telemetry that the live tests of the dashboards check: one done session with the 22 codes of
// report.Codes, a session with a skipped step, a failed session and the three refusals of RFC-0014 §4.1, repeated every Interval until
// the run ends (RFC-0017 §9 T9).
package feed

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/fsvxavier/gopherscope/tests/live/pkg/stack"

	"github.com/fsvxavier/gopherscope"
	otelscope "github.com/fsvxavier/gopherscope/integrations/otel"
	"github.com/fsvxavier/gopherscope/report"
)

// Service is the service.name of the synthetic feed: the job of its series and the stream label service_name of its logs. It is not
// the name of a real client (AGENTS.md §3).
const Service = "gopherscope-dashboards-live"

// OTLPEndpoint is the OTLP/HTTP port of the collector on the loopback (RFC-0017 §4.4).
const OTLPEndpoint = "127.0.0.1:4318"

// Evidence is one pair of the closed list of evidence_names.go (RFC-0014 §5 R14 regra 1): the code, the metric, the unit, and whether the
// pair has a threshold. The feed records every pair of the 22 codes, so each M3 panel has data.
type Evidence struct {
	Code, Metric, Unit string
	Threshold          bool
}

// evidenceList is copied from integrations/otel/evidence_names.go for the 22 codes; the 60 pairs are all the ones the M3 panels query.
var evidenceList = []Evidence{
	{"conc.mutex_contention", "wait_ratio", "ratio", true},
	{"conc.mutex_contention", "delay", "nanoseconds", false},
	{"conc.mutex_contention", "contentions", "count", false},
	{"conc.mutex_contention", "avg_wait", "nanoseconds", false},
	{"conc.mutex_contention", "runtime_lock_delay", "nanoseconds", false},
	{"conc.mutex_contention", "waiter", "nanoseconds", false},
	{"conc.channel_block", "wait_ratio", "ratio", true},
	{"conc.channel_block", "delay", "nanoseconds", false},
	{"conc.goroutine_leak", "leaked_goroutines", "count", false},
	{"conc.goroutine_leak", "growth", "count", true},
	{"conc.goroutine_leak", "goroutines_first", "count", false},
	{"conc.goroutine_leak", "goroutines_second", "count", false},
	{"conc.goroutine_leak", "goroutines", "count", true},
	{"conc.deadlock", "stuck_fraction", "ratio", true},
	{"conc.deadlock", "stuck_goroutines", "count", true},
	{"conc.thread_creation", "threadcreate_total", "count", true},
	{"conc.thread_creation", "gomaxprocs", "count", false},
	{"cpu.busy_loop", "core_fraction", "ratio", true},
	{"cpu.gc_pressure", "gc_share", "ratio", true},
	{"cpu.gc_pressure", "malloc_share", "ratio", false},
	{"cpu.gc_pressure", "allocator", "ratio", false},
	{"cpu.gc_pressure", "alloc_space_top", "bytes", false},
	{"cpu.gc_pressure", "alloc_space_top_share", "ratio", false},
	{"cpu.serialization", "share", "ratio", true},
	{"cpu.serialization", "reflect_share", "ratio", false},
	{"cpu.regex_compile", "share", "ratio", true},
	{"cpu.logging", "share", "ratio", true},
	{"cpu.hot_path", "flat_share", "ratio", true},
	{"cpu.hot_path", "cum_share", "ratio", true},
	{"mem.alloc_churn", "alloc_space", "bytes", true},
	{"mem.alloc_churn", "alloc_share", "ratio", true},
	{"mem.alloc_churn", "retained_ratio", "ratio", true},
	{"mem.string_concat", "alloc_objects", "count", true},
	{"mem.read_all", "alloc_space", "bytes", true},
	{"mem.read_all", "avg_object_bytes", "bytes", true},
	{"mem.read_all", "alloc_objects", "count", false},
	{"mem.heap_escape", "alloc_objects", "count", true},
	{"mem.heap_escape", "avg_object_bytes", "bytes", true},
	{"mem.leak", "inuse_growth", "bytes", true},
	{"mem.leak", "growth_ratio", "ratio", true},
	{"mem.leak", "inuse_first", "bytes", false},
	{"mem.leak", "inuse_second", "bytes", false},
	{"mem.leak", "bytes_per_minute", "bytes", false},
	{"mem.leak", "inuse_retained", "bytes", false},
	{"rt.gc_latency", "gc_time_share", "ratio", true},
	{"rt.gc_latency", "gc_assist_share", "ratio", true},
	{"conc.low_parallelism", "idle_share", "ratio", false},
	{"conc.low_parallelism", "utilization", "ratio", true},
	{"conc.low_parallelism", "wait_share", "ratio", true},
	{"rt.sched_latency", "runnable_wait_p99", "nanoseconds", true},
	{"rt.sched_latency", "runnable_wait_p50", "nanoseconds", false},
	{"rt.sched_latency", "runnable_wait_max", "nanoseconds", false},
	{"rt.sched_latency", "gomaxprocs", "count", false},
	{"io.slow_external_call", "waiting_goroutines", "count", true},
	{"io.slow_external_call", "wait_minutes", "count", true},
	{"io.slow_external_call", "growth", "count", false},
	{"io.n_plus_one", "sql_share", "ratio", true},
	{"io.n_plus_one", "sql_total_share", "ratio", true},
	{"io.conn_pool_starvation", "waiting_goroutines", "count", true},
	{"io.conn_pool_starvation", "block_delay", "nanoseconds", false},
}

// PairsOf returns the pairs of the list for code.
func PairsOf(code string) []Evidence {
	var out []Evidence
	for _, e := range evidenceList {
		if e.Code == code {
			out = append(out, e)
		}
	}
	return out
}

// valueOf returns a value of the unit that is inside the range of the evidence; the threshold is half of it.
func valueOf(unit string) float64 {
	switch unit {
	case "ratio":
		return 0.5
	case "nanoseconds":
		return 2e6
	case "bytes":
		return 1e6
	}
	return 10
}

// findings returns one finding per code of the catalog, each with the evidence of its pair (RFC-0017 T9).
func findings(traceID string) ([]report.Finding, error) {
	codes := report.Codes()
	if len(codes) != 22 {
		return nil, fmt.Errorf("o catálogo tem %d códigos; T9 pede 22", len(codes))
	}
	out := make([]report.Finding, 0, len(codes))
	for _, code := range codes {
		var ev []report.Evidence
		for _, p := range PairsOf(code) {
			v := valueOf(p.Unit)
			th := 0.0
			if p.Threshold {
				th = v / 2
			}
			ev = append(ev, report.Evidence{Metric: p.Metric, Value: v, Unit: p.Unit, Threshold: th})
		}
		if len(ev) == 0 {
			return nil, fmt.Errorf("código %s sem par de evidence_names.go", code)
		}
		f := report.Finding{
			Code:        code,
			Severity:    report.SeverityMedium,
			Confidence:  report.ConfidenceHigh,
			Attribution: report.AttributionUser,
			Profile:     strings.SplitN(code, ".", 2)[0],
			Evidence:    ev,
		}
		// The exemplar of cpu.hot_path is the trace of GET /x: the log record and the metric take it from here (RFC-0017 T12, R6).
		if code == "cpu.hot_path" {
			f.Exemplars = []report.Exemplar{{Label: "trace_id", Value: traceID, Samples: 1}}
		}
		out = append(out, f)
	}
	return out, nil
}

// providers builds the three SDK providers over the OTLP/HTTP exporters of the collector, with service.name set to Service.
func providers(ctx context.Context) (*sdktrace.TracerProvider, *sdkmetric.MeterProvider, *sdklog.LoggerProvider, error) {
	te, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpoint(OTLPEndpoint), otlptracehttp.WithInsecure())
	if err != nil {
		return nil, nil, nil, err
	}
	me, err := otlpmetrichttp.New(ctx, otlpmetrichttp.WithEndpoint(OTLPEndpoint), otlpmetrichttp.WithInsecure())
	if err != nil {
		return nil, nil, nil, err
	}
	le, err := otlploghttp.New(ctx, otlploghttp.WithEndpoint(OTLPEndpoint), otlploghttp.WithInsecure())
	if err != nil {
		return nil, nil, nil, err
	}
	res := resource.NewSchemaless(attribute.String("service.name", Service))
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(te), sdktrace.WithResource(res))
	// The reader exports every 5 s, so the counters have samples close together: a rate or an increase over a window of a few steps has
	// two samples in it (RFC-0017 §10.1, 2026-12-01).
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithResource(res), sdkmetric.WithReader(sdkmetric.NewPeriodicReader(me, sdkmetric.WithInterval(metricInterval))))
	lp := sdklog.NewLoggerProvider(sdklog.WithResource(res), sdklog.WithProcessor(sdklog.NewSimpleProcessor(le)))
	return tp, mp, lp, nil
}

// metricInterval is the export interval of the metric reader of the feed.
const metricInterval = 5 * time.Second

// Interval is the time between two rounds of the feed. It is the same as the export interval of the metric reader, so every series of the
// backends gets a new point about every 5 s while the feed runs.
const Interval = metricInterval

// round sends one batch: a done session with its findings, a skipped step in a second session, a failed session and the three refusals of
// RFC-0014 §4.1. parent carries the trace of the request GET /x.
func round(parent context.Context, obs func(gopherscope.Event), n int, fs []report.Finding) {
	now := time.Now()
	session(parent, obs, fmt.Sprintf("feed-done-%d", n), report.StateDone, now, fs, false)
	session(parent, obs, fmt.Sprintf("feed-skip-%d", n), report.StateDone, now, nil, true)
	session(parent, obs, fmt.Sprintf("feed-failed-%d", n), report.StateFailed, now, nil, false)
	for _, r := range []string{"unauthorized", "rate_limited", "busy"} {
		obs(gopherscope.Event{Kind: gopherscope.EventDenied, Time: now, Reason: r, Recipe: "cpu-hot", Trigger: "manual", Parent: parent})
	}
}

// session sends the events of one session: its start, the step of collect (skipped in the first round, to prove the skip of O9), the step
// of analyze, and its end with the report.
func session(parent context.Context, obs func(gopherscope.Event), id string, state report.State, at time.Time, fs []report.Finding, skip bool) {
	base := gopherscope.Event{SessionID: id, Recipe: "cpu-hot", Trigger: "manual", Parent: parent}
	ev := base
	ev.Kind, ev.Time = gopherscope.EventSessionStart, at
	obs(ev)
	// The collect step is sent in every session, so gopherscope.collect has spans in every batch (the rates of O8 need two batches).
	ev = base
	ev.Kind, ev.Time = gopherscope.EventStepEnd, at
	ev.Step = &gopherscope.StepInfo{Name: "collect:cpu", Start: at, End: at}
	if skip {
		ev.Step.Skipped = "sem perfil nesta janela"
	}
	obs(ev)
	ev = base
	ev.Kind, ev.Time = gopherscope.EventStepEnd, at
	ev.Step = &gopherscope.StepInfo{Name: "analyze", Start: at, End: at}
	obs(ev)
	ev = base
	ev.Kind, ev.Time = gopherscope.EventSessionEnd, at
	ev.Report = &report.Report{
		SchemaVersion: 1,
		Session:       report.Session{ID: id, State: state, Recipe: "cpu-hot", Trigger: "manual", StartedAt: at, FinishedAt: at, Service: Service},
		Findings:      fs,
	}
	obs(ev)
}

// Options configures Run.
type Options struct {
	// Ready is called once, when every gate of Run has passed: the backends hold the feed and every rate expression has points. An error
	// ends Run with that error, so a caller that cannot announce the readiness (a file it cannot write) does not leave its waiter hanging.
	Ready func() error
	// ReadyTimeout bounds the wait for Ready; Run returns an error that names the open gates when it ends first. Zero means no bound.
	ReadyTimeout time.Duration
}

// Run sends a round of synthetic telemetry every Interval until ctx ends, so that the counters of the backends keep growing and every rate
// has samples inside its window whenever a test queries it (RFC-0017 §9 T9 to T14, §10.1 2026-12-01). The providers live for the whole
// run, so no cumulative counter is reset. It calls opts.Ready once the gates pass; the gate queries fail soft (an error is "not ready
// yet"), because the backends are still ingesting. When ctx ends it flushes and shuts the providers down with a context of its own, since
// ctx is done, and returns nil. It returns an error only when the providers do not start or ReadyTimeout ends first.
func Run(ctx context.Context, opts Options) error {
	tp, mp, lp, err := providers(ctx)
	if err != nil {
		return err
	}
	defer func() {
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = tp.Shutdown(sctx)
		_ = lp.Shutdown(sctx)
		_ = mp.Shutdown(sctx)
	}()
	obs := otelscope.Observer(otelscope.WithTracerProvider(tp), otelscope.WithMeterProvider(mp), otelscope.WithLoggerProvider(lp))

	_, span := tp.Tracer(Service).Start(ctx, "GET /x")
	span.End()
	parent := trace.ContextWithSpan(ctx, span)
	fs, err := findings(span.SpanContext().TraceID().String())
	if err != nil {
		return err
	}

	client := stack.NewClient()
	g := &gates{calls: map[float64]bool{}}
	start := time.Now()
	ready := false
	t := time.NewTicker(Interval)
	defer t.Stop()
	for n := 1; ; n++ {
		round(parent, obs, n, fs)
		if !ready {
			open := g.open(ctx, client)
			switch {
			case len(open) == 0:
				ready = true
				if opts.Ready != nil {
					if err := opts.Ready(); err != nil {
						return fmt.Errorf("feed: anunciar o pronto: %w", err)
					}
				}
			case opts.ReadyTimeout > 0 && time.Since(start) > opts.ReadyTimeout:
				return fmt.Errorf("feed: não ficou pronto em %s: abertos: %s", opts.ReadyTimeout, strings.Join(open, "; "))
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// gates holds what the readiness check remembers between rounds: the values of the span-metric counter it has seen.
type gates struct {
	calls map[float64]bool
}

// open returns the gates that have not passed, one text each: the sessions and the three refusals are in Prometheus, the collector has
// flushed the span metrics at least twice (the counter took two values), and the rate expressions of O4 and O8 have points.
func (g *gates) open(ctx context.Context, client *stack.Client) []string {
	var open []string
	qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if v, err := sessionsTotal(qctx, client); err != nil || v <= 0 {
		open = append(open, fmt.Sprintf("sessões (%v, %v)", v, err))
	}
	if v, err := deniedTotal(qctx, client); err != nil || v < 3 {
		open = append(open, fmt.Sprintf("recusas (%v, %v)", v, err))
	}
	if v, err := collectCalls(qctx, client); err == nil && v > 0 {
		g.calls[v] = true
	}
	if len(g.calls) < 2 {
		open = append(open, fmt.Sprintf("descargas do coletor vistas: %d, pede 2", len(g.calls)))
	}
	for _, q := range ratePanels {
		if n, err := client.PromRangePoints(qctx, q, time.Minute); err != nil || n == 0 {
			open = append(open, fmt.Sprintf("pontos de %.40s (%d, %v)", q, n, err))
		}
	}
	return open
}

// deniedTotal returns the sum of gopherscope_denied_total of the feed: the three refusals of round two.
func deniedTotal(ctx context.Context, client *stack.Client) (float64, error) {
	s, err := client.PromQuery(ctx, `sum(gopherscope_denied_total{job="`+Service+`"})`)
	if err != nil || len(s) == 0 {
		return 0, err
	}
	return s[0].Value, nil
}

// sessionsTotal returns the sum of gopherscope_sessions_total of the feed.
func sessionsTotal(ctx context.Context, client *stack.Client) (float64, error) {
	s, err := client.PromQuery(ctx, `sum(gopherscope_sessions_total{job="`+Service+`"})`)
	if err != nil || len(s) == 0 {
		return 0, err
	}
	return s[0].Value, nil
}

// ratePanels are the expressions of O4 and O8 with a fixed window of four minutes: they have points once the series have two samples.
var ratePanels = []string{
	`histogram_quantile(0.5, sum by (le, gopherscope_recipe) (rate(gopherscope_session_duration_seconds_bucket{job="` + Service + `"}[4m])))`,
	`histogram_quantile(0.95, sum by (le, span_name, gopherscope_profile_kind) (rate(traces_span_metrics_duration_seconds_bucket{job="` + Service + `",span_name=~"gopherscope.collect|gopherscope.analyze"}[4m])))`,
}

// collectCalls returns the sum of the calls of gopherscope.collect in the span metrics of the feed.
func collectCalls(ctx context.Context, client *stack.Client) (float64, error) {
	s, err := client.PromQuery(ctx, `sum(traces_span_metrics_calls_total{job="`+Service+`",span_name="gopherscope.collect"})`)
	if err != nil || len(s) == 0 {
		return 0, err
	}
	return s[0].Value, nil
}
