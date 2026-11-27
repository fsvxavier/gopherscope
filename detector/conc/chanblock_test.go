// File chanblock_test.go checks the conc.channel_block rule on synthetic block profiles (RFC-0006 §5 R5, §9 T6; PRJ-08 §3, first
// layer). The profiles are built with analysistest.Multi, so each case states its delay, its window and the leaf of each sample.

package conc

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// chanSendLeaf, chanRecvLeaf and selectLeaf are the leaves of a block sample of a channel operation (RFC-0006 §5 R5).
var (
	chanSendLeaf = analysistest.Frame{Function: "runtime.chansend1", File: "/usr/local/go/src/runtime/chan.go", Line: 160}
	chanRecvLeaf = analysistest.Frame{Function: "runtime.chanrecv1", File: "/usr/local/go/src/runtime/chan.go", Line: 508}
	selectLeaf   = analysistest.Frame{Function: "runtime.selectgo", File: "/usr/local/go/src/runtime/select.go", Line: 122}
)

// pipeFrame is a user frame of the package p at line, in function fn.
func pipeFrame(fn string, line int64) analysistest.Frame {
	return analysistest.Frame{Function: testModule + "/p." + fn, File: "/src/" + testModule + "/p/p.go", Line: line}
}

// chanSample is a block sample of a goroutine whose leaf is leaf, called from user frame fn at line, with delay nanoseconds.
func chanSample(leaf analysistest.Frame, fn string, line int64, delay int64) analysistest.Values {
	return analysistest.Values{Stack: []analysistest.Frame{leaf, pipeFrame(fn, line)}, Values: []int64{1, delay}}
}

// blockWindow returns the bundle of a window of w: an empty block portrait at t0 and one with samples at t0+w.
func blockWindow(t *testing.T, w time.Duration, samples ...analysistest.Values) *analysis.Bundle {
	t.Helper()
	return load(t,
		at(analysistest.Multi("block", report.KindBlock, contentionTypes), 0),
		at(analysistest.Multi("block", report.KindBlock, contentionTypes, samples...), w),
	)
}

