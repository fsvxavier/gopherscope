// File gc_test.go checks rt.gc_latency (RFC-0008 §5 R1) on synthetic summaries: a firing, the mark-assist branch, a quiet trace, the
// exact thresholds, the location with and without the allocs profile, and a trace read in part.

package rt

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tracex"
)

// gcSummary is a summary of duration d with one collection cycle of length cycle and assists of length assist.
func gcSummary(d, cycle, assist time.Duration) *tracex.Summary {
	s := &tracex.Summary{Duration: d, Procs: 4}
	if cycle > 0 {
		s.GCRanges = append(s.GCRanges, tracex.Range{Name: "GC concurrent mark phase", Start: 0, End: cycle})
	}
	if assist > 0 {
		s.GCRanges = append(s.GCRanges, tracex.Range{Name: "GC mark assist", Start: 0, End: assist, Assist: true})
	}
	return s
}

// findEvidence returns the value of the evidence named metric, and whether it is there.
func findEvidence(f report.Finding, metric string) (report.Evidence, bool) {
	for _, e := range f.Evidence {
		if e.Metric == metric {
			return e, true
		}
	}
	return report.Evidence{}, false
}

// TestGCDispara: 1.5 s of cycles in 10 s is a share of 0.15, above 0.10. The finding is medium, its first evidence is the share, and
// without allocs it has no location and a low confidence with the note that asks for allocs.
func TestGCDispara(t *testing.T) {
	fs := gcFindings(gcSummary(10*time.Second, 1500*time.Millisecond, 0), nil, detector.DefaultThresholds())
	if len(fs) != 1 {
		t.Fatalf("findings = %d, want 1", len(fs))
	}
	f := fs[0]
	if f.Code != "rt.gc_latency" || f.Severity != report.SeverityMedium || f.Profile != "trace" {
		t.Errorf("finding = %+v; want rt.gc_latency, medium, trace", f)
	}
	if f.Evidence[0].Metric != "gc_time_share" || f.Evidence[0].Value != 0.15 || f.Evidence[0].Threshold != 0.10 {
		t.Errorf("first evidence = %+v; want gc_time_share 0.15 over 0.10", f.Evidence[0])
	}
	if f.Confidence != report.ConfidenceLow || f.Location != (report.Location{}) || f.Evidence[0].Note == "" {
		t.Errorf("without allocs: confidence %s, location %+v, note %q; want low, no location and the note", f.Confidence, f.Location, f.Evidence[0].Note)
	}
}

// TestGCNoSiteAttribution: without an allocs profile the problem has no site. The attribution is user with no location, the exception
// of RFC-0008 §10.1 that DER-02 §3 records, because the problem belongs to the process.
func TestGCNoSiteAttribution(t *testing.T) {
	fs := gcFindings(gcSummary(10*time.Second, 1500*time.Millisecond, 0), nil, detector.DefaultThresholds())
	if len(fs) != 1 || fs[0].Attribution != report.AttributionUser || fs[0].Location != (report.Location{}) {
		t.Errorf("without allocs: %+v; want attribution user and no location", fs)
	}
}

// TestGCAssist: 0.5 s of cycles (5%) and 0.8 s of assists (8%) fire by rt.gc_assist_share alone.
func TestGCAssist(t *testing.T) {
	fs := gcFindings(gcSummary(10*time.Second, 500*time.Millisecond, 800*time.Millisecond), nil, detector.DefaultThresholds())
	if len(fs) != 1 {
		t.Fatalf("findings = %d, want 1 by the assist share", len(fs))
	}
	if e, ok := findEvidence(fs[0], "gc_assist_share"); !ok || e.Value != 0.08 {
		t.Errorf("gc_assist_share = %+v; want 0.08", e)
	}
}

// TestGCNaoDispara: 0.5 s of cycles and 0.2 s of assists are below both thresholds.
func TestGCNaoDispara(t *testing.T) {
	if fs := gcFindings(gcSummary(10*time.Second, 500*time.Millisecond, 200*time.Millisecond), nil, detector.DefaultThresholds()); len(fs) != 0 {
		t.Errorf("findings = %v; want none", fs)
	}
}

// TestGCThresholdExact: a share of exactly 0.10 does not fire; 0.1001 does (the comparison is strict).
func TestGCThresholdExact(t *testing.T) {
	th := detector.DefaultThresholds()
	if fs := gcFindings(gcSummary(10*time.Second, time.Second, 0), nil, th); len(fs) != 0 {
		t.Errorf("share 0.10: findings = %d; want none", len(fs))
	}
	if fs := gcFindings(gcSummary(10*time.Second, 1001*time.Millisecond, 0), nil, th); len(fs) != 1 {
		t.Errorf("share 0.1001: findings = %d; want 1", len(fs))
	}
}

// TestGCPartialNote: a trace read in part keeps the finding with the note that says so (RFC-0008 §5 R4).
func TestGCPartialNote(t *testing.T) {
	s := gcSummary(10*time.Second, 2*time.Second, 0)
	s.Partial, s.Warning = true, "trace read stopped at trace.max_trace_bytes (1 bytes)"
	fs := gcFindings(s, nil, detector.DefaultThresholds())
	if len(fs) != 1 || fs[0].Evidence[0].Note == "" {
		t.Fatalf("partial: findings = %+v; want one with the note", fs)
	}
}

