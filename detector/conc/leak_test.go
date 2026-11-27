// File leak_test.go checks the conc.goroutine_leak rule on synthetic profiles (RFC-0006 §5 R1, R2, §9 T8; PRJ-08 §3, first
// layer). The profiles are built with analysistest, so each case states its samples and its thresholds by hand.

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

// testModule is the main module of the synthetic programs, so that their frames are user frames (ADR-0005).
const testModule = "example.com/app"

// t0 is the instant of the first goroutine portrait of every synthetic bundle; the second one is taken two seconds later.
var t0 = time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)

// userAt is a user frame of the q package at line, in function fn.
func userAt(fn string, line int64) analysistest.Frame {
	return analysistest.Frame{Function: testModule + "/q." + fn, File: "/src/" + testModule + "/q/q.go", Line: line}
}

// send is the runtime frame of a goroutine blocked in a channel send, the leaf of the send cases.
var send = analysistest.Frame{Function: "runtime.chansend1", File: "/usr/local/go/src/runtime/chan.go", Line: 160}

// sleepStack is a goroutine parked in time.Sleep, leaf first, below its user frame loop.Run at line 9.
var sleepStack = []analysistest.Frame{
	{Function: "runtime.gopark", File: "/usr/local/go/src/runtime/proc.go", Line: 400},
	{Function: "runtime.timeSleep", File: "/usr/local/go/src/runtime/time.go", Line: 200},
	{Function: "time.Sleep", File: "/usr/local/go/src/time/sleep.go", Line: 195},
	{Function: testModule + "/loop.Run", File: "/src/" + testModule + "/loop/loop.go", Line: 9},
}

// sendTo is a goroutine blocked in a send on the line of Push, with n goroutines in that stack.
func sendTo(n int64) analysistest.Sample {
	return analysistest.Sample{Stack: []analysistest.Frame{send, userAt("Push", 12)}, Value: n}
}

// gor is a goroutine portrait taken at offset from t0, holding samples.
func gor(offset time.Duration, samples ...analysistest.Sample) analysis.Input {
	in := analysistest.Profile("goroutine", report.KindGoroutine, "goroutine", "count", samples...)
	in.TakenAt = t0.Add(offset)
	return in
}

// leakProfile is the goroutineleak profile with samples, which the runtime gives when it has the experiment (ADR-0008 §2).
func leakProfile(samples ...analysistest.Sample) analysis.Input {
	return analysistest.Profile("goroutineleak", report.KindGoroutineLeak, "goroutineleak", "count", samples...)
}

// load builds the bundle of inputs as a process that has run for an hour, so no warm-up applies.
func load(t *testing.T, ins ...analysis.Input) *analysis.Bundle {
	t.Helper()
	b, err := analysis.Load(ins, analysis.Meta{Uptime: time.Hour}, analysis.Options{MainModule: testModule})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return b
}

// pair is the bundle of two goroutine portraits, 2 s apart: first and second are their samples.
func pair(t *testing.T, first, second []analysistest.Sample) *analysis.Bundle {
	return load(t, gor(0, first...), gor(2*time.Second, second...))
}

// evidence returns the evidence of f with the metric, and fails the test when there is none.
func evidence(t *testing.T, f report.Finding, metric string) report.Evidence {
	t.Helper()
	for _, e := range f.Evidence {
		if e.Metric == metric {
			return e
		}
	}
	t.Fatalf("no evidence %q in %+v", metric, f.Evidence)
	return report.Evidence{}
}

// detect runs the whole rule on b with the defaults, and fails the test on an error.
func detect(t *testing.T, b *analysis.Bundle) []report.Finding {
	t.Helper()
	fs, err := leak.Detect(context.Background(), b, detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	return fs
}

// TestRuntimeFires is R1: a goroutineleak sample gives a finding on its user line, with confidence high and the count as evidence.
func TestRuntimeFires(t *testing.T) {
	b := load(t, leakProfile(sendTo(30)))
	fs := fromRuntime(b, detector.DefaultThresholds())
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1: %+v", len(fs), fs)
	}
	f := fs[0]
	if f.Code != "conc.goroutine_leak" || f.Confidence != report.ConfidenceHigh || f.Severity != report.SeverityMedium {
		t.Errorf("code, confidence, severity = %s, %s, %s; want conc.goroutine_leak, high, medium", f.Code, f.Confidence, f.Severity)
	}
	if f.Profile != "goroutineleak" || f.Location.Function != testModule+"/q.Push" || f.Location.Line != 12 {
		t.Errorf("profile %q at %s:%d; want goroutineleak at q.Push line 12", f.Profile, f.Location.Function, f.Location.Line)
	}
	want := report.Evidence{Metric: "leaked_goroutines", Value: 30, Unit: "count"}
	if got := evidence(t, f, "leaked_goroutines"); got != want {
		t.Errorf("evidence = %+v, want %+v", got, want)
	}
}

