//go:build integration

// File labels_integration_test.go runs the hotpath cobaia live with two routes, each a root span of NewTracerProvider, and checks that the
// cpu.hot_path finding lists the trace of the heavy route first (RFC-0014 §5 R10, R13, §9 T6; PRJ-08 §3). It runs with -tags=integration,
// as the exemplar test of the root module does.

package otelscope

import (
	"context"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel/trace"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/internal/testprog/hotpath"
	"github.com/fsvxavier/gopherscope/report"
)

// routeTraces maps each route of the program to the trace id of its root span. Run writes it and the test reads it.
var routeTraces sync.Map

// integrationSDK is the in-memory provider that the spans of the program go to. The test sets it before it collects the profile.
var integrationSDK *harness

// init registers the program: two routes, heavy with 4 goroutines and light with 1, each under a root span, so the samples of the heavy
// route carry its trace_id four times as often as the light one.
func init() {
	testprog.Register(testprog.Program{
		Name: "otelscope-routes",
		Run: func(ctx context.Context) {
			tp := NewTracerProvider(integrationSDK.tp)
			var wg sync.WaitGroup
			var spans []trace.Span
			for _, route := range []struct {
				name    string
				workers int
			}{{"heavy", 4}, {"light", 1}} {
				rctx, span := tp.Tracer("routes").Start(ctx, route.name)
				spans = append(spans, span)
				routeTraces.Store(route.name, span.SpanContext().TraceID().String())
				wg.Add(1)
				go func(c context.Context, name string, n int) {
					defer wg.Done()
					// RunLabeled keeps the trace_id that the span put in c, and adds route=<name>: its loop has the depth cpu.hot_path needs.
					hotpath.RunLabeled(c, "route", name, n)
				}(rctx, route.name, route.workers)
			}
			wg.Wait()
			for _, s := range spans {
				s.End()
			}
		},
		Source: "integrations/otel/labels_integration_test.go",
	})
}

// TestEndToEndExemplar (T6): the cpu.hot_path finding lists the trace of the heavy route first, with its trace_id. The threshold is the one
// of the root's live tests (ADR-0013): a 2 s window is too short for the default minimum CPU time under -race.
//
// shortcut: the test calls Scope.Analyze on a captured profile, not a cpu-high session, so the observer receives no event here; the session
// events are covered by observer_test.go.
func TestEndToEndExemplar(t *testing.T) {
	integrationSDK = newHarness(t)
	s, err := gopherscope.New(
		gopherscope.WithThresholds(detector.Thresholds{"cpu.min_cpu_total": 5e7}),
		gopherscope.WithUserPackages("github.com/fsvxavier/gopherscope/internal/testprog"),
		gopherscope.WithObserver(Observer(WithTracerProvider(integrationSDK.tp), WithMeterProvider(integrationSDK.mp),
			WithLoggerProvider(integrationSDK.lp))),
	)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := testprog.Get("otelscope-routes")
	if !ok {
		t.Fatal("program otelscope-routes is not registered")
	}
	inputs := testprog.Collect(t, p, false, testprog.Capture{Kinds: []report.Kind{report.KindCPU}, Window: 2 * time.Second})
	r, err := s.Analyze(context.Background(), inputs)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	heavy, _ := routeTraces.Load("heavy")
	for _, f := range r.Findings {
		if f.Code != "cpu.hot_path" {
			continue
		}
		if len(f.Exemplars) == 0 {
			t.Fatalf("cpu.hot_path has no exemplars: %+v", f)
		}
		if first := f.Exemplars[0]; first.Label != "trace_id" || first.Value != heavy {
			t.Fatalf("Exemplars[0] = %+v, want trace_id=%v (the heavy route); all = %+v", first, heavy, f.Exemplars)
		}
		return
	}
	t.Fatal("no cpu.hot_path finding in the analysis of the cobaia")
}
