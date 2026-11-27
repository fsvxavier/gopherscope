// File mutex_test.go checks the conc.mutex_contention rule on synthetic profiles (RFC-0006 §5 R4, §9 T5; PRJ-08 §3, first layer). The
// mutex and block profiles are built with analysistest.Multi, so each case states its delay, its window and its samples by hand.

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

// contentionTypes are the two values of the mutex and block profiles of Go, in their order: the contentions and the delay.
var contentionTypes = []analysistest.ValueType{{Name: "contentions", Unit: "count"}, {Name: "delay", Unit: "nanoseconds"}}

// mtxUnlock is the leaf of a mutex sample: the mutex profile is taken at Unlock, so the leaf is sync.(*Mutex).Unlock (RFC-0006 §5 R4).
var mtxUnlock = analysistest.Frame{Function: "sync.(*Mutex).Unlock", File: "/usr/local/go/src/sync/mutex.go", Line: 221}

// mtxLock is the leaf of a block sample of a goroutine that waits for a lock (RFC-0006 §5 R5, the waiters).
var mtxLock = analysistest.Frame{Function: "sync.(*Mutex).Lock", File: "/usr/local/go/src/sync/mutex.go", Line: 81}

// mtxRuntimeLock is the leaf of a sample of a contended lock inside the runtime (RFC-0006 §5 R4, the info finding).
var mtxRuntimeLock = analysistest.Frame{Function: "runtime._LostContendedRuntimeLock", File: "/usr/local/go/src/runtime/proc.go", Line: 5792}

// cacheFrame is a user frame of the package c at line, in method (*Cache).fn.
func cacheFrame(fn string, line int64) analysistest.Frame {
	return analysistest.Frame{Function: testModule + "/c.(*Cache)." + fn, File: "/src/" + testModule + "/c/c.go", Line: line}
}

// unlockAt is a mutex sample of the Unlock on line of Cache.fn: contentions of them, and delay nanoseconds of waiting.
func unlockAt(fn string, line int64, contentions, delay int64) analysistest.Values {
	return analysistest.Values{Stack: []analysistest.Frame{mtxUnlock, cacheFrame(fn, line)}, Values: []int64{contentions, delay}}
}

// at sets the instant of the portrait in to t0 plus off.
func at(in analysis.Input, off time.Duration) analysis.Input {
	in.TakenAt = t0.Add(off)
	return in
}

// mutexWindow returns the bundle of a window of w: an empty mutex portrait at t0 and a portrait with samples at t0+w, so that the
// delta of the mutex profile is the samples over w (RFC-0005 §5 R1 uses the same instants). extra are more inputs of the session.
func mutexWindow(t *testing.T, w time.Duration, extra []analysis.Input, samples ...analysistest.Values) *analysis.Bundle {
	t.Helper()
	ins := []analysis.Input{
		at(analysistest.Multi("mutex", report.KindMutex, contentionTypes), 0),
		at(analysistest.Multi("mutex", report.KindMutex, contentionTypes, samples...), w),
	}
	return load(t, append(ins, extra...)...)
}

// blockPortraits returns the two block portraits of a window of w, with samples at the end: the waiters of R5 are read from their delta.
func blockPortraits(w time.Duration, samples ...analysistest.Values) []analysis.Input {
	return []analysis.Input{
		at(analysistest.Multi("block", report.KindBlock, contentionTypes), 0),
		at(analysistest.Multi("block", report.KindBlock, contentionTypes, samples...), w),
	}
}