// TestRuntimeSeverity is the limit of R1: a count above leak_high_count (100) is high, and exactly 100 is medium.
func TestRuntimeSeverity(t *testing.T) {
	th := detector.DefaultThresholds()
	if got := fromRuntime(load(t, leakProfile(sendTo(101))), th)[0].Severity; got != report.SeverityHigh {
		t.Errorf("101 goroutines: severity %s, want high", got)
	}
	if got := fromRuntime(load(t, leakProfile(sendTo(100))), th)[0].Severity; got != report.SeverityMedium {
		t.Errorf("100 goroutines: severity %s, want medium", got)
	}
}

// TestRuntimeCreatedBy is R1 with the dump: the creator of the goroutine of the same stack goes into the evidence, as a note.
func TestRuntimeCreatedBy(t *testing.T) {
	dump := "goroutine 7 [chan send]:\n" +
		"runtime.chansend1(...)\n\t/usr/local/go/src/runtime/chan.go:160 +0x1\n" +
		testModule + "/q.Push(...)\n\t/src/" + testModule + "/q/q.go:12 +0x2\n" +
		"created by " + testModule + "/q.Start in goroutine 1\n\t/src/" + testModule + "/q/q.go:17 +0x3\n\n"
	g := gor(0, sendTo(30))
	g.Text = []byte(dump)
	b := load(t, g, leakProfile(sendTo(30)))
	fs := fromRuntime(b, detector.DefaultThresholds())
	want := "created by " + testModule + "/q.Start (q.go:17)"
	if got := evidence(t, fs[0], "leaked_goroutines").Note; got != want {
		t.Errorf("note = %q, want %q", got, want)
	}
}

// TestGrowthFires is R2: a group that grows by more than leak_min_growth (50) and ends above leak_min_count (100) is medium.
func TestGrowthFires(t *testing.T) {
	fs := fromGrowth(pair(t, []analysistest.Sample{sendTo(80)}, []analysistest.Sample{sendTo(200)}), detector.DefaultThresholds())
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1: %+v", len(fs), fs)
	}
	f := fs[0]
	if f.Confidence != report.ConfidenceMedium || f.Location.Line != 12 {
		t.Errorf("confidence %s at line %d; want medium at line 12", f.Confidence, f.Location.Line)
	}
	for _, want := range []report.Evidence{
		{Metric: "goroutines_first", Value: 80, Unit: "count"},
		{Metric: "goroutines_second", Value: 200, Unit: "count"},
		{Metric: "growth", Value: 120, Unit: "count", Threshold: 50, WindowNS: int64(2 * time.Second), Note: "runtime leak profile not available"},
	} {
		if got := evidence(t, f, want.Metric); got != want {
			t.Errorf("evidence %q = %+v, want %+v", want.Metric, got, want)
		}
	}
}

// TestGrowthNotFires is R2 below the limits: growth 40 is under leak_min_growth, and a final count of 70 is under leak_min_count.
func TestGrowthNotFires(t *testing.T) {
	th := detector.DefaultThresholds()
	if fs := fromGrowth(pair(t, []analysistest.Sample{sendTo(80)}, []analysistest.Sample{sendTo(120)}), th); len(fs) != 0 {
		t.Errorf("growth 40: got %+v, want none", fs)
	}
	if fs := fromGrowth(pair(t, []analysistest.Sample{sendTo(10)}, []analysistest.Sample{sendTo(70)}), th); len(fs) != 0 {
		t.Errorf("final 70: got %+v, want none", fs)
	}
}

// TestGrowthExact is R2 on the limits, which are strict: growth of exactly 50 and a final count of exactly 100 do not fire.
func TestGrowthExact(t *testing.T) {
	th := detector.DefaultThresholds()
	if fs := fromGrowth(pair(t, []analysistest.Sample{sendTo(80)}, []analysistest.Sample{sendTo(130)}), th); len(fs) != 0 {
		t.Errorf("growth exactly 50: got %+v, want none", fs)
	}
	if fs := fromGrowth(pair(t, []analysistest.Sample{sendTo(40)}, []analysistest.Sample{sendTo(100)}), th); len(fs) != 0 {
		t.Errorf("final exactly 100: got %+v, want none", fs)
	}
}