// TestGCNoTrace: a session without a trace gives no findings and no error (the missing kind is judged by Run).
func TestGCNoTrace(t *testing.T) {
	b, err := analysis.Load(nil, analysis.Meta{}, analysis.Options{})
	if err != nil {
		t.Fatal(err)
	}
	fs, err := gcLatency{}.Detect(context.Background(), b, detector.DefaultThresholds())
	if fs != nil || err != nil {
		t.Errorf("Detect without trace = %v, %v; want nil, nil", fs, err)
	}
}

// TestGCRangeNames: the stop-the-world pauses of the collector count with the mark phases, and a sweep does not (RFC-0008 §10.1).
func TestGCRangeNames(t *testing.T) {
	s := &tracex.Summary{Duration: 10 * time.Second, GCRanges: []tracex.Range{
		{Name: "stop-the-world (GC mark termination)", Start: 0, End: 600 * time.Millisecond},
		{Name: "GC incremental sweep", Start: 0, End: 5 * time.Second},
		{Name: "GC concurrent mark phase", Start: 0, End: 500 * time.Millisecond},
	}}
	cycle, assist := gcTime(s)
	if cycle != 1100*time.Millisecond || assist != 0 {
		t.Errorf("gcTime = %v, %v; want 1.1 s of cycles and no assist", cycle, assist)
	}
}

// TestGCLocation: with the allocs profile of the session, the location is its largest user site. The profile is the test binary's own
// heap profile, taken with every allocation sampled.
func TestGCLocation(t *testing.T) {
	var buf bytes.Buffer
	prev := runtime.MemProfileRate
	runtime.MemProfileRate = 1
	sink := make([][]byte, 0, 1<<10)
	for i := 0; i < 1<<10; i++ {
		sink = append(sink, make([]byte, 4096))
	}
	runtime.MemProfileRate = prev
	if err := pprof.Lookup("allocs").WriteTo(&buf, 0); err != nil {
		t.Fatal(err)
	}
	runtime.KeepAlive(sink)
	view := func(mainModule string) *analysis.ProfileView {
		b, err := analysis.Load([]analysis.Input{{Kind: report.KindAllocs, Name: "allocs", Data: buf.Bytes()}}, analysis.Meta{},
			analysis.Options{MainModule: mainModule})
		if err != nil {
			t.Fatal(err)
		}
		v, ok := b.View(report.KindAllocs)
		if !ok {
			t.Fatal("no allocs view")
		}
		return v
	}
	s := gcSummary(10*time.Second, 2*time.Second, 0)

	fs := gcFindings(s, view("github.com/fsvxavier/gopherscope"), detector.DefaultThresholds())
	if len(fs) != 1 || fs[0].Confidence != report.ConfidenceMedium || !strings.Contains(fs[0].Location.Function, "TestGCLocation") {
		t.Fatalf("with allocs: %+v; want medium, located in TestGCLocation", fs)
	}
}

// TestGCDetectWithAllocs: Detect reads the allocs profile of the bundle when there is one, so a recorded trace of the gcheavy sample with
// the allocs profile of this test gives the location of its largest user site.
func TestGCDetectWithAllocs(t *testing.T) {
	var buf bytes.Buffer
	if err := pprof.Lookup("allocs").WriteTo(&buf, 0); err != nil {
		t.Fatal(err)
	}
	trace, err := os.ReadFile(filepath.Join("testdata", "recorded", "go1.27", "gcheavy.trace"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := analysis.Load([]analysis.Input{
		{Kind: report.KindTrace, Name: "trace", Data: trace},
		{Kind: report.KindAllocs, Name: "allocs", Data: buf.Bytes()},
	}, analysis.Meta{}, analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatal(err)
	}
	fs, err := gcLatency{}.Detect(context.Background(), b, detector.DefaultThresholds())
	if err != nil || len(fs) != 1 {
		t.Fatalf("Detect = %v, %v; want one finding", fs, err)
	}
	if fs[0].Location == (report.Location{}) || fs[0].Confidence != report.ConfidenceMedium {
		t.Errorf("finding = %+v; want a location and medium confidence", fs[0])
	}
}

// TestGCNoValue: a profile without alloc_space gives no location, and a zero-length trace gives no finding.
func TestGCNoValue(t *testing.T) {
	var buf bytes.Buffer
	if err := pprof.Lookup("goroutine").WriteTo(&buf, 0); err != nil {
		t.Fatal(err)
	}
	b, err := analysis.Load([]analysis.Input{{Kind: report.KindAllocs, Name: "allocs", Data: buf.Bytes()}}, analysis.Meta{}, analysis.Options{})
	if err != nil {
		t.Fatal(err)
	}
	v, _ := b.View(report.KindAllocs)
	if loc, ok := topAllocSite(v); ok || loc != (report.Location{}) {
		t.Errorf("topAllocSite without alloc_space = %+v, %v; want none", loc, ok)
	}
	if fs := gcFindings(&tracex.Summary{}, nil, detector.DefaultThresholds()); fs != nil {
		t.Errorf("zero duration: findings = %v; want none", fs)
	}
}
