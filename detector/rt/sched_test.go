// File sched_test.go checks rt.sched_latency (RFC-0008 §5 R2) on synthetic summaries: a firing, a quiet histogram, the exact threshold,
// too few samples, and the location from the longest wait with a user frame.

package rt

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tracex"
)

// hist builds a histogram with the bounds of tracex (1 µs to 10 s by decades) and counts per bucket: counts[i] is the number of samples
// up to bounds[i], the last one above the last bound (tracex.Histogram). It is used only by these tests.
func hist(counts ...int64) tracex.Histogram {
	bounds := []time.Duration{time.Microsecond, 10 * time.Microsecond, 100 * time.Microsecond, time.Millisecond, 10 * time.Millisecond,
		100 * time.Millisecond, time.Second, 10 * time.Second}
	h := tracex.Histogram{Buckets: bounds, Counts: make([]int64, len(bounds)+1), Max: 40 * time.Millisecond}
	copy(h.Counts, counts)
	for _, c := range counts {
		h.N += c
	}
	return h
}

// schedSummary is a summary of 10 s over 4 processors with the histogram h of the waits for a processor.
func schedSummary(h tracex.Histogram) *tracex.Summary {
	return &tracex.Summary{Duration: 10 * time.Second, Procs: 4, RunnableWait: h}
}

// TestSchedDispara: 100 waits, 2 of them above 10 ms: the p99 is the bucket of 100 ms, above the 10 ms threshold. The finding carries the
// p99, p50, maximum and GOMAXPROCS as evidence, and it is medium.
func TestSchedDispara(t *testing.T) {
	h := hist(0, 0, 0, 0, 90, 9, 1)
	fs, err := schedFindings(schedSummary(h), func(string) bool { return false }, detector.DefaultThresholds())
	if err != nil || len(fs) != 1 {
		t.Fatalf("schedFindings = %v, %v; want one finding", fs, err)
	}
	f := fs[0]
	want := []string{"runnable_wait_p99", "runnable_wait_p50", "runnable_wait_max", "gomaxprocs"}
	if len(f.Evidence) != len(want) || f.Severity != report.SeverityMedium {
		t.Fatalf("finding = %+v; want evidence %v and medium", f, want)
	}
	for i, m := range want {
		if f.Evidence[i].Metric != m {
			t.Errorf("evidence[%d] = %s; want %s", i, f.Evidence[i].Metric, m)
		}
	}
	if f.Evidence[0].Value != float64(100*time.Millisecond) || f.Evidence[3].Value != 4 {
		t.Errorf("p99 = %v, gomaxprocs = %v; want 100 ms and 4", f.Evidence[0].Value, f.Evidence[3].Value)
	}
}

// TestSchedNaoDispara: every wait is up to 1 ms, so the p99 is at most 1 ms.
func TestSchedNaoDispara(t *testing.T) {
	fs, err := schedFindings(schedSummary(hist(0, 0, 0, 100)), func(string) bool { return false }, detector.DefaultThresholds())
	if err != nil || len(fs) != 0 {
		t.Errorf("schedFindings = %v, %v; want none", fs, err)
	}
}

// TestSchedThresholdExact: a p99 of exactly 10 ms (the bucket that ends at 10 ms) does not fire, because the comparison is strict.
func TestSchedThresholdExact(t *testing.T) {
	fs, err := schedFindings(schedSummary(hist(0, 0, 0, 0, 100)), func(string) bool { return false }, detector.DefaultThresholds())
	if err != nil || len(fs) != 0 {
		t.Errorf("p99 == 10 ms: schedFindings = %v, %v; want none", fs, err)
	}
}

// TestSchedFewSamples: with fewer waits than rt.sched_min_samples the rule is not evaluated, and the reason says so.
func TestSchedFewSamples(t *testing.T) {
	_, err := schedFindings(schedSummary(hist(0, 0, 0, 0, 0, 0, 0, 0)), func(string) bool { return false }, detector.DefaultThresholds())
	if !errors.Is(err, detector.ErrNotEvaluable) {
		t.Errorf("err = %v; want ErrNotEvaluable", err)
	}
	h := hist(0, 0, 0, 0, 0, 0, 0)
	h.Counts[6] = 99
	h.N = 99
	h.Max = 40 * time.Millisecond
	if _, err := schedFindings(schedSummary(h), func(string) bool { return false }, detector.DefaultThresholds()); !errors.Is(err, detector.ErrNotEvaluable) {
		t.Errorf("99 samples: err = %v; want ErrNotEvaluable", err)
	}
}

// TestSchedLocation: the location is the user frame of the longest wait that has one; the attribution is nearest.
func TestSchedLocation(t *testing.T) {
	s := schedSummary(hist(0, 0, 0, 0, 0, 100, 0))
	s.RunnableWait.Counts[4] = 0
	s.RunnableWait.Counts[5] = 100
	s.TopWaits = []tracex.Wait{
		{Reason: "sleep", Total: 5 * time.Second, Stack: []tracex.Frame{{Function: "example.com/app/a.F", File: "a.go", Line: 3}}},
		{Reason: "sync", Total: 2 * time.Second, Stack: []tracex.Frame{{Function: "runtime.gopark", File: "p.go", Line: 1},
			{Function: "example.com/app/b.G", File: "b.go", Line: 9}}},
	}
	user := func(fn string) bool { return len(fn) > 0 && fn[:len("example.com/app/")] == "example.com/app/" }
	fs, err := schedFindings(s, user, detector.DefaultThresholds())
	if err != nil || len(fs) != 1 {
		t.Fatalf("schedFindings = %v, %v; want one finding", fs, err)
	}
	if fs[0].Location.Function != "example.com/app/a.F" || fs[0].Attribution != report.AttributionNearest {
		t.Errorf("location = %+v, attribution %s; want a.F, nearest", fs[0].Location, fs[0].Attribution)
	}
	if fs[0].Confidence != report.ConfidenceLow || !strings.Contains(fs[0].Evidence[0].Note, "approximate") {
		t.Errorf("proxy location: confidence %s, note %q; want low, with the note that the location is approximate", fs[0].Confidence, fs[0].Evidence[0].Note)
	}
}

// TestSchedNoUserWait: when no wait has a user frame, the location is absent and the attribution is user, the exception of
// RFC-0008 §10.1 (the problem belongs to the process); a session without a trace gives no finding.
func TestSchedNoUserWait(t *testing.T) {
	s := schedSummary(hist(0, 0, 0, 0, 0, 100, 0))
	s.TopWaits = []tracex.Wait{{Reason: "sleep", Total: time.Second, Stack: []tracex.Frame{{Function: "time.Sleep", File: "t.go", Line: 1}}}}
	fs, err := schedFindings(s, func(string) bool { return false }, detector.DefaultThresholds())
	if err != nil || len(fs) != 1 || fs[0].Location != (report.Location{}) {
		t.Fatalf("no user wait: %+v, %v; want one finding without location", fs, err)
	}
	if fs[0].Attribution != report.AttributionUser || fs[0].Confidence != report.ConfidenceMedium {
		t.Errorf("no user wait: attribution %s, confidence %s; want user and medium", fs[0].Attribution, fs[0].Confidence)
	}
	if fs, err := (schedLatency{}).Detect(context.Background(), emptyBundle(t), detector.DefaultThresholds()); fs != nil || err != nil {
		t.Errorf("Detect without trace = %v, %v; want nil, nil", fs, err)
	}
}
