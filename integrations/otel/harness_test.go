// File harness_test.go holds the in-memory SDK providers that the tests of this package use. The SDK is imported only by _test.go
// files and by examples/otel (ADR-0016), so the module itself depends on the API alone.

package otelscope

import (
	"context"
	"sync"
	"testing"

	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// memLogs keeps a copy of every log record the SDK exports, in order.
type memLogs struct {
	mu   sync.Mutex
	recs []sdklog.Record
}

// Export appends a copy of each record: the SDK reuses the memory of a record once Export returns.
func (m *memLogs) Export(_ context.Context, recs []sdklog.Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range recs {
		m.recs = append(m.recs, recs[i].Clone())
	}
	return nil
}

// Shutdown does nothing: the records stay in memory until the test ends.
func (m *memLogs) Shutdown(context.Context) error { return nil }

// ForceFlush does nothing: the simple processor exports each record when it is emitted.
func (m *memLogs) ForceFlush(context.Context) error { return nil }

// records returns a copy of the exported records.
func (m *memLogs) records() []sdklog.Record {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]sdklog.Record(nil), m.recs...)
}

// harness holds one in-memory provider per signal.
type harness struct {
	spans  *tracetest.SpanRecorder
	tp     *sdktrace.TracerProvider
	reader *sdkmetric.ManualReader
	mp     *sdkmetric.MeterProvider
	logs   *memLogs
	lp     *sdklog.LoggerProvider
}

// newHarness builds the three providers and shuts them down when the test ends.
func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{spans: tracetest.NewSpanRecorder(), reader: sdkmetric.NewManualReader(), logs: &memLogs{}}
	h.tp = sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(h.spans))
	h.mp = sdkmetric.NewMeterProvider(sdkmetric.WithReader(h.reader))
	h.lp = sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewSimpleProcessor(h.logs)))
	t.Cleanup(func() {
		ctx := context.Background()
		_ = h.tp.Shutdown(ctx)
		_ = h.mp.Shutdown(ctx)
		_ = h.lp.Shutdown(ctx)
	})
	return h
}

// options returns the options that give an observer the providers of h, followed by extra.
func (h *harness) options(extra ...Option) []Option {
	return append([]Option{WithTracerProvider(h.tp), WithMeterProvider(h.mp), WithLoggerProvider(h.lp)}, extra...)
}

// metrics collects the metrics of the meter provider and returns them by name.
func (h *harness) metrics(t *testing.T) map[string]metricdata.Metrics {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := h.reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("Collect: %v", err)
	}
	out := map[string]metricdata.Metrics{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			out[m.Name] = m
		}
	}
	return out
}

// endedNamed returns the ended spans with the given name.
func (h *harness) endedNamed(name string) []sdktrace.ReadOnlySpan {
	var out []sdktrace.ReadOnlySpan
	for _, s := range h.spans.Ended() {
		if s.Name() == name {
			out = append(out, s)
		}
	}
	return out
}
