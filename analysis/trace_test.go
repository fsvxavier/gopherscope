// File trace_test.go checks Bundle.Trace, Bundle.TraceErr and Bundle.HasKind over the recorded traces of tracex (RFC-0008 §4.1, §5 R5):
// a session without a trace, a whole trace, a damaged one, a truncated one and a trace skipped at capture.

package analysis

import (
	"errors"
	"os"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tracex"
)

// traceFile reads a recorded trace of the tracex fixtures, written by make record.
func traceFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("../tracex/testdata/go1.27/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestTraceNone: a session without a trace has no summary, no error and no kind.
func TestTraceNone(t *testing.T) {
	a, _ := heapPair(t)
	b, err := Load([]Input{{Kind: report.KindHeap, Data: a}}, Meta{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if b.Trace() != nil || b.TraceErr() != nil || b.HasKind(report.KindTrace) {
		t.Errorf("no trace: Trace=%v TraceErr=%v HasKind=%v", b.Trace(), b.TraceErr(), b.HasKind(report.KindTrace))
	}
}

// TestTraceReadOnce: a whole trace is summarized, the summary is the same on each call, and the trace is not a View or a warning.
func TestTraceReadOnce(t *testing.T) {
	b, err := Load([]Input{{Kind: report.KindTrace, Data: traceFile(t, "hotpath.trace")}}, Meta{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := b.Trace()
	if s == nil || s.Duration <= 0 || s.Partial {
		t.Fatalf("Trace() = %+v; want a whole summary", s)
	}
	if b.Trace() != s || b.TraceErr() != nil || !b.HasKind(report.KindTrace) {
		t.Errorf("second read changed the summary or the kind")
	}
	if _, ok := b.View(report.KindTrace); ok {
		t.Errorf("trace became a View; it must stay out of the pprof kinds")
	}
	for _, w := range b.Warnings() {
		t.Errorf("warning for a valid trace: %s", w)
	}
}

// TestTraceGarbage: bytes that are not a trace give ErrUnsupported, no summary and no kind.
func TestTraceGarbage(t *testing.T) {
	b, err := Load([]Input{{Kind: report.KindTrace, Data: traceFile(t, "garbage.trace")}}, Meta{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if b.Trace() != nil || !errors.Is(b.TraceErr(), tracex.ErrUnsupported) || b.HasKind(report.KindTrace) {
		t.Errorf("garbage: Trace=%v TraceErr=%v HasKind=%v", b.Trace(), b.TraceErr(), b.HasKind(report.KindTrace))
	}
}

// TestTraceTruncated: a damaged end gives ErrTruncated with the partial summary, and the kind is present (R5: a warning, not a failure).
func TestTraceTruncated(t *testing.T) {
	b, err := Load([]Input{{Kind: report.KindTrace, Data: traceFile(t, "truncated.trace")}}, Meta{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := b.Trace()
	if s == nil || !s.Partial || !errors.Is(b.TraceErr(), tracex.ErrTruncated) || !b.HasKind(report.KindTrace) {
		t.Errorf("truncated: Trace=%v TraceErr=%v HasKind=%v", s, b.TraceErr(), b.HasKind(report.KindTrace))
	}
}

// TestTraceSkipped: a trace skipped at capture has no bytes; its reason stays in Skipped.
func TestTraceSkipped(t *testing.T) {
	b, err := Load([]Input{{Kind: report.KindTrace, Skipped: "flight recorder not enabled"}}, Meta{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if b.Trace() != nil || b.HasKind(report.KindTrace) || b.Skipped()[report.KindTrace] != "flight recorder not enabled" {
		t.Errorf("skipped: Trace=%v Skipped=%v", b.Trace(), b.Skipped())
	}
}
