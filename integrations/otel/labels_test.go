// File labels_test.go tests the correlation labels of NewTracerProvider (RFC-0014 §5 R8, R9, §9 T5): the pprof labels trace_id and span_id
// on the goroutine of a sampled span, restored when the span ends. The labels of the goroutine are read from its profile in debug=1 text
// form, which prints the labels of a goroutine after its stack.

package otelscope

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"regexp"
	"runtime"
	"runtime/pprof"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// labelRE matches one label of the debug=1 text form: "key":"value".
var labelRE = regexp.MustCompile(`"([^"]*)":"([^"]*)"`)

// goroutineLabels returns the pprof labels of the goroutine that calls it. It takes the "# labels:" line of the block of the goroutine
// profile whose stack names the calling function, and returns an empty map when that block carries no labels.
func goroutineLabels(t *testing.T) map[string]string {
	t.Helper()
	pc, _, _, _ := runtime.Caller(1)
	name := runtime.FuncForPC(pc).Name()
	var buf bytes.Buffer
	if err := pprof.Lookup("goroutine").WriteTo(&buf, 1); err != nil {
		t.Fatalf("goroutine profile: %v", err)
	}
	for _, block := range strings.Split(buf.String(), "\n\n") {
		if !strings.Contains(block, name) {
			continue
		}
		out := map[string]string{}
		for _, line := range strings.Split(block, "\n") {
			if rest, ok := strings.CutPrefix(line, "# labels:"); ok {
				for _, m := range labelRE.FindAllStringSubmatch(rest, -1) {
					out[m[1]] = m[2]
				}
			}
		}
		return out
	}
	t.Fatalf("no goroutine of %s in the goroutine profile", name)
	return nil
}

// TestRootSpanLabeled (T5): a root span gives its goroutine the trace_id and span_id of the span, in lower-case hex, and the context
// returned by Start carries them too.
func TestRootSpanLabeled(t *testing.T) {
	h := newHarness(t)
	tp := NewTracerProvider(h.tp)
	ctx, span := tp.Tracer("t").Start(context.Background(), "req")
	sc := span.SpanContext()
	if v, ok := pprof.Label(ctx, "trace_id"); !ok || v != sc.TraceID().String() {
		t.Errorf("context trace_id = %q (present %v), want %s", v, ok, sc.TraceID())
	}
	if v, ok := pprof.Label(ctx, "span_id"); !ok || v != sc.SpanID().String() {
		t.Errorf("context span_id = %q (present %v), want %s", v, ok, sc.SpanID())
	}
	if got := goroutineLabels(t); got["trace_id"] != sc.TraceID().String() || got["span_id"] != sc.SpanID().String() {
		t.Errorf("goroutine labels = %v, want the trace and span of the span", got)
	}
	span.End()
}

// TestLabelsRestored (T5): a goroutine labelled tenant=x keeps tenant during the span, with trace_id and span_id added, and after End it
// has only tenant=x again.
func TestLabelsRestored(t *testing.T) {
	h := newHarness(t)
	tp := NewTracerProvider(h.tp)
	base := pprof.WithLabels(context.Background(), pprof.Labels("tenant", "x"))
	pprof.SetGoroutineLabels(base)
	_, span := tp.Tracer("t").Start(base, "req")
	during := goroutineLabels(t)
	if during["tenant"] != "x" || during["trace_id"] == "" || during["span_id"] == "" {
		t.Errorf("during the span, labels = %v; want tenant, trace_id and span_id", during)
	}
	span.End()
	if after := goroutineLabels(t); !reflect.DeepEqual(after, map[string]string{"tenant": "x"}) {
		t.Errorf("after End, labels = %v; want only tenant=x", after)
	}
}

// TestUnsampledNotLabeled (T5): a span that is not sampled writes no label, so no exemplar points to a trace the backend does not have.
func TestUnsampledNotLabeled(t *testing.T) {
	sdk := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.NeverSample()))
	tp := NewTracerProvider(sdk)
	ctx, span := tp.Tracer("t").Start(context.Background(), "req")
	defer span.End()
	if _, ok := pprof.Label(ctx, "trace_id"); ok {
		t.Error("an unsampled span put trace_id in the context")
	}
	if got := goroutineLabels(t); len(got) != 0 {
		t.Errorf("an unsampled span labelled the goroutine: %v", got)
	}
}

// TestChildNotLabeledByDefault (R9): without WithAllSpans, a local child span does not change the labels of its root.
func TestChildNotLabeledByDefault(t *testing.T) {
	h := newHarness(t)
	tp := NewTracerProvider(h.tp)
	rootCtx, root := tp.Tracer("t").Start(context.Background(), "req")
	childCtx, child := tp.Tracer("t").Start(rootCtx, "db")
	if v, _ := pprof.Label(childCtx, "span_id"); v != root.SpanContext().SpanID().String() {
		t.Errorf("child context span_id = %q, want the root's %s", v, root.SpanContext().SpanID())
	}
	if got := goroutineLabels(t); got["span_id"] != root.SpanContext().SpanID().String() {
		t.Errorf("goroutine span_id = %q, want the root's", got["span_id"])
	}
	child.End()
	if got := goroutineLabels(t); got["span_id"] != root.SpanContext().SpanID().String() {
		t.Errorf("after the child ended, span_id = %q, want the root's", got["span_id"])
	}
	root.End()
}