// runContention runs the rule on b with the default thresholds and returns its findings and its not-evaluated entries.
func runContention(t *testing.T, b *analysis.Bundle) ([]report.Finding, []report.NotEvaluated) {
	t.Helper()
	fs, ne, err := detector.Run(context.Background(), []detector.Detector{mutexContention{}}, b, detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return fs, ne
}

// contentionOnly returns the findings of fs with the code conc.mutex_contention, and fails when a finding has another code.
func contentionOnly(t *testing.T, fs []report.Finding) []report.Finding {
	t.Helper()
	for _, f := range fs {
		if f.Code != "conc.mutex_contention" {
			t.Fatalf("finding of code %s, want only conc.mutex_contention", f.Code)
		}
	}
	return fs
}

// TestMutexFires is the R4 case: the Unlock on line 42 of Cache.Put has 8 s of delay in a window of 10 s, a ratio of 0.8 above 0.5.
// The finding is on that line with confidence high, and its evidence reads the delay in nanoseconds with the window of the portraits.
func TestMutexFires(t *testing.T) {
	const w = 10 * time.Second
	fs, _ := runContention(t, mutexWindow(t, w, nil, unlockAt("Put", 42, 400, 8e9)))
	fs = contentionOnly(t, fs)
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1: %+v", len(fs), fs)
	}
	f := fs[0]
	if f.Confidence != report.ConfidenceHigh {
		t.Errorf("confidence = %s, want high", f.Confidence)
	}
	if f.Location.Line != 42 {
		t.Errorf("line = %d, want the Unlock line 42", f.Location.Line)
	}
	if f.Runbook != "conc-mutex-contention" {
		t.Errorf("runbook = %q", f.Runbook)
	}
	if d := f.Evidence[0]; d.Metric != "delay" || d.Value != 8e9 || d.Unit != "nanoseconds" || d.WindowNS != int64(w) {
		t.Errorf("evidence[0] = %+v, want delay 8e9 ns over the window %d", d, int64(w))
	}
	r := evidence(t, f, "wait_ratio")
	if r.Value != 0.8 || r.Threshold != 0.5 || r.Unit != "ratio" {
		t.Errorf("wait_ratio = %+v, want 0.8 against 0.5", r)
	}
	if c := evidence(t, f, "contentions"); c.Value != 400 {
		t.Errorf("contentions = %+v, want 400", c)
	}
	if a := evidence(t, f, "avg_wait"); a.Value != 2e7 || a.Unit != "nanoseconds" {
		t.Errorf("avg_wait = %+v, want 2e7 ns (8e9 over 400)", a)
	}
}

// TestMutexNotFires is the R4 negative case: 4 s of delay in 10 s is a ratio of 0.4, below the limit.
func TestMutexNotFires(t *testing.T) {
	fs, _ := runContention(t, mutexWindow(t, 10*time.Second, nil, unlockAt("Put", 42, 400, 4e9)))
	if len(contentionOnly(t, fs)) != 0 {
		t.Fatalf("got findings for a ratio of 0.4: %+v", fs)
	}
}

// TestMutexExact is the limit case: 5 s in 10 s is exactly 0.5, and the rule needs a ratio above the limit.
func TestMutexExact(t *testing.T) {
	fs, _ := runContention(t, mutexWindow(t, 10*time.Second, nil, unlockAt("Put", 42, 400, 5e9)))
	if len(contentionOnly(t, fs)) != 0 {
		t.Fatalf("got findings for a ratio of exactly 0.5: %+v", fs)
	}
}

// TestUnlockNote checks that the finding says the location is the line of the Unlock, where the critical section ends (R4, ADR-0005 §8).
func TestUnlockNote(t *testing.T) {
	fs, _ := runContention(t, mutexWindow(t, 10*time.Second, nil, unlockAt("Put", 42, 400, 8e9)))
	fs = contentionOnly(t, fs)
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1", len(fs))
	}
	const want = "line of Unlock; the critical section ends here"
	if got := fs[0].Evidence[0].Note; got != want {
		t.Errorf("note = %q, want %q", got, want)
	}
}

// TestRatioWindow divides by the window between the two portraits, not by the window of a CPU profile: the same 8 s of delay over
// 40 s is a ratio of 0.2 and does not fire.
func TestRatioWindow(t *testing.T) {
	fs, _ := runContention(t, mutexWindow(t, 40*time.Second, nil, unlockAt("Put", 42, 400, 8e9)))
	if len(contentionOnly(t, fs)) != 0 {
		t.Fatalf("got findings for 8 s over 40 s: %+v", fs)
	}
}

// TestRuntimeLockInfo is the R4 case of a contended lock inside the runtime: it is an info finding of its own, subtype runtime_lock,
// and it does not carry the user's mutex finding.
func TestRuntimeLockInfo(t *testing.T) {
	s := analysistest.Values{Stack: []analysistest.Frame{mtxRuntimeLock, cacheFrame("Get", 17)}, Values: []int64{50, 9e9}}
	fs, _ := runContention(t, mutexWindow(t, 10*time.Second, nil, s))
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1 info: %+v", len(fs), fs)
	}
	f := fs[0]
	if f.Subtype != "runtime_lock" || f.Severity != report.SeverityInfo {
		t.Errorf("finding = subtype %q severity %s, want runtime_lock info", f.Subtype, f.Severity)
	}
	if f.Location.Line != 17 {
		t.Errorf("line = %d, want the user frame 17", f.Location.Line)
	}
}

