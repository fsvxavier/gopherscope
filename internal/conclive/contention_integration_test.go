//go:build integration

// File contention_integration_test.go runs conc.mutex_contention and conc.channel_block on the live samples mutex-hot and chan-unbuffered
// (RFC-0006 §9 T5 and T6; PRJ-08 §3, third layer): the defective version gives the finding on its marked line, the corrected one gives none.
// Run it with -tags=integration.

package conclive

import (
	"runtime"
	"testing"

	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/report"
)

// TestMutexHotLive is T5: the Unlock of the contended critical section gives conc.mutex_contention on its marked line with confidence high,
// and the corrected version, which holds the lock only for the update, gives none.
func TestMutexHotLive(t *testing.T) {
	before := runtime.SetMutexProfileFraction(-1)
	defer CheckMutexRate(t, before)
	fs := Run(t, "mutex-hot", false)
	testprog.AssertFinding(t, fs, Mark(t, "mutex-hot", "conc.mutex_contention"), testprog.WithConfidence(report.ConfidenceHigh))
	testprog.AssertNoFinding(t, InFunc(Run(t, "mutex-hot", true), "mutexhot.fixed"), "conc.mutex_contention")
}

// TestChanUnbufferedLive is T6: the send of the fast producers on an unbuffered channel gives conc.channel_block with the subtype send on
// its marked line; the corrected version, with a buffer, a faster consumer and paced producers, gives no channel finding.
//
// The check of the corrected version filters by function (InFunc), and not by "no finding at all", on purpose: the collection is taken
// by the harness, whose own goroutine (Collect, internal/testprog/harness.go:163) blocks in a receive while the sample runs. Its receive
// can reach the threshold in some runs (review B1 of PR #25: one run of three showed a conc.channel_block/recv in the harness with a ratio
// of about 1,05). That finding is not the code of the sample, so it must not fail this case. Do not replace the filter with "no finding".
func TestChanUnbufferedLive(t *testing.T) {
	e := Mark(t, "chan-unbuffered", "conc.channel_block")
	fs := Run(t, "chan-unbuffered", false)
	testprog.AssertFinding(t, fs, e)
	var sends int
	for _, f := range fs {
		if f.Location.Line == e.Line && f.Subtype == "send" {
			sends++
		}
	}
	if sends == 0 {
		t.Errorf("no conc.channel_block with subtype send on line %d: %+v", e.Line, fs)
	}
	testprog.AssertNoFinding(t, InFunc(Run(t, "chan-unbuffered", true), "chanunbuffered.fixed"), "conc.channel_block")
}
