// File nplus_test.go checks io.n_plus_one (RFC-0007 §5 R3, §9 T4; PRJ-08 §3, first layer) on synthetic CPU profiles. The profile shows
// concentration, not the loop, so every finding of the rule is low confidence and the tests check the shares, not the loop.

package ioint

import (
	"context"
	"errors"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// sqlFrame is the database/sql frame that every query sample carries under the application code.
var sqlFrame = analysistest.Frame{Function: "database/sql.(*DB).QueryContext", File: "/usr/local/go/src/database/sql/sql.go", Line: 1700}

// appFrame is a frame of the main module at line, in function fn.
func appFrame(fn string, line int64) analysistest.Frame {
	return analysistest.Frame{Function: testModule + "/" + fn, File: "/src/" + testModule + "/" + fn + ".go", Line: line}
}

// querySample is a sample of one query: the database/sql frame, then the stack of the application, leaf first, with value 1 ns.
func querySample(app ...analysistest.Frame) analysistest.Sample {
	return analysistest.Sample{Stack: append([]analysistest.Frame{sqlFrame}, app...), Value: 1}
}

// plainSample is a sample of code that does not query: 1 ns in the application.
func plainSample() analysistest.Sample {
	return analysistest.Sample{Stack: []analysistest.Frame{appFrame("svc.Other", 3)}, Value: 1}
}

// nplusPlain returns n samples of plainSample, to set the total of the profile.
func nplusPlain(n int) []analysistest.Sample {
	out := make([]analysistest.Sample, n)
	for i := range out {
		out[i] = plainSample()
	}
	return out
}

// nplusDetect runs R3 on a CPU profile made of samples and returns its findings.
func nplusDetect(t *testing.T, samples ...analysistest.Sample) []report.Finding {
	t.Helper()
	b := load(t, analysistest.CPU("cpu", samples...))
	fs, err := nPlus{}.Detect(context.Background(), b, detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	return fs
}

// listOrders is a query that the application makes through svc.ListOrders, called from the entry point repo.GetItem.
func listOrders() analysistest.Sample {
	return querySample(appFrame("repo.GetItem", 20), appFrame("svc.ListOrders", 40))
}

// otherCaller is a query made through svc.Other, called from the same entry point.
func otherCaller() analysistest.Sample {
	return querySample(appFrame("repo.GetItem", 20), appFrame("svc.Other", 3))
}

// TestNPlusFires is R3: 20 of 100 samples query the database (above nplus_min_share of 10%), and 14 of those 20 pass through
// svc.ListOrders (70%, above nplus_share of 60%). The finding is on ListOrders, with confidence low and a note to look for the loop.
func TestNPlusFires(t *testing.T) {
	var s []analysistest.Sample
	for i := 0; i < 14; i++ {
		s = append(s, listOrders())
	}
	for i := 0; i < 6; i++ {
		s = append(s, otherCaller())
	}
	s = append(s, nplusPlain(80)...)
	fs := nplusDetect(t, s...)
	if len(fs) != 1 {
		t.Fatalf("findings = %d, want 1: %+v", len(fs), fs)
	}
	f := fs[0]
	if f.Code != "io.n_plus_one" || f.Confidence != report.ConfidenceLow || f.Location.Function != testModule+"/svc.ListOrders" {
		t.Errorf("finding = %s/%s at %s, want io.n_plus_one/low at svc.ListOrders", f.Code, f.Confidence, f.Location.Function)
	}
	if e := evidence(t, f, "sql_share"); e.Value != 0.7 || e.Threshold != 0.6 {
		t.Errorf("sql_share = %v over %v, want 0.7 over 0.6", e.Value, e.Threshold)
	}
}

// TestNPlusNotFires is the share of R3: 11 of 20 query samples (55%) through svc.ListOrders is below nplus_share.
func TestNPlusNotFires(t *testing.T) {
	var s []analysistest.Sample
	for i := 0; i < 11; i++ {
		s = append(s, listOrders())
	}
	for i := 0; i < 9; i++ {
		s = append(s, otherCaller())
	}
	s = append(s, nplusPlain(80)...)
	if fs := nplusDetect(t, s...); len(fs) != 0 {
		t.Errorf("findings = %+v, want none at 55%%", fs)
	}
}

// TestNPlusExact is the exact limit of R3: 12 of 20 (60,0%) is not above nplus_share.
func TestNPlusExact(t *testing.T) {
	var s []analysistest.Sample
	for i := 0; i < 12; i++ {
		s = append(s, listOrders())
	}
	for i := 0; i < 8; i++ {
		s = append(s, otherCaller())
	}
	s = append(s, nplusPlain(80)...)
	if fs := nplusDetect(t, s...); len(fs) != 0 {
		t.Errorf("findings = %+v, want none at exactly 60%%", fs)
	}
}

// TestNPlusTotalShare is the second gate of R3: database samples are 8% of the profile, below nplus_min_share, so nothing fires even
// when every one of them passes through the same caller.
func TestNPlusTotalShare(t *testing.T) {
	var s []analysistest.Sample
	for i := 0; i < 8; i++ {
		s = append(s, listOrders())
	}
	s = append(s, nplusPlain(92)...)
	if fs := nplusDetect(t, s...); len(fs) != 0 {
		t.Errorf("findings = %+v, want none at 8%% of the profile", fs)
	}
}

// TestNPlusEntryPoint is the exclusion of R3: repo.GetItem, the frame right above the database call, takes 100% of the query samples,
// and it is the entry point of the data-access package, so it is not accused.
func TestNPlusEntryPoint(t *testing.T) {
	var s []analysistest.Sample
	for i := 0; i < 20; i++ {
		s = append(s, otherCaller())
	}
	s = append(s, nplusPlain(80)...)
	for _, f := range nplusDetect(t, s...) {
		if f.Location.Function == testModule+"/repo.GetItem" {
			t.Errorf("entry point accused: %+v", f)
		}
	}
}

// TestNPlusNoProfile is the state without CPU profile: the rule is not evaluable (RFC-0007 §6).
func TestNPlusNoProfile(t *testing.T) {
	_, err := nPlus{}.Detect(context.Background(), load(t), detector.DefaultThresholds())
	if !errors.Is(err, detector.ErrNotEvaluable) {
		t.Errorf("err = %v, want ErrNotEvaluable", err)
	}
}

// TestNPlusNoCPUValue is the state of a profile with no cpu value: the rule is not evaluable, not silent.
func TestNPlusNoCPUValue(t *testing.T) {
	in := analysistest.Profile("cpu", report.KindCPU, "other", "count", querySample(appFrame("repo.GetItem", 20)))
	_, err := nPlus{}.Detect(context.Background(), load(t, in), detector.DefaultThresholds())
	if !errors.Is(err, detector.ErrNotEvaluable) {
		t.Errorf("err = %v, want ErrNotEvaluable", err)
	}
}

// TestNPlusNoEntry is a query with no application frame above it: there is no entry point to exclude and nothing to accuse.
func TestNPlusNoEntry(t *testing.T) {
	var s []analysistest.Sample
	for i := 0; i < 20; i++ {
		s = append(s, analysistest.Sample{Stack: []analysistest.Frame{sqlFrame}, Value: 1})
	}
	s = append(s, nplusPlain(80)...)
	if fs := nplusDetect(t, s...); len(fs) != 0 {
		t.Errorf("findings = %+v, want none", fs)
	}
}

// TestNPlusOnlyCallerAboveEntry is the rule of the first caller (RFC-0007 §10.1, 2026-11-26, M1): the stack is query ← repo.GetItem (the
// entry point) ← svc.ListOrders (the loop) ← svc.Run ← svc.Handler. Every frame above the query has 100% of its samples, but only
// svc.ListOrders, the first user frame above the entry point, is accused; Run and Handler are not.
func TestNPlusOnlyCallerAboveEntry(t *testing.T) {
	var s []analysistest.Sample
	for i := 0; i < 20; i++ {
		s = append(s, querySample(appFrame("repo.GetItem", 20), appFrame("svc.ListOrders", 40), appFrame("svc.Run", 9), appFrame("svc.Handler", 5)))
	}
	s = append(s, nplusPlain(80)...)
	fs := nplusDetect(t, s...)
	if len(fs) != 1 || fs[0].Location.Function != testModule+"/svc.ListOrders" {
		t.Fatalf("findings = %+v, want one on svc.ListOrders only", fs)
	}
}

// TestNPlusNoCallerAbove is a query whose application frame is below the database/sql frame (the sql frame is above it, toward the root),
// so there is no entry point above the query and no caller to accuse: the frame below is not accused either.
func TestNPlusNoCallerAbove(t *testing.T) {
	var s []analysistest.Sample
	for i := 0; i < 20; i++ {
		s = append(s, analysistest.Sample{Stack: []analysistest.Frame{appFrame("repo.Leaf", 9), sqlFrame}, Value: 1})
	}
	s = append(s, nplusPlain(80)...)
	if fs := nplusDetect(t, s...); len(fs) != 0 {
		t.Errorf("findings = %+v, want none", fs)
	}
}

// TestNPlusMinShareExact is the boundary of R3's total-share gate: database samples at exactly nplus_min_share (10%) are not above it,
// so nothing fires even when every one of them passes through the same caller.
func TestNPlusMinShareExact(t *testing.T) {
	var s []analysistest.Sample
	for i := 0; i < 10; i++ {
		s = append(s, listOrders())
	}
	s = append(s, nplusPlain(90)...)
	if fs := nplusDetect(t, s...); len(fs) != 0 {
		t.Errorf("findings = %+v, want none at exactly 10%% of the profile", fs)
	}
}

// TestNPlusTotalShareEvidence pins sql_total_share: 20 of 100 samples query the database (0.20 over nplus_min_share 0.10), and the
// finding on svc.ListOrders carries that value, not a product or another ratio of the same counts.
func TestNPlusTotalShareEvidence(t *testing.T) {
	var s []analysistest.Sample
	for i := 0; i < 14; i++ {
		s = append(s, listOrders())
	}
	for i := 0; i < 6; i++ {
		s = append(s, otherCaller())
	}
	s = append(s, nplusPlain(80)...)
	fs := nplusDetect(t, s...)
	if len(fs) != 1 {
		t.Fatalf("findings = %d, want 1: %+v", len(fs), fs)
	}
	if e := evidence(t, fs[0], "sql_total_share"); e.Value != 0.2 || e.Threshold != 0.1 {
		t.Errorf("sql_total_share = %v over %v, want 0.2 over 0.1", e.Value, e.Threshold)
	}
}

// TestNPlusCPUValueFirst is the position of the cpu value: a profile whose only value is cpu, at index 0, is still evaluated, because the
// index is searched by name and never assumed to be 1. 14 of 100 samples query the database, all through svc.ListOrders, so it fires.
func TestNPlusCPUValueFirst(t *testing.T) {
	types := []analysistest.ValueType{{Name: "cpu", Unit: "nanoseconds"}}
	var s []analysistest.Values
	for i := 0; i < 14; i++ {
		stack := []analysistest.Frame{sqlFrame, appFrame("repo.GetItem", 20), appFrame("svc.ListOrders", 40)}
		s = append(s, analysistest.Values{Stack: stack, Values: []int64{1}})
	}
	for i := 0; i < 86; i++ {
		s = append(s, analysistest.Values{Stack: []analysistest.Frame{appFrame("svc.Other", 3)}, Values: []int64{1}})
	}
	b := load(t, analysistest.Multi("cpu", report.KindCPU, types, s...))
	fs, err := nPlus{}.Detect(context.Background(), b, detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if len(fs) != 1 || fs[0].Location.Function != testModule+"/svc.ListOrders" {
		t.Errorf("findings = %+v, want one on svc.ListOrders", fs)
	}
}

// TestNPlusZeroProfile: a CPU profile whose total is 0 gives no finding, even when a database sample with value 0 passes the other
// tests (the total guard of R3 returns before any share is divided).
func TestNPlusZeroProfile(t *testing.T) {
	var s []analysistest.Sample
	for i := 0; i < 5; i++ {
		s = append(s, analysistest.Sample{Stack: []analysistest.Frame{sqlFrame, appFrame("repo.GetItem", 20), appFrame("svc.ListOrders", 40)}, Value: 0})
	}
	if fs := nplusDetect(t, s...); len(fs) != 0 {
		t.Errorf("findings = %+v, quer nenhum com total 0", fs)
	}
}

// Mutantes de ioint/nplus.go (ADR-0019 item 7):
//   - 75:12 (entry < 0 vira entry <= 0) e 79:8 (j < 0 vira j <= 0) são EQUIVALENTES: entryAbove só devolve índice maior que first,
//     e first é índice de frame de database/sql, que é >= 0 porque Match já filtrou a amostra; então entry e j nunca são 0.
//   - 91:11 (total <= 0 vira total < 0) é matado por TestNPlusZeroProfile (não é equivalente).
