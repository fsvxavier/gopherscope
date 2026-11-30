// File suppress_test.go checks the silencing of problems by configuration (RFC-0003 §5 R9; PRJ-03 FR-028): a rule matches a code and a
// prefix of the function, the silenced finding keeps its reason and its rule, and the silencing runs after the fusion.

package detector

import (
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// finding is a finding of code in function fn with one evidence of value v, the shape the tests of this file compare.
func finding(code, fn string, v float64) report.Finding {
	return report.Finding{
		Code:     code,
		Location: report.Location{Function: fn, File: "cache.go", Line: 10},
		Evidence: []report.Evidence{{Metric: "m", Value: v, Unit: "count"}},
	}
}

// TestSuppressByCodeAndPrefix: the rule silences the finding in the function under its prefix and keeps the one of another package.
func TestSuppressByCodeAndPrefix(t *testing.T) {
	fs := []report.Finding{
		finding("mem.alloc_churn", "github.com/acme/app/cache.Fill", 1),
		finding("mem.alloc_churn", "github.com/acme/app/other.Run", 2),
	}
	rule := Suppression{Code: "mem.alloc_churn", FunctionPrefix: "github.com/acme/app/cache.", Reason: "cache aquecido de propósito"}
	kept, sup := ApplySuppressions(fs, []Suppression{rule})
	if len(sup) != 1 || sup[0].Location.Function != "github.com/acme/app/cache.Fill" {
		t.Fatalf("suppressed = %+v, want the finding of cache.Fill", sup)
	}
	if sup[0].SuppressReason != "cache aquecido de propósito" || sup[0].SuppressRule == "" {
		t.Fatalf("suppressed finding lacks reason or rule: %+v", sup[0])
	}
	if len(kept) != 1 || kept[0].Location.Function != "github.com/acme/app/other.Run" || kept[0].SuppressRule != "" {
		t.Fatalf("kept = %+v, want only other.Run without a rule", kept)
	}
}

// TestSuppressByCodeOnly: an empty prefix silences every problem of the code, in any function.
func TestSuppressByCodeOnly(t *testing.T) {
	fs := []report.Finding{
		finding("mem.alloc_churn", "a.F", 1),
		finding("mem.alloc_churn", "b.G", 1),
		finding("cpu.hot_path", "a.F", 1),
	}
	kept, sup := ApplySuppressions(fs, []Suppression{{Code: "mem.alloc_churn", Reason: "r"}})
	if len(sup) != 2 || len(kept) != 1 || kept[0].Code != "cpu.hot_path" {
		t.Fatalf("kept = %d, suppressed = %d; want 1 and 2", len(kept), len(sup))
	}
}

// TestSuppressAfterMerge (R9): two findings that fuse into one are silenced once, with the evidence of both. Silencing before the
// fusion would let the fused problem through, so the test runs Merge first, as the pipeline does.
func TestSuppressAfterMerge(t *testing.T) {
	fs := Merge([]report.Finding{finding("mem.alloc_churn", "a.F", 1), finding("mem.alloc_churn", "a.F", 2)})
	kept, sup := ApplySuppressions(fs, []Suppression{{Code: "mem.alloc_churn", FunctionPrefix: "a.", Reason: "r"}})
	if len(kept) != 0 || len(sup) != 1 {
		t.Fatalf("kept = %d, suppressed = %d; want 0 and 1", len(kept), len(sup))
	}
	if n := len(sup[0].Evidence); n != 2 {
		t.Fatalf("suppressed evidence = %d, want 2 (summed by Merge)", n)
	}
}

// TestSuppressionOrder: with several rules, the first one that matches is the one that counts, and Rule names it with its
// position from 1, its code and its prefix (DER-02 §3 suppress_rule; the example of ApplySuppressions).
func TestSuppressionOrder(t *testing.T) {
	fs := []report.Finding{finding("mem.alloc_churn", "a.F", 1)}
	ss := []Suppression{
		{Code: "mem.alloc_churn", FunctionPrefix: "a.", Reason: "primeira"},
		{Code: "mem.alloc_churn", Reason: "segunda"},
	}
	_, sup := ApplySuppressions(fs, ss)
	if len(sup) != 1 || sup[0].SuppressReason != "primeira" {
		t.Fatalf("suppressed = %+v, want the reason of the first rule", sup)
	}
	if want := "regra 1: mem.alloc_churn a."; sup[0].SuppressRule != want {
		t.Fatalf("Rule = %q, want %q", sup[0].SuppressRule, want)
	}
}

// TestSuppressionRuleNumber checks that a rule that is not the first names itself by its own position: the second rule,
// with an empty prefix, gives "regra 2: mem.alloc_churn" once the trailing space is trimmed.
func TestSuppressionRuleNumber(t *testing.T) {
	fs := []report.Finding{finding("mem.alloc_churn", "a.F", 1)}
	ss := []Suppression{
		{Code: "mem.alloc_churn", FunctionPrefix: "b.", Reason: "outra"},
		{Code: "mem.alloc_churn", Reason: "segunda"},
	}
	_, sup := ApplySuppressions(fs, ss)
	if len(sup) != 1 || sup[0].SuppressRule != "regra 2: mem.alloc_churn" {
		t.Fatalf("suppressed = %+v, want rule regra 2: mem.alloc_churn", sup)
	}
}

// TestNoRuleKeepsEverything: without rules the findings come back unchanged, with no reason and no rule.
func TestNoRuleKeepsEverything(t *testing.T) {
	fs := []report.Finding{finding("mem.alloc_churn", "a.F", 1)}
	kept, sup := ApplySuppressions(fs, nil)
	if len(kept) != 1 || len(sup) != 0 || kept[0].SuppressRule != "" || kept[0].SuppressReason != "" {
		t.Fatalf("kept = %+v, suppressed = %+v; want the finding alone", kept, sup)
	}
}