// TestWaitersFromBlock is the R5 link of R4: the goroutines that wait on a lock in block, from the same function as the Unlock, are
// evidence "waiter" of the mutex finding, because they say who was waiting (review B2 of PR #25).
func TestWaitersFromBlock(t *testing.T) {
	const w = 10 * time.Second
	waiter := analysistest.Values{Stack: []analysistest.Frame{mtxLock, cacheFrame("Put", 30)}, Values: []int64{120, 3e9}}
	block := blockPortraits(w, waiter)
	fs, _ := runContention(t, mutexWindow(t, w, block, unlockAt("Put", 42, 400, 8e9)))
	fs = contentionOnly(t, fs)
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1", len(fs))
	}
	got := evidence(t, fs[0], "waiter")
	if got.Value != 3e9 || got.Unit != "nanoseconds" {
		t.Errorf("waiter = %+v, want 3e9 ns", got)
	}
}

// TestNoDelta is the case of one mutex portrait: there is no delta to divide, so the rule is not evaluated and says why. A silent zero
// would read as no contention; the choice is registered in RFC-0006 §10.1 (BE-F1-013).
func TestNoDelta(t *testing.T) {
	one := loadUptime(t, 0, at(analysistest.Multi("mutex", report.KindMutex, contentionTypes, unlockAt("Put", 42, 400, 8e9)), 0))
	fs, ne := runContention(t, one)
	if len(fs) != 0 {
		t.Fatalf("got findings without a delta: %+v", fs)
	}
	if len(ne) != 1 || ne[0].Reason != "mutex delta not available" {
		t.Fatalf("not evaluated = %+v, want the reason mutex delta not available", ne)
	}
}

// TestRenderMutex renders a fired finding in both languages: the text reads the first evidence as a duration with its window, so a
// finding without that shape fails here, not in the pipeline.
func TestRenderMutex(t *testing.T) {
	fs, _ := runContention(t, mutexWindow(t, 10*time.Second, nil, unlockAt("Put", 42, 400, 8e9)))
	fs = contentionOnly(t, fs)
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1", len(fs))
	}
	for _, lang := range []string{"pt-BR", "en-US"} {
		txt, err := report.RenderText(fs[0], lang)
		if err != nil {
			t.Errorf("RenderText(%s): %v", lang, err)
			continue
		}
		if txt.Title == "" || txt.Why == "" {
			t.Errorf("RenderText(%s) gave an empty text: %+v", lang, txt)
		}
	}
}

// TestMutexNeedsItsValues checks that a mutex profile without the value the rule reads is an error of the rule, which Run lists as not
// evaluated, and not a silent zero: without delay or without contentions there is no contention to count.
func TestMutexNeedsItsValues(t *testing.T) {
	onlyDelay := []analysistest.ValueType{{Name: "delay", Unit: "nanoseconds"}}
	onlyCount := []analysistest.ValueType{{Name: "contentions", Unit: "count"}}
	for name, types := range map[string][]analysistest.ValueType{"delay": onlyCount, "contentions": onlyDelay} {
		b := load(t,
			at(analysistest.Multi("mutex", report.KindMutex, types), 0),
			at(analysistest.Multi("mutex", report.KindMutex, types, analysistest.Values{Stack: []analysistest.Frame{mtxUnlock, cacheFrame("Put", 42)}, Values: make([]int64, len(types))}), 10*time.Second),
		)
		fs, ne := runContention(t, b)
		if len(fs) != 0 {
			t.Errorf("missing %s: got findings %+v", name, fs)
		}
		if len(ne) != 1 || !strings.HasPrefix(ne[0].Reason, "error:") {
			t.Errorf("missing %s: not evaluated = %+v, want an error", name, ne)
		}
	}
}

