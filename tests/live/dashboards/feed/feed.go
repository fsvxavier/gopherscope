// File feed.go sends the synthetic telemetry of RFC-0017 §9 T9 through otelscope.Observer and the OTLP/HTTP exporters to the collector.
// It runs from cmd/up, before the tests: the tests only read the backends (AGENTS.md §3: the HTTP calls go through tests/live/pkg/stack).

// Package feed sends the synthetic telemetry that the live tests of the dashboards check: one done session with the 22 codes of
// report.Codes, a session with a skipped step, a failed session and the three refusals of RFC-0014 §4.1, in two batches (RFC-0017 §9 T9).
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

// pairsOf returns the pairs of the list for code.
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
	// two samples in it (RFC-0017 §10.1, 2026-12-01). ForceFlush after each round still sends it at once.
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithResource(res), sdkmetric.WithReader(sdkmetric.NewPeriodicReader(me, sdkmetric.WithInterval(metricInterval))))
	lp := sdklog.NewLoggerProvider(sdklog.WithResource(res), sdklog.WithProcessor(sdklog.NewSimpleProcessor(le)))
	return tp, mp, lp, nil
}

// metricInterval is the export interval of the metric reader of the feed.
const metricInterval = 5 * time.Second

// rounds is the number of batches of the feed: each one is exported before the next starts, so the counters grow between three samples.
const rounds = 3

// round sends one batch: a done session with its findings, and a skipped step in a second session. Round two also sends a failed session
// and the three refusals of RFC-0014 §4.1. parent carries the trace of the request GET /x.
func round(obs func(gopherscope.Event), parent context.Context, n int, fs []report.Finding, refusals bool) {
	now := time.Now()
	done := fmt.Sprintf("feed-done-%d", n)
	session(obs, parent, done, report.StateDone, now, fs, false)
	session(obs, parent, fmt.Sprintf("feed-skip-%d", n), report.StateDone, now, nil, true)
	if !refusals {
		return
	}
	session(obs, parent, fmt.Sprintf("feed-failed-%d", n), report.StateFailed, now, nil, false)
	for _, r := range []string{"unauthorized", "rate_limited", "busy"} {
		obs(gopherscope.Event{Kind: gopherscope.EventDenied, Time: now, Reason: r, Recipe: "cpu-hot", Trigger: "manual", Parent: parent})
	}
}

// session sends the events of one session: its start, the step of collect (skipped in the first round, to prove the skip of O9), the step
// of analyze, and its end with the report.
func session(obs func(gopherscope.Event), parent context.Context, id string, state report.State, at time.Time, fs []report.Finding, skip bool) {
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

// Send sends the batches of the feed and waits until the backends have them and the rate panels have points. Each batch is exported before
// the next one leaves, and Send waits for the sessions counter to grow in Prometheus (a repeated query with a deadline, not a sleep). The
// span metrics come from the collector, which flushes about once a minute, so Send also waits for its counter and for the points of O4 and
// O8 (RFC-0017 §9 T11, §10.1 2026-12-01).
func Send(ctx context.Context) error {
	tp, mp, lp, err := providers(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tp.Shutdown(ctx); _ = lp.Shutdown(ctx); _ = mp.Shutdown(ctx) }()
	obs := otelscope.Observer(otelscope.WithTracerProvider(tp), otelscope.WithMeterProvider(mp), otelscope.WithLoggerProvider(lp))

	_, span := tp.Tracer(Service).Start(ctx, "GET /x")
	span.End()
	traceID := span.SpanContext().TraceID().String()
	parent := trace.ContextWithSpan(ctx, span)
	fs, err := findings(traceID)
	if err != nil {
		return err
	}

	client := stack.NewClient()
	prev := 0.0
	var firstCalls float64
	for n := 1; n <= rounds; n++ {
		round(obs, parent, n, fs, n == 2)
		if err := mp.ForceFlush(ctx); err != nil {
			return err
		}
		target := prev
		if err := stack.Poll(ctx, func() (bool, error) {
			v, err := sessionsTotal(ctx, client)
			if err != nil || v <= target {
				return false, err
			}
			prev = v
			return true, nil
		}); err != nil {
			return fmt.Errorf("lote %d: contador de sessões não cresceu: %w", n, err)
		}
		if n == 1 {
			if err := stack.Poll(ctx, func() (bool, error) {
				v, err := collectCalls(ctx, client)
				firstCalls = v
				return v > 0, err
			}); err != nil {
				return fmt.Errorf("primeira descarga do coletor: %w", err)
			}
		}
	}
	if err := stack.Poll(ctx, func() (bool, error) {
		v, err := collectCalls(ctx, client)
		return v > firstCalls, err
	}); err != nil {
		return fmt.Errorf("segunda descarga do coletor: %w", err)
	}
	return stack.Poll(ctx, func() (bool, error) {
		for _, q := range ratePanels {
			n, err := client.PromRangePoints(ctx, q, time.Minute)
			if err != nil || n == 0 {
				return false, err
			}
		}
		return true, nil
	})
}

// sessionsTotal returns the sum of gopherscope_sessions_total of the feed.
func sessionsTotal(ctx context.Context, client *stack.Client) (float64, error) {
	s, err := client.PromQuery(ctx, `sum(gopherscope_sessions_total{job="`+Service+`"})`)
	if err != nil || len(s) == 0 {
		return 0, err
	}
	return s[0].Value, nil
}

// ratePanels are the expressions of O4 and O8 with a fixed window of four minutes: the window the feed's samples sit in.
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
