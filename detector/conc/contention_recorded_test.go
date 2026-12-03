// File contention_recorded_test.go runs conc.mutex_contention and conc.channel_block on the recorded profiles of mutex-hot and
// chan-unbuffered (RFC-0006 §9 T5 and T6; PRJ-08 §3, second layer). The real symbol names of each Go version the module supports must
// give the finding on the marked line. The recorded pairs are read from testdata, as make record writes them.

package conc

import (
	"context"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/report"
)

// Source files of the two samples, relative to the module root, which hold the markers (PRJ-08 §3).
const (
	mutexHotSrc       = "internal/testprog/mutexhot/main.go"
	chanUnbufferedSrc = "internal/testprog/chanunbuffered/main.go"
)

// contentionLiveCapture is the receita latency-low-cpu (PRJ-04 §4) over 2 s: the block and mutex profiles in a pair, taken 500 ms
// apart, so the window of the delta is 1,5 s (DeltaSpan). The rules divide by that window.
var contentionLiveCapture = testprog.Capture{
	Kinds:   []report.Kind{report.KindBlock, report.KindMutex},
	Window:  2 * time.Second,
	Pair:    true,
	PairGap: 500 * time.Millisecond,
}

// contentionRecordedT0 is the instant of the first recorded portrait of a contention pair; the second is taken 1,5 s later, as
// contentionLiveCapture takes them (the live capture is 2 s with a pair 500 ms apart).
var contentionRecordedT0 = time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)

// recordedPair loads the recorded pair of prog of kind for ver: the first portrait is kind.first, the second is kind. Both get their
// instants, so the window of their delta is the one of the live capture.
func recordedPair(t *testing.T, prog string, kind report.Kind, ver string) []analysis.Input {
	t.Helper()
	first := testprog.LoadRecorded(t, prog, report.Kind(string(kind)+".first"), ver)
	second := testprog.LoadRecorded(t, prog, kind, ver)
	first.Kind, first.TakenAt = kind, contentionRecordedT0
	second.Kind, second.TakenAt = kind, contentionRecordedT0.Add(contentionLiveCapture.Window-contentionLiveCapture.PairGap)
	return []analysis.Input{first, second}
}

// runContentionOn runs the two contention rules on b with the default thresholds and returns their findings.
func runContentionOn(t *testing.T, b *analysis.Bundle) []report.Finding {
	t.Helper()
	fs, _, err := detector.Run(context.Background(), []detector.Detector{mutexContention{}, channelBlock{}}, b, detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return fs
}

// TestRecordedMutexHot checks T5 on the recorded profiles of each Go version: the Unlock line of mutex-hot gives the finding with
// confidence high, and the waiters of the block profile are in its evidence, since the other goroutines wait for the same lock in the
// same package (RFC-0006 §5 R5).
func TestRecordedMutexHot(t *testing.T) {
	for _, ver := range recordedVersions {
		in := append(recordedPair(t, "mutex-hot", report.KindBlock, ver), recordedPair(t, "mutex-hot", report.KindMutex, ver)...)
		fs := runContentionOn(t, bundleOf(t, in))
		exp := onlyContentionExpect(t, mutexHotSrc, "conc.mutex_contention")
		testprog.AssertFinding(t, fs, exp, testprog.WithConfidence(report.ConfidenceHigh))
		for _, f := range fs {
			if f.Code == "conc.mutex_contention" && f.Location.Line == exp.Line && f.Subtype == "" {
				evidence(t, f, "waiter")
			}
		}
	}
}

// TestRecordedChanUnbuffered checks T6 on the recorded profiles of each Go version: the send line of chan-unbuffered gives the finding
// with the subtype send.
func TestRecordedChanUnbuffered(t *testing.T) {
	for _, ver := range recordedVersions {
		fs := runContentionOn(t, bundleOf(t, recordedPair(t, "chan-unbuffered", report.KindBlock, ver)))
		exp := onlyContentionExpect(t, chanUnbufferedSrc, "conc.channel_block")
		testprog.AssertFinding(t, fs, exp)
		found := false
		for _, f := range fs {
			if f.Code == "conc.channel_block" && f.Location.Line == exp.Line && f.Subtype == "send" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: no send finding on line %d: %+v", ver, exp.Line, fs)
		}
	}
}

// onlyContentionExpect reads the markers of src and returns the single marker of code, failing the test on any other set.
func onlyContentionExpect(t *testing.T, src, code string) testprog.Expect {
	t.Helper()
	exps, err := testprog.Expectations(src)
	if err != nil {
		t.Fatalf("Expectations(%s): %v", src, err)
	}
	if len(exps) != 1 || exps[0].Code != code {
		t.Fatalf("%s: quer um marcador %s, veio %+v", src, code, exps)
	}
	return exps[0]
}
