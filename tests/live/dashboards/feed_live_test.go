//go:build live

// File feed_live_test.go sends the synthetic telemetry of RFC-0017 §9 T9 through otelscope.Observer and the OTLP/HTTP exporters to the
// collector, and checks in the backends what it produced (T9), the names of §4.2 (T10) and the exemplar that links to the trace (T12).

package dashboards

import (
	"context"
	"fmt"
	"strings"
	"testing"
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

	"github.com/fsvxavier/gopherscope"
	otelscope "github.com/fsvxavier/gopherscope/integrations/otel"
	"github.com/fsvxavier/gopherscope/report"
)

// feedService is the service.name of the synthetic feed: the job of its series and the stream label service_name of its logs. It is not
// the name of a real client (AGENTS.md §3).
const feedService = "gopherscope-dashboards-live"

// otlpEndpoint is the OTLP/HTTP port of the collector on the loopback (RFC-0017 §4.4).
const otlpEndpoint = "127.0.0.1:4318"

// feedTraceID is the trace of the span "GET /x" that the request of the feed carries; the exemplar of cpu.hot_path points to it (T12).
var feedTraceID string

// evidence is one pair of the closed list of evidence_names.go (RFC-0014 §5 R14 regra 1): the code, the metric, the unit, and whether the
// pair has a threshold. The feed records every pair of the 22 codes, so each M3 panel has data.
type evidence struct {
	code, metric, unit string
	threshold          bool
}

