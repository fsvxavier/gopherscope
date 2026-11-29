// File otel_benchmark_test.go measures the cost of a span with and without the label wrapper of NewTracerProvider (RFC-0014 §5 R8; PRJ-09
// §2 and §5, the cost that PRJ-09 §5 marked [não verificado]). Both loops use the same SDK provider with AlwaysSample and no span
// processor, so the difference is the labels, not the export. A root span starts from a background context, so every span is labelled (R9).

package otelscope

import (
	"context"
	"runtime/pprof"
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// benchSpan starts and ends a root span in a loop on tracer, after one span that must carry the trace_id label, so a loop that labels
// nothing fails instead of reporting a fast number.
func benchSpan(b *testing.B, tracer trace.Tracer, wantLabel bool) {
	b.Helper()
	ctx, sp := tracer.Start(context.Background(), "check")
	if _, ok := pprof.Label(ctx, "trace_id"); ok != wantLabel {
		b.Fatalf("trace_id label = %v, want %v", ok, wantLabel)
	}
	sp.End()
	b.ReportAllocs()
	for b.Loop() {
		_, sp := tracer.Start(context.Background(), "op")
		sp.End()
	}
}

// BenchmarkSpanPlain starts and ends a sampled root span on the SDK provider alone.
func BenchmarkSpanPlain(b *testing.B) {
	tp := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample()))
	b.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	benchSpan(b, tp.Tracer("bench"), false)
}

// BenchmarkSpanLabeled starts and ends a sampled root span on the provider of NewTracerProvider, which writes the trace_id and span_id labels.
func BenchmarkSpanLabeled(b *testing.B) {
	sdk := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample()))
	b.Cleanup(func() { _ = sdk.Shutdown(context.Background()) })
	benchSpan(b, NewTracerProvider(sdk).Tracer("bench"), true)
}