// TestRemoteParentIsRoot (R9): a context with a remote span context makes the span a local root, so it is labelled.
func TestRemoteParentIsRoot(t *testing.T) {
	h := newHarness(t)
	tp := NewTracerProvider(h.tp)
	remote := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		SpanID:     trace.SpanID{1, 2, 3, 4, 5, 6, 7, 8},
		TraceFlags: trace.FlagsSampled,
		Remote:     true,
	})
	ctx, span := tp.Tracer("t").Start(trace.ContextWithRemoteSpanContext(context.Background(), remote), "req")
	defer span.End()
	if v, ok := pprof.Label(ctx, "trace_id"); !ok || v != span.SpanContext().TraceID().String() {
		t.Errorf("trace_id = %q (present %v), want the span's; a remote parent must be a local root (R9)", v, ok)
	}
}

// TestWithAllSpans (T5): with WithAllSpans the child labels the goroutine with its own span_id, and End gives back the parent's.
func TestWithAllSpans(t *testing.T) {
	h := newHarness(t)
	tp := NewTracerProvider(h.tp, WithAllSpans())
	rootCtx, root := tp.Tracer("t").Start(context.Background(), "req")
	childCtx, child := tp.Tracer("t").Start(rootCtx, "db")
	if got := goroutineLabels(t); got["span_id"] != child.SpanContext().SpanID().String() {
		t.Errorf("with WithAllSpans, span_id = %q, want the child's", got["span_id"])
	}
	if v, _ := pprof.Label(childCtx, "span_id"); v != child.SpanContext().SpanID().String() {
		t.Errorf("child context span_id = %q, want the child's", v)
	}
	child.End()
	if got := goroutineLabels(t); got["span_id"] != root.SpanContext().SpanID().String() {
		t.Errorf("after the child ended, span_id = %q, want the root's", got["span_id"])
	}
	root.End()
}

// TestEndTwice: a second End does not panic and does not restore the labels again.
func TestEndTwice(t *testing.T) {
	h := newHarness(t)
	tp := NewTracerProvider(h.tp)
	base := pprof.WithLabels(context.Background(), pprof.Labels("tenant", "x"))
	pprof.SetGoroutineLabels(base)
	_, span := tp.Tracer("t").Start(base, "req")
	span.End()
	span.End()
	if after := goroutineLabels(t); !reflect.DeepEqual(after, map[string]string{"tenant": "x"}) {
		t.Errorf("after two Ends, labels = %v; want only tenant=x", after)
	}
}

// TestEndOtherGoroutine: End called from another goroutine does not change the labels of that goroutine. The restoration applies only
// when End runs in the goroutine that started the span (documented in span.End).
func TestEndOtherGoroutine(t *testing.T) {
	h := newHarness(t)
	tp := NewTracerProvider(h.tp)
	base := pprof.WithLabels(context.Background(), pprof.Labels("tenant", "x"))
	pprof.SetGoroutineLabels(base)
	_, span := tp.Tracer("t").Start(base, "req")
	done := make(chan [2]map[string]string)
	go func() {
		before := goroutineLabels(t)
		span.End()
		done <- [2]map[string]string{before, goroutineLabels(t)}
	}()
	res := <-done
	if !reflect.DeepEqual(res[0], res[1]) {
		t.Errorf("End from another goroutine changed its labels: before %v, after %v", res[0], res[1])
	}
}

// TestWrapperImplementsSpan: the span handed out satisfies trace.Span and passes the calls to the original span.
func TestWrapperImplementsSpan(t *testing.T) {
	var _ trace.Span = (*span)(nil)
	h := newHarness(t)
	tp := NewTracerProvider(h.tp)
	_, s := tp.Tracer("t").Start(context.Background(), "req")
	s.SetAttributes(attribute.String("k", "v"))
	s.RecordError(errors.New("boom"))
	s.SetStatus(codes.Error, "bad")
	s.End()
	ended := h.spans.Ended()
	if len(ended) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(ended))
	}
	if v, ok := attrOf(ended[0], "k"); !ok || v.AsString() != "v" {
		t.Errorf("attribute k = %q (present %v), want v", v.AsString(), ok)
	}
	if ended[0].Status().Code != codes.Error || len(ended[0].Events()) == 0 {
		t.Errorf("status %v and events %d; want Error and the recorded error", ended[0].Status().Code, len(ended[0].Events()))
	}
}

// TestTracerProviderPassthrough: Tracer passes the name and the options to the original provider, and the wrapper satisfies
// trace.TracerProvider.
func TestTracerProviderPassthrough(t *testing.T) {
	h := newHarness(t)
	tr := NewTracerProvider(h.tp).Tracer("passthrough", trace.WithInstrumentationVersion("1.2"))
	_, s := tr.Start(context.Background(), "x")
	s.End()
	scope := h.spans.Ended()[0].InstrumentationScope()
	if scope.Name != "passthrough" || scope.Version != "1.2" {
		t.Errorf("scope = %s %s, want passthrough 1.2", scope.Name, scope.Version)
	}
}