// evidenceList is copied from integrations/otel/evidence_names.go for the 22 codes; the 60 pairs are all the ones the M3 panels query.
var evidenceList = []evidence{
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
func pairsOf(code string) []evidence {
	var out []evidence
	for _, e := range evidenceList {
		if e.code == code {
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
		for _, p := range pairsOf(code) {
			v := valueOf(p.unit)
			th := 0.0
			if p.threshold {
				th = v / 2
			}
			ev = append(ev, report.Evidence{Metric: p.metric, Value: v, Unit: p.unit, Threshold: th})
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

// providers builds the three SDK providers over the OTLP/HTTP exporters of the collector, with service.name set to feedService.
func providers(ctx context.Context) (*sdktrace.TracerProvider, *sdkmetric.MeterProvider, *sdklog.LoggerProvider, error) {
	te, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpoint(otlpEndpoint), otlptracehttp.WithInsecure())
	if err != nil {
		return nil, nil, nil, err
	}
	me, err := otlpmetrichttp.New(ctx, otlpmetrichttp.WithEndpoint(otlpEndpoint), otlpmetrichttp.WithInsecure())
	if err != nil {
		return nil, nil, nil, err
	}
	le, err := otlploghttp.New(ctx, otlploghttp.WithEndpoint(otlpEndpoint), otlploghttp.WithInsecure())
	if err != nil {
		return nil, nil, nil, err
	}
	res := resource.NewSchemaless(attribute.String("service.name", feedService))
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(te), sdktrace.WithResource(res))
	// The metric reader exports only on ForceFlush, so the test controls when each batch leaves (the rates need two batches).
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithResource(res), sdkmetric.WithReader(sdkmetric.NewPeriodicReader(me, sdkmetric.WithInterval(time.Hour))))
	lp := sdklog.NewLoggerProvider(sdklog.WithResource(res), sdklog.WithProcessor(sdklog.NewSimpleProcessor(le)))
	return tp, mp, lp, nil
}

// round sends one batch: a done session with its findings and a skipped step (only in round one), a failed session, and the three
// refusals of RFC-0014 §4.1 (only in round two). parent carries the trace of the request GET /x.
func round(obs func(gopherscope.Event), parent context.Context, n int, fs []report.Finding, first bool) {
	now := time.Now()
	done := fmt.Sprintf("feed-done-%d", n)
	session(obs, parent, done, report.StateDone, now, fs, false)
	session(obs, parent, fmt.Sprintf("feed-skip-%d", n), report.StateDone, now, nil, true)
	if first {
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
		Session:       report.Session{ID: id, State: state, Recipe: "cpu-hot", Trigger: "manual", StartedAt: at, FinishedAt: at, Service: feedService},
		Findings:      fs,
	}
	obs(ev)
}

// sendFeed sends the two batches of the feed and waits until the backends have them: the first batch is in the spans-metrics counters
// before the second one leaves, so the second batch makes the rates of O4 and O8 have two samples (RFC-0017 §5, T11).
func sendFeed(ctx context.Context) error {
	tp, mp, lp, err := providers(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tp.Shutdown(ctx); _ = lp.Shutdown(ctx); _ = mp.Shutdown(ctx) }()
	obs := otelscope.Observer(otelscope.WithTracerProvider(tp), otelscope.WithMeterProvider(mp), otelscope.WithLoggerProvider(lp))

	_, span := tp.Tracer(feedService).Start(ctx, "GET /x")
	span.End()
	feedTraceID = span.SpanContext().TraceID().String()
	parent := trace.ContextWithSpan(ctx, span)
	fs, err := findings(feedTraceID)
	if err != nil {
		return err
	}

	round(obs, parent, 1, fs, true)
	if err := mp.ForceFlush(ctx); err != nil {
		return err
	}
	var first float64
	if err := poll(ctx, func() (bool, error) {
		v, err := collectCalls(ctx)
		first = v
		return v > 0, err
	}); err != nil {
		return fmt.Errorf("primeira descarga do coletor: %w", err)
	}
	round(obs, parent, 2, fs, false)
	if err := mp.ForceFlush(ctx); err != nil {
		return err
	}
	// The rate of O8 is zero, and its histogram_quantile is NaN, unless the second batch has reached the backend after the first one: wait
	// until the counter grew (RFC-0017 §9 T11, §10.1 2026-12-01).
	return poll(ctx, func() (bool, error) {
		v, err := collectCalls(ctx)
		return v > first, err
	})
}

// collectCalls returns the sum of the calls of gopherscope.collect in the span metrics of the feed.
func collectCalls(ctx context.Context) (float64, error) {
	s, err := client.PromQuery(ctx, `sum(traces_span_metrics_calls_total{job="`+feedService+`",span_name="gopherscope.collect"})`)
	if err != nil || len(s) == 0 {
		return 0, err
	}
	return s[0].Value, nil
}

// TestFeedSynthetic checks T9 in the backends: the sessions done and failed, the three refusals, the 22 codes, and the skipped step.
func TestFeedSynthetic(t *testing.T) {
	skipWithoutStack(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	job := `{job="` + feedService + `"}`
	states := map[string]bool{}
	reasons := map[string]bool{}
	codes := map[string]bool{}
	err := poll(ctx, func() (bool, error) {
		s, err := client.PromQuery(ctx, `sum by (gopherscope_session_state) (gopherscope_sessions_total`+job+`)`)
		if err != nil {
			return false, err
		}
		for _, x := range s {
			if x.Value > 0 {
				states[x.Labels["gopherscope_session_state"]] = true
			}
		}
		d, err := client.PromQuery(ctx, `sum by (gopherscope_denied_reason) (gopherscope_denied_total`+job+`)`)
		if err != nil {
			return false, err
		}
		for _, x := range d {
			if x.Value > 0 {
				reasons[x.Labels["gopherscope_denied_reason"]] = true
			}
		}
		c, err := client.PromQuery(ctx, `count by (gopherscope_finding_code) (gopherscope_findings_total`+job+`)`)
		if err != nil {
			return false, err
		}
		for _, x := range c {
			codes[x.Labels["gopherscope_finding_code"]] = true
		}
		return states["done"] && states["failed"] && len(reasons) == 3 && len(codes) == 22, nil
	})
	if err != nil {
		t.Fatalf("T9: sessões %v, recusas %v, códigos %d: %v", keys(states), keys(reasons), len(codes), err)
	}
	status, body, err := client.TempoSearch(ctx, `{ name = "gopherscope.collect" && span.gopherscope.step.skipped != nil }`)
	if err != nil || status != 200 || !strings.Contains(string(body), `"traceID"`) {
		t.Fatalf("T9: etapa pulada no Tempo: status %d, erro %v", status, err)
	}
}

// keys returns the keys of m, for the messages of the tests.
func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestBackendNames checks T10: each name of RFC-0017 §4.2 exists in the backend that stores it.
func TestBackendNames(t *testing.T) {
	skipWithoutStack(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	names, err := client.PromLabelValues(ctx, "__name__")
	if err != nil {
		t.Fatalf("T10 Prometheus: %v", err)
	}
	have := map[string]bool{}
	for _, n := range names {
		have[n] = true
	}
	for _, n := range []string{
		"gopherscope_sessions_total", "gopherscope_session_duration_seconds_bucket", "gopherscope_session_duration_seconds_sum",
		"gopherscope_session_duration_seconds_count", "gopherscope_findings_total", "gopherscope_denied_total",
		"gopherscope_finding_evidence_duration_seconds", "gopherscope_finding_evidence_size_bytes",
		"gopherscope_finding_evidence_count", "gopherscope_finding_evidence_ratio",
		"traces_span_metrics_duration_seconds_bucket", "traces_span_metrics_calls_total",
	} {
		if !have[n] {
			t.Errorf("T10 Prometheus: falta o nome %s", n)
		}
	}
	err = poll(ctx, func() (bool, error) {
		lines, err := client.LokiQuery(ctx, `{service_name="`+feedService+`"} | gopherscope_finding_code="cpu.hot_path"`)
		if err != nil || len(lines) == 0 {
			return false, err
		}
		m := lines[0].Metadata
		for _, k := range []string{"gopherscope_finding_code", "gopherscope_session_id", "trace_id", "span_id", "gopherscope_finding_exemplar_trace_id"} {
			if _, ok := m[k]; !ok {
				return false, fmt.Errorf("T10 Loki: falta o metadado %s em %v", k, m)
			}
		}
		return true, nil
	})
	if err != nil {
		t.Errorf("T10 Loki: %v", err)
	}
}

// TestExemplarLinksTrace checks T12: the exemplar of cpu.hot_path in Prometheus, the structured metadata of its log record and the Tempo
// trace all point to the trace of GET /x.
func TestExemplarLinksTrace(t *testing.T) {
	skipWithoutStack(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if feedTraceID == "" {
		t.Fatal("T12: o feed não registrou o trace de GET /x")
	}
	err := poll(ctx, func() (bool, error) {
		ex, err := client.PromExemplars(ctx, `gopherscope_findings_total{gopherscope_finding_code="cpu.hot_path"}`)
		if err != nil {
			return false, err
		}
		for _, e := range ex {
			if e.ExemplarLabels["trace_id"] == feedTraceID {
				return true, nil
			}
		}
		return false, nil
	})
	if err != nil {
		ex, _ := client.PromExemplars(ctx, `gopherscope_findings_total{gopherscope_finding_code="cpu.hot_path"}`)
		t.Fatalf("T12 Prometheus: sem exemplar com trace_id %s: %v; exemplares lidos: %+v", feedTraceID, err, ex)
	}
	err = poll(ctx, func() (bool, error) {
		lines, err := client.LokiQuery(ctx, `{service_name="`+feedService+`"} | gopherscope_finding_code="cpu.hot_path"`)
		if err != nil {
			return false, err
		}
		for _, l := range lines {
			if l.Metadata["gopherscope_finding_exemplar_trace_id"] == feedTraceID {
				return true, nil
			}
		}
		return false, nil
	})
	if err != nil {
		t.Fatalf("T12 Loki: sem registro com gopherscope_finding_exemplar_trace_id %s: %v", feedTraceID, err)
	}
	err = poll(ctx, func() (bool, error) {
		status, err := client.TempoTraceStatus(ctx, feedTraceID)
		return err == nil && status == 200, err
	})
	if err != nil {
		t.Fatalf("T12 Tempo: /api/traces/%s não respondeu 200: %v", feedTraceID, err)
	}
}