// TestTimerWaitLow is the timer filter of R2: a growing group parked in time.Sleep above its user frame is low, not medium.
func TestTimerWaitLow(t *testing.T) {
	sleep := func(n int64) analysistest.Sample { return analysistest.Sample{Stack: sleepStack, Value: n} }
	fs := fromGrowth(pair(t, []analysistest.Sample{sleep(80)}, []analysistest.Sample{sleep(200)}), detector.DefaultThresholds())
	if len(fs) != 1 || fs[0].Confidence != report.ConfidenceLow {
		t.Fatalf("got %+v, want one finding with confidence low", fs)
	}
}

// TestSingleSnapshot is R2 without a pair: one portrait never says growth, so a group above leak_single_count (1000) is low only.
func TestSingleSnapshot(t *testing.T) {
	th := detector.DefaultThresholds()
	fs := fromGrowth(load(t, gor(0, sendTo(1001))), th)
	if len(fs) != 1 || fs[0].Confidence != report.ConfidenceLow {
		t.Errorf("1001 goroutines: got %+v, want one finding with confidence low", fs)
	}
	if len(fs) == 1 && fs[0].Severity != report.SeverityInfo {
		t.Errorf("1001 goroutines: severity %s, want info (PRJ-04 §6 rule 2)", fs[0].Severity)
	}
	if fs := fromGrowth(load(t, gor(0, sendTo(1000))), th); len(fs) != 0 {
		t.Errorf("1000 goroutines: got %+v, want none", fs)
	}
}

// TestFusion is the fusion of R1 and R2 on the same place: one finding with confidence high and the evidence of both sources.
func TestFusion(t *testing.T) {
	b := load(t, gor(0, sendTo(80)), gor(2*time.Second, sendTo(200)), leakProfile(sendTo(30)))
	fs := detect(t, b)
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1 fused: %+v", len(fs), fs)
	}
	if fs[0].Confidence != report.ConfidenceHigh {
		t.Errorf("confidence %s, want high", fs[0].Confidence)
	}
	evidence(t, fs[0], "leaked_goroutines")
	evidence(t, fs[0], "growth")
}

// TestRuntimeAbsent is T8: without the goroutineleak profile only R2 runs, with no error and no rule listed as not evaluated.
func TestRuntimeAbsent(t *testing.T) {
	// The goroutineleak profile is skipped at capture, as the collector records a kind the runtime does not give (T8).
	skipped := analysis.Input{Kind: report.KindGoroutineLeak, Skipped: "goroutineleak profile not available"}
	b := load(t, gor(0, sendTo(80)), gor(2*time.Second, sendTo(200)), skipped)
	fs, notEval, err := detector.Run(context.Background(), []detector.Detector{leak}, b, detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(notEval) != 0 || len(fs) != 1 {
		t.Errorf("findings %d, not evaluated %+v; want 1 and none", len(fs), notEval)
	}
	if _, ok := b.Skipped()[report.KindGoroutineLeak]; !ok {
		t.Errorf("the goroutineleak skip was not kept in the bundle")
	}
}

// TestNoteWhenHeuristicOnly is ADR-0008 §7: when only the growth ran, the finding says the runtime proof was not available.
func TestNoteWhenHeuristicOnly(t *testing.T) {
	b := pair(t, []analysistest.Sample{sendTo(80)}, []analysistest.Sample{sendTo(200)})
	fs := detect(t, b)
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1", len(fs))
	}
	const note = "runtime leak profile not available"
	for _, e := range fs[0].Evidence {
		if strings.Contains(e.Note, note) {
			return
		}
	}
	t.Errorf("no evidence note %q in %+v", note, fs[0].Evidence)
}