// runChannel runs the rule on b with the default thresholds and returns its findings and its not-evaluated entries.
func runChannel(t *testing.T, b *analysis.Bundle) ([]report.Finding, []report.NotEvaluated) {
	t.Helper()
	fs, ne, err := detector.Run(context.Background(), []detector.Detector{channelBlock{}}, b, detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return fs, ne
}

// subtypeOf returns the one finding of fs with the subtype, and fails the test when there is not exactly one.
func subtypeOf(t *testing.T, fs []report.Finding, subtype string) report.Finding {
	t.Helper()
	var out []report.Finding
	for _, f := range fs {
		if f.Subtype == subtype {
			out = append(out, f)
		}
	}
	if len(out) != 1 {
		t.Fatalf("got %d findings with subtype %q, want 1: %+v", len(out), subtype, fs)
	}
	return out[0]
}

// TestChanSendFires is the R5 case of a send: 15 s of delay in a window of 10 s is a ratio of 1.5, above 1.0. The finding has the
// subtype send and confidence medium, and it sits on the send line.
func TestChanSendFires(t *testing.T) {
	fs, _ := runChannel(t, blockWindow(t, 10*time.Second, chanSample(chanSendLeaf, "Produce", 12, 15e9)))
	f := subtypeOf(t, fs, "send")
	if f.Code != "conc.channel_block" || f.Confidence != report.ConfidenceMedium {
		t.Errorf("finding = %s confidence %s, want conc.channel_block medium", f.Code, f.Confidence)
	}
	if f.Location.Line != 12 {
		t.Errorf("line = %d, want the send line 12", f.Location.Line)
	}
	if r := evidence(t, f, "wait_ratio"); r.Value != 1.5 || r.Threshold != 1.0 {
		t.Errorf("wait_ratio = %+v, want 1.5 against 1.0", r)
	}
	if f.Runbook != "conc-channel-block" {
		t.Errorf("runbook = %q", f.Runbook)
	}
}

// TestChanNotFires is the R5 negative case: 9 s in 10 s is a ratio of 0.9, below the limit.
func TestChanNotFires(t *testing.T) {
	fs, _ := runChannel(t, blockWindow(t, 10*time.Second, chanSample(chanSendLeaf, "Produce", 12, 9e9)))
	if len(fs) != 0 {
		t.Fatalf("got findings for a ratio of 0.9: %+v", fs)
	}
}

// TestChanExact is the limit case: 10 s in 10 s is exactly 1.0, and the rule needs a ratio above the limit.
func TestChanExact(t *testing.T) {
	fs, _ := runChannel(t, blockWindow(t, 10*time.Second, chanSample(chanSendLeaf, "Produce", 12, 10e9)))
	if len(fs) != 0 {
		t.Fatalf("got findings for a ratio of exactly 1.0: %+v", fs)
	}
}

// TestRecvLow is the R5 case of a receive in a worker loop: 30 s in 10 s is a ratio of 3.0, but a receive alone is a wait that is
// expected of an idle pool, so the confidence is low.
func TestRecvLow(t *testing.T) {
	fs, _ := runChannel(t, blockWindow(t, 10*time.Second, chanSample(chanRecvLeaf, "Worker", 20, 30e9)))
	f := subtypeOf(t, fs, "recv")
	if f.Confidence != report.ConfidenceLow {
		t.Errorf("confidence = %s, want low for a receive with no blocked send", f.Confidence)
	}
}

// TestRecvRaisedBySend is the R5 rule of the matching send: when the same session also has a send above the limit, the receive is
// the other side of the same stall, and its confidence rises to medium.
func TestRecvRaisedBySend(t *testing.T) {
	fs, _ := runChannel(t, blockWindow(t, 10*time.Second,
		chanSample(chanRecvLeaf, "Worker", 20, 30e9),
		chanSample(chanSendLeaf, "Produce", 12, 15e9),
	))
	f := subtypeOf(t, fs, "recv")
	if f.Confidence != report.ConfidenceMedium {
		t.Errorf("recv confidence = %s, want medium when a send is blocked above the limit", f.Confidence)
	}
}

// TestSelect is the select case: a goroutine parked in runtime.selectgo has the subtype select.
func TestSelect(t *testing.T) {
	fs, _ := runChannel(t, blockWindow(t, 10*time.Second, chanSample(selectLeaf, "Fan", 25, 12e9)))
	subtypeOf(t, fs, "select")
}

// TestChanLeafOnly checks that only the leaf names the channel operation: a send deeper in a stack, with the park below it, is not a
// channel block (RFC-0006 §5 R5 reads the wait the sample is in).
func TestChanLeafOnly(t *testing.T) {
	park := analysistest.Frame{Function: "runtime.gopark", File: "/usr/local/go/src/runtime/proc.go", Line: 400}
	s := analysistest.Values{Stack: []analysistest.Frame{park, chanSendLeaf, pipeFrame("Produce", 12)}, Values: []int64{1, 30e9}}
	fs, _ := runChannel(t, blockWindow(t, 10*time.Second, s))
	if len(fs) != 0 {
		t.Fatalf("got findings for a send that is not the leaf: %+v", fs)
	}
}

// TestChanNoDelta is the case of one block portrait and no uptime: there is no window, so the rule says it is not evaluated.
func TestChanNoDelta(t *testing.T) {
	one := loadUptime(t, 0, at(analysistest.Multi("block", report.KindBlock, contentionTypes, chanSample(chanSendLeaf, "Produce", 12, 15e9)), 0))
	fs, ne := runChannel(t, one)
	if len(fs) != 0 {
		t.Fatalf("got findings without a delta: %+v", fs)
	}
	if len(ne) != 1 || ne[0].Reason != "block delta not available" {
		t.Fatalf("not evaluated = %+v, want the reason block delta not available", ne)
	}
}

// TestRenderChan renders a send finding in both languages (the text of conc.channel_block has no subtype entry, so the code text is used).
func TestRenderChan(t *testing.T) {
	fs, _ := runChannel(t, blockWindow(t, 10*time.Second, chanSample(chanSendLeaf, "Produce", 12, 15e9)))
	f := subtypeOf(t, fs, "send")
	for _, lang := range []string{"pt-BR", "en-US"} {
		if _, err := report.RenderText(f, lang); err != nil {
			t.Errorf("RenderText(%s): %v", lang, err)
		}
	}
}

// TestChanNeedsDelay checks that a block profile without delay is an error of the rule, which Run lists as not evaluated, as the mutex
// rule does (review B3 of PR #25): a silent zero would say there is no channel block in a profile that has no time to read.
func TestChanNeedsDelay(t *testing.T) {
	onlyCount := []analysistest.ValueType{{Name: "contentions", Unit: "count"}}
	b := load(t,
		at(analysistest.Multi("block", report.KindBlock, onlyCount), 0),
		at(analysistest.Multi("block", report.KindBlock, onlyCount, analysistest.Values{Stack: []analysistest.Frame{chanSendLeaf, pipeFrame("Produce", 12)}, Values: []int64{1}}), 10*time.Second),
	)
	fs, ne := runChannel(t, b)
	if len(fs) != 0 {
		t.Fatalf("findings %+v, want none", fs)
	}
	if len(ne) != 1 || !strings.HasPrefix(ne[0].Reason, "error:") {
		t.Fatalf("not evaluated = %+v, want an error reason", ne)
	}
}

// TestChanAccumulated is the review M3 case for channels (RFC-0006 §6, §10.1): one block portrait and a known uptime give a send with
// confidence low and severity low at most, over the uptime.
func TestChanAccumulated(t *testing.T) {
	one := loadUptime(t, 10*time.Second, at(analysistest.Multi("block", report.KindBlock, contentionTypes, chanSample(chanSendLeaf, "Produce", 12, 15e9)), 0))
	fs, ne := runChannel(t, one)
	if len(ne) != 0 {
		t.Fatalf("not evaluated %+v", ne)
	}
	f := subtypeOf(t, fs, "send")
	if f.Confidence != report.ConfidenceLow || f.Severity != report.SeverityLow {
		t.Errorf("confidence %s severity %s, want low and low", f.Confidence, f.Severity)
	}
	if r := evidence(t, f, "wait_ratio"); r.Note != "accumulated since process start" || r.WindowNS != int64(10*time.Second) {
		t.Errorf("wait_ratio = %+v, want the note and the uptime window", r)
	}
}

// Mutante equivalente de conc/chanblock.go (ADR-0019 item 7), registrado aqui com o motivo:
//   - 135:16 (sev.Rank() > low.Rank() vira >=): com postos iguais, sev e low são o mesmo nível de severidade, então devolver low ou
//     sev dá o mesmo resultado.
