// File labels.go holds NewTracerProvider, the wrapper that writes the pprof labels trace_id and span_id on the goroutine of a sampled span
// and restores the labels of that goroutine when the span ends (RFC-0014 §5 R8, R9). It is part B of the integration.

package otelscope

import (
	"bytes"
	"context"
	"runtime"
	"runtime/pprof"
	"strconv"
	"sync"

	"go.opentelemetry.io/otel/trace"
)

// labelConfig holds the choices of NewTracerProvider.
type labelConfig struct {
	allSpans bool
}

// LabelOption configures NewTracerProvider.
type LabelOption func(*labelConfig)

// WithAllSpans labels every sampled span, not only the local root (R9). By default a child span keeps the labels of its root, so the
// profile names the root trace; with WithAllSpans it names the innermost span.
func WithAllSpans() LabelOption {
	return func(c *labelConfig) { c.allSpans = true }
}

// NewTracerProvider returns a provider that wraps tp. Each sampled span it starts labels the goroutine that started it with trace_id and
// span_id, in lower-case hexadecimal, and its End restores the labels the goroutine had before (RFC-0014 §5 R8). By default only the local
// root of a trace is labelled (R9). Give the wrapper to otel.SetTracerProvider, or to the code that starts the spans: the CPU and goroutine
// samples then carry the identifiers, which the analysis reads as exemplars (RFC-0014 §5 R10).
//
// shortcut: the labels are restored from the context given to Start, not from the goroutine, because the runtime offers no way to read the
// current labels. It is exact when the goroutine sets its labels through a context, as this wrapper does; upgrade it if the runtime offers
// a reader.
func NewTracerProvider(tp trace.TracerProvider, opts ...LabelOption) trace.TracerProvider {
	var c labelConfig
	for _, opt := range opts {
		opt(&c)
	}
	return &tracerProvider{TracerProvider: tp, cfg: c}
}

// tracerProvider wraps a trace.TracerProvider so that its tracers label the spans.
type tracerProvider struct {
	trace.TracerProvider
	cfg labelConfig
}

// Tracer returns a tracer of the original provider whose spans are labelled as NewTracerProvider describes.
func (p *tracerProvider) Tracer(name string, opts ...trace.TracerOption) trace.Tracer {
	return &tracer{Tracer: p.TracerProvider.Tracer(name, opts...), cfg: p.cfg}
}

// tracer wraps a trace.Tracer; Start is the only method that changes.
type tracer struct {
	trace.Tracer
	cfg labelConfig
}

// Start starts the span on the original tracer. A sampled span that is a local root, or every sampled span with WithAllSpans, labels the
// goroutine with its trace_id and span_id. The span handed out is a *span, and the context it returns carries it.
func (t *tracer) Start(ctx context.Context, name string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	parent := trace.SpanContextFromContext(ctx)
	ctx2, sp := t.Tracer.Start(ctx, name, opts...)
	w := &span{Span: sp, prev: ctx}
	sc := sp.SpanContext()
	local := !parent.IsValid() || parent.IsRemote()
	if sc.IsSampled() && (t.cfg.allSpans || local) {
		w.labelled = true
		w.gid = goid()
		ctx2 = pprof.WithLabels(ctx2, pprof.Labels("trace_id", sc.TraceID().String(), "span_id", sc.SpanID().String()))
		pprof.SetGoroutineLabels(ctx2)
	}
	return trace.ContextWithSpan(ctx2, w), w
}

// span is the span that Start hands out. It embeds trace.Span alone: that interface already carries embedded.Span, and embedding both
// would make the unexported method ambiguous, so the wrapper would stop implementing trace.Span.
type span struct {
	trace.Span
	prev     context.Context // the context given to Start: the labels the goroutine had before the span
	gid      uint64          // the goroutine that started the span, when it labelled the goroutine
	labelled bool
	endOnce  sync.Once
}

// End restores the labels of the goroutine when the goroutine that calls End is the one that started the span, and the span labelled it.
// It then ends the original span. A second call does nothing: the labels are restored once and the original span ends once. An End from
// another goroutine does not change that goroutine's labels.
func (s *span) End(options ...trace.SpanEndOption) {
	s.endOnce.Do(func() {
		if s.labelled && goid() == s.gid {
			pprof.SetGoroutineLabels(s.prev)
		}
		s.Span.End(options...)
	})
}

// goid returns the identifier of the calling goroutine. shortcut: the runtime offers no goroutine id, so it is read from the first line of
// the stack, "goroutine N [". Upgrade it when the runtime offers one.
func goid() uint64 {
	var buf [64]byte
	return parseGoid(buf[:runtime.Stack(buf[:], false)])
}

// parseGoid reads N from a stack that starts with "goroutine N [", and returns 0 when the stack has another shape.
func parseGoid(stack []byte) uint64 {
	fields := bytes.Fields(stack)
	if len(fields) < 2 {
		return 0
	}
	id, _ := strconv.ParseUint(string(fields[1]), 10, 64)
	return id
}