// TestWaitersNeedDelay checks that a block profile without delay gives no waiter evidence, and does not stop the mutex finding: the
// waiters are a help to the reader, so their absence is not a failure of R4.
func TestWaitersNeedDelay(t *testing.T) {
	const w = 10 * time.Second
	onlyCount := []analysistest.ValueType{{Name: "contentions", Unit: "count"}}
	block := []analysis.Input{
		at(analysistest.Multi("block", report.KindBlock, onlyCount), 0),
		at(analysistest.Multi("block", report.KindBlock, onlyCount, analysistest.Values{Stack: []analysistest.Frame{mtxLock, cacheFrame("Get", 30)}, Values: []int64{3}}), w),
	}
	fs, _ := runContention(t, mutexWindow(t, w, block, unlockAt("Put", 42, 400, 8e9)))
	fs = contentionOnly(t, fs)
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1", len(fs))
	}
	for _, e := range fs[0].Evidence {
		if e.Metric == "waiter" {
			t.Errorf("waiter evidence without a delay value: %+v", e)
		}
	}
}

// loadUptime is load with the given uptime of the process: 0 means it is unknown, so a single portrait has no window (RFC-0006 §6).
func loadUptime(t *testing.T, up time.Duration, ins ...analysis.Input) *analysis.Bundle {
	t.Helper()
	b, err := analysis.Load(ins, analysis.Meta{Uptime: up}, analysis.Options{MainModule: testModule})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return b
}

// TestRuntimeLockSameSite is the review M1 case of PR #25: the Unlock of Cache.Put at line 42 and a contended runtime lock on the same
// line. Merge keys findings by code and place, so a separate info finding would be fused into the user finding and lose its subtype;
// the runtime lock joins the user finding as its own evidence instead.
func TestRuntimeLockSameSite(t *testing.T) {
	rt := analysistest.Values{Stack: []analysistest.Frame{mtxRuntimeLock, cacheFrame("Put", 42)}, Values: []int64{30, 9e9}}
	fs, _ := runContention(t, mutexWindow(t, 10*time.Second, nil, unlockAt("Put", 42, 400, 8e9), rt))
	fs = contentionOnly(t, fs)
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1 user finding: %+v", len(fs), fs)
	}
	f := fs[0]
	if f.Subtype != "" || f.Severity == report.SeverityInfo {
		t.Errorf("finding = subtype %q severity %s, want the user finding", f.Subtype, f.Severity)
	}
	for _, e := range f.Evidence {
		if e.Metric == "delay" && e.Value != 8e9 {
			t.Errorf("delay evidence %+v: the user delay must be 8e9 only", e)
		}
	}
	r := evidence(t, f, "runtime_lock_delay")
	if r.Value != 9e9 || r.Unit != "nanoseconds" || r.Note == "" {
		t.Errorf("runtime_lock_delay = %+v, want 9e9 ns with a note", r)
	}
}

// TestAccumulatedPortrait is the review M3 case of PR #25 (RFC-0006 §6, §10.1): one mutex portrait and a known uptime give the rule a
// window of the uptime, with confidence low and severity low at most, and the note says the time counts since the process started.
func TestAccumulatedPortrait(t *testing.T) {
	one := loadUptime(t, 10*time.Second, at(analysistest.Multi("mutex", report.KindMutex, contentionTypes, unlockAt("Put", 42, 400, 8e9)), 0))
	fs, ne := runContention(t, one)
	if len(ne) != 0 {
		t.Fatalf("not evaluated %+v, want the rule evaluated over the uptime", ne)
	}
	f := contentionOnly(t, fs)
	if len(f) != 1 {
		t.Fatalf("got %d findings, want 1: %+v", len(f), f)
	}
	if f[0].Confidence != report.ConfidenceLow || f[0].Severity != report.SeverityLow {
		t.Errorf("confidence %s severity %s, want low and low", f[0].Confidence, f[0].Severity)
	}
	r := evidence(t, f[0], "wait_ratio")
	if r.Value != 0.8 || r.WindowNS != int64(10*time.Second) || r.Note != "accumulated since process start" {
		t.Errorf("wait_ratio = %+v, want 0.8 over the uptime, noted as accumulated", r)
	}
}

