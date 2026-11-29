// File takenat_test.go checks the order of the portraits of one kind when an Input gives no TakenAt: the TimeNanos of the
// profile orders them, and an explicit TakenAt always prevails (RFC-0003 §5 R8, BE-F3-008 decision of the orchestrator).

package analysis_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/google/pprof/profile"
)

// heapAt encodes a heap profile whose only stack is main.leak, with value bytes in both values, and whose TimeNanos is at.
func heapAt(t *testing.T, at time.Time, value int64) []byte {
	t.Helper()
	fn := &profile.Function{ID: 1, Name: "main.leak", Filename: "main.go"}
	loc := &profile.Location{ID: 1, Line: []profile.Line{{Function: fn, Line: 10}}}
	p := &profile.Profile{
		SampleType: []*profile.ValueType{{Type: "alloc_space", Unit: "bytes"}, {Type: "inuse_space", Unit: "bytes"}},
		Function:   []*profile.Function{fn},
		Location:   []*profile.Location{loc},
		Sample:     []*profile.Sample{{Location: []*profile.Location{loc}, Value: []int64{value, value}}},
		TimeNanos:  at.UnixNano(),
	}
	var buf bytes.Buffer
	if err := p.Write(&buf); err != nil {
		t.Fatalf("encode: %v", err)
	}
	return buf.Bytes()
}

// deltaInuse loads the inputs and returns the inuse_space total of their delta (newest minus oldest).
func deltaInuse(t *testing.T, in ...analysis.Input) int64 {
	t.Helper()
	b, err := analysis.Load(in, analysis.Meta{Uptime: time.Hour}, analysis.Options{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	d, ok := b.Delta(report.KindHeap)
	if !ok {
		t.Fatalf("Delta(heap): no delta; warnings %v", b.Warnings())
	}
	total, err := d.Total("inuse_space")
	if err != nil {
		t.Fatalf("Total: %v", err)
	}
	return total
}

// TestTakenAtZeroOrdersByTimeNanos: with no TakenAt, the input given first is the later profile; the TimeNanos puts it last,
// so the delta is later minus earlier, positive.
func TestTakenAtZeroOrdersByTimeNanos(t *testing.T) {
	t0 := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	late := analysis.Input{Kind: report.KindHeap, Name: "late", Data: heapAt(t, t0.Add(time.Minute), 300)}
	early := analysis.Input{Kind: report.KindHeap, Name: "early", Data: heapAt(t, t0, 100)}
	if got := deltaInuse(t, late, early); got != 200 {
		t.Fatalf("delta inuse_space = %d, want 200 (ordered by TimeNanos)", got)
	}
}

// TestExplicitTakenAtPrevails: the TakenAt given by the caller decides the order even when TimeNanos says otherwise.
func TestExplicitTakenAtPrevails(t *testing.T) {
	t0 := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	a := analysis.Input{Kind: report.KindHeap, Name: "a", Data: heapAt(t, t0, 100), TakenAt: t0.Add(2 * time.Minute)}
	b := analysis.Input{Kind: report.KindHeap, Name: "b", Data: heapAt(t, t0.Add(time.Minute), 300), TakenAt: t0}
	if got := deltaInuse(t, a, b); got != -200 {
		t.Fatalf("delta inuse_space = %d, want -200 (ordered by the explicit TakenAt)", got)
	}
}