// TestNoValueNoFinding is the guard of both sources: a declared profile without its value name gives no finding, and no error,
// because the rule cannot read samples it does not name.
func TestNoValueNoFinding(t *testing.T) {
	th := detector.DefaultThresholds()
	other := analysistest.Profile("leak", report.KindGoroutineLeak, "other", "count", analysistest.Sample{Stack: []analysistest.Frame{send, userAt("Push", 12)}, Value: 500})
	if fs := fromRuntime(load(t, other), th); len(fs) != 0 {
		t.Errorf("goroutineleak without its value: got %+v, want none", fs)
	}
	grow := analysistest.Profile("goroutine", report.KindGoroutine, "other", "count", analysistest.Sample{Stack: []analysistest.Frame{send, userAt("Push", 12)}, Value: 500})
	if fs := fromGrowth(load(t, grow), th); len(fs) != 0 {
		t.Errorf("goroutine without its value: got %+v, want none", fs)
	}
	if fs := fromGrowth(load(t, leakProfile(sendTo(500))), th); len(fs) != 0 {
		t.Errorf("no goroutine profile: got %+v, want none", fs)
	}
}

// TestCreatedByNoCreator is R1 with a dump whose goroutine has no creator: the evidence has no note, not an empty creator line.
func TestCreatedByNoCreator(t *testing.T) {
	dump := "goroutine 7 [chan send]:\n" +
		testModule + "/q.Push(...)\n\t/src/" + testModule + "/q/q.go:12 +0x2\n\n"
	g := gor(0, sendTo(30))
	g.Text = []byte(dump)
	fs := fromRuntime(load(t, g, leakProfile(sendTo(30))), detector.DefaultThresholds())
	if got := evidence(t, fs[0], "leaked_goroutines").Note; got != "" {
		t.Errorf("note = %q, want none", got)
	}
}

// TestTimerWaitOtherSites is the timer filter among other sites: a site that is not in a timer wait stays medium, a sample with
// only runtime frames and a sample without a user frame are skipped, and the timer site is still low.
func TestTimerWaitOtherSites(t *testing.T) {
	sleep := func(n int64) analysistest.Sample { return analysistest.Sample{Stack: sleepStack, Value: n} }
	runtimeOnly := analysistest.Sample{Stack: []analysistest.Frame{{Function: "runtime.gopark", File: "/usr/local/go/src/runtime/proc.go", Line: 400}}, Value: 7}
	noUser := analysistest.Sample{Stack: []analysistest.Frame{{Function: "time.Sleep", File: "/usr/local/go/src/time/sleep.go", Line: 195}}, Value: 7}
	first := []analysistest.Sample{sleep(80), sendTo(7), runtimeOnly, noUser}
	second := []analysistest.Sample{sleep(200), sendTo(200), runtimeOnly, noUser}
	fs := fromGrowth(pair(t, first, second), detector.DefaultThresholds())
	if len(fs) != 2 {
		t.Fatalf("got %d findings, want 2 (the timer site and the send site): %+v", len(fs), fs)
	}
	for _, f := range fs {
		want := report.ConfidenceMedium
		if f.Location.Function == "time.Sleep" || f.Location.Function == testModule+"/loop.Run" {
			want = report.ConfidenceLow
		}
		if f.Confidence != want {
			t.Errorf("%s: confidence %s, want %s", f.Location.Function, f.Confidence, want)
		}
	}
}

// TestRendersEachPath localizes the findings of each path with the catalog (pt-BR): every path must render without a warning and with
// a title, and its text is logged for review (-v).
func TestRendersEachPath(t *testing.T) {
	paths := map[string][]report.Finding{
		"runtime": detect(t, load(t, leakProfile(sendTo(30)))),
		"growth":  detect(t, pair(t, []analysistest.Sample{sendTo(80)}, []analysistest.Sample{sendTo(200)})),
		"single":  detect(t, load(t, gor(0, sendTo(1001)))),
		"fused":   detect(t, load(t, gor(0, sendTo(80)), gor(2*time.Second, sendTo(200)), leakProfile(sendTo(30)))),
	}
	for name, fs := range paths {
		if len(fs) != 1 {
			t.Fatalf("%s: got %d findings, want 1", name, len(fs))
		}
		r := report.Report{Findings: fs}
		r.Localize("pt-BR")
		if len(r.Warnings) != 0 || r.Findings[0].Title == "" {
			t.Errorf("%s: warnings %v, title %q; want none and a title", name, r.Warnings, r.Findings[0].Title)
		}
		t.Logf("%s: %s | %s", name, r.Findings[0].Title, r.Findings[0].Why)
	}
}