// TestWaitersNotDuplicated is the review B2 case of PR #25: a lock wait is counted once. Two Unlocks in Cache.Put and one in Cache.Del,
// with the waits of Cache.Put in block: the waits go to the Put finding with the largest delay only, and not to Del.
func TestWaitersNotDuplicated(t *testing.T) {
	const w = 10 * time.Second
	waiter := analysistest.Values{Stack: []analysistest.Frame{mtxLock, cacheFrame("Put", 30)}, Values: []int64{120, 3e9}}
	block := blockPortraits(w, waiter)
	fs, _ := runContention(t, mutexWindow(t, w, block,
		unlockAt("Put", 42, 400, 8e9),
		unlockAt("Put", 50, 200, 6e9),
		unlockAt("Del", 60, 300, 8e9),
	))
	fs = contentionOnly(t, fs)
	if len(fs) != 3 {
		t.Fatalf("got %d findings, want 3: %+v", len(fs), fs)
	}
	with := map[int]int{}
	for _, f := range fs {
		for _, e := range f.Evidence {
			if e.Metric == "waiter" {
				with[f.Location.Line]++
			}
		}
	}
	if with[42] != 1 || len(with) != 1 {
		t.Errorf("waiter evidence per line = %v, want one on line 42 only", with)
	}
}

// TestAttachWaitersTie is the tie of the largest delay: two findings of the same function with equal values keep the first one, so the
// waiters are attached once, to that finding.
func TestAttachWaitersTie(t *testing.T) {
	mk := func() []report.Finding {
		return []report.Finding{
			{Location: report.Location{Function: "f"}, Evidence: []report.Evidence{{Value: 5}}},
			{Location: report.Location{Function: "f"}, Evidence: []report.Evidence{{Value: 5}}},
		}
	}
	out := attachWaiters(mk(), map[string][]report.Evidence{"f": {{Metric: "waiter"}}})
	if len(out[0].Evidence) != 2 || len(out[1].Evidence) != 1 {
		t.Errorf("evidence counts = %d and %d, want the first finding to take the waiter", len(out[0].Evidence), len(out[1].Evidence))
	}
}

// TestLeafNamedEmptyStack: a sample with no frame is never a match, and the matcher does not index an empty stack.
func TestLeafNamedEmptyStack(t *testing.T) {
	if leafNamed(catLocks, "go1.27")(analysis.StackSample{}) {
		t.Errorf("empty stack matched the catalog %s", catLocks)
	}
}

// TestNoAvgWaitWithoutContentions: a site with no contention count has no average wait to report (its evidence would divide by zero).
func TestNoAvgWaitWithoutContentions(t *testing.T) {
	fs, _ := runContention(t, mutexWindow(t, 10*time.Second, nil, unlockAt("Put", 42, 0, 8e9)))
	fs = contentionOnly(t, fs)
	if len(fs) != 1 {
		t.Fatalf("got %d findings, quer 1: %+v", len(fs), fs)
	}
	if _, ok := metricOf(fs[0], "avg_wait"); ok {
		t.Errorf("avg_wait presente sem contenções: %+v", fs[0].Evidence)
	}
}

// TestZeroSpanFallsBackToUptime: two portraits at the same instant have no span of their own, so the window is the uptime and the
// finding is the accumulated one, with low confidence and a finite ratio of 0,8 (8 s over 10 s of uptime).
func TestZeroSpanFallsBackToUptime(t *testing.T) {
	first := at(analysistest.Multi("mutex", report.KindMutex, contentionTypes), 0)
	second := at(analysistest.Multi("mutex", report.KindMutex, contentionTypes, unlockAt("Put", 42, 400, 8e9)), 0)
	fs, _ := runContention(t, loadUptime(t, 10*time.Second, first, second))
	fs = contentionOnly(t, fs)
	if len(fs) != 1 {
		t.Fatalf("got %d findings, quer 1: %+v", len(fs), fs)
	}
	if fs[0].Confidence != report.ConfidenceLow {
		t.Errorf("confidence = %s, quer low (janela acumulada)", fs[0].Confidence)
	}
	if e, ok := metricOf(fs[0], "wait_ratio"); !ok || e.Value-0.8 > 1e-9 || 0.8-e.Value > 1e-9 {
		t.Errorf("wait_ratio = %+v, quer 0,8", e)
	}
}

// metricOf returns the evidence of f named metric, and false when f has none.
func metricOf(f report.Finding, metric string) (report.Evidence, bool) {
	for _, e := range f.Evidence {
		if e.Metric == metric {
			return e, true
		}
	}
	return report.Evidence{}, false
}