// TestRuntimeAndSingleSubtypes checks that the runtime path and the single-portrait path carry their own subtype, so the catalog
// renders their own text (RFC-0006 §5 R1, R2; RFC-0015 §10.1).
func TestRuntimeAndSingleSubtypes(t *testing.T) {
	th := detector.DefaultThresholds()
	if got := fromRuntime(load(t, leakProfile(sendTo(30))), th)[0].Subtype; got != "runtime" {
		t.Errorf("runtime path: subtype %q, want runtime", got)
	}
	if got := fromGrowth(load(t, gor(0, sendTo(1001))), th)[0].Subtype; got != "single" {
		t.Errorf("single path: subtype %q, want single", got)
	}
}

// growthWords are the words that say a count grows between portraits. The runtime path and the single-portrait path have one moment
// only, so their text must not use them (PRJ-04 §6 rule 2).
var growthWords = []string{"a mais", "more between", "cresc", "grow", "aument", "sobe", "subiu", "increas", "rising", "rose", "crec", "de más", "sube", "subió"}

// TestNoGrowthWordsInSubtypes renders the runtime and the single-portrait findings in every language, and checks that no title, why
// or fix says the count grows.
func TestNoGrowthWordsInSubtypes(t *testing.T) {
	paths := map[string]func() []report.Finding{
		"runtime": func() []report.Finding { return detect(t, load(t, leakProfile(sendTo(30)))) },
		"single":  func() []report.Finding { return detect(t, load(t, gor(0, sendTo(1001)))) },
	}
	for name, build := range paths {
		for _, lang := range report.Langs() {
			r := report.Report{Findings: build()}
			r.Localize(lang)
			f := r.Findings[0]
			if len(r.Warnings) != 0 {
				t.Fatalf("%s %s: warnings %v", name, lang, r.Warnings)
			}
			text := strings.ToLower(f.Title + " " + f.Why + " " + f.Fix)
			for _, w := range growthWords {
				if strings.Contains(text, w) {
					t.Errorf("%s %s: text says the count grows (%q): %s", name, lang, w, f.Why)
				}
			}
		}
	}
}

// TestRuntimeReplacesSingleAtSamePlace is M1 of the review of PR #24: one portrait above leak_single_count and the goroutineleak profile
// on the same place give one finding, the runtime one, with subtype runtime and confidence high. The runtime proof replaces the reading
// of one portrait, so the text does not say that one portrait cannot show the number (RFC-0006 §10.1, 2026-11-26).
func TestRuntimeReplacesSingleAtSamePlace(t *testing.T) {
	fs := detect(t, load(t, gor(0, sendTo(1500)), leakProfile(sendTo(30))))
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1 runtime finding: %+v", len(fs), fs)
	}
	f := fs[0]
	if f.Subtype != "runtime" || f.Confidence != report.ConfidenceHigh {
		t.Errorf("subtype %q, confidence %s; want runtime, high", f.Subtype, f.Confidence)
	}
	if len(f.Evidence) == 0 || f.Evidence[0].Metric != "leaked_goroutines" || f.Evidence[0].Value != 30 {
		t.Errorf("primary evidence %+v; want leaked_goroutines 30 first", f.Evidence)
	}
	r := report.Report{Findings: fs}
	r.Localize("pt-BR")
	if strings.Contains(r.Findings[0].Why, "retrato único") {
		t.Errorf("text of one portrait kept on the runtime finding: %s", r.Findings[0].Why)
	}
}

// TestRuntimeKeepsSingleElsewhere checks that M1 is limited to the same place: a runtime finding at another line leaves the
// one-portrait finding in the report, as its own finding.
func TestRuntimeKeepsSingleElsewhere(t *testing.T) {
	pop := analysistest.Sample{Stack: []analysistest.Frame{send, userAt("Pop", 20)}, Value: 30}
	fs := detect(t, load(t, gor(0, sendTo(1500)), leakProfile(pop)))
	subtypes := map[string]bool{}
	for _, f := range fs {
		subtypes[f.Subtype] = true
	}
	if len(fs) != 2 || !subtypes["runtime"] || !subtypes["single"] {
		t.Errorf("got %d findings with subtypes %v; want the runtime and the single one", len(fs), subtypes)
	}
}

// Mutante equivalente de conc/leak.go (ADR-0019 item 7), registrado aqui com o motivo:
//   - 268:37 (s.UserFrame < 0 vira <= 0): com UserFrame 0, Stack[:0] é vazio, e o casador de timer devolve falso para pilha vazia
//     (Matcher percorre os frames e não casa nada), então o resultado é o mesmo.
