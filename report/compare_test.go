// File compare_test.go checks the comparison of two reports (RFC-0010 §5 R8, §9 T6): the four marks, the tolerance,
// the direction of a measurement, the key that ignores the line, the profiles missing from the head, and the
// guarantee that Compare never changes its arguments.

package report

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

// cmpFinding returns a valid finding at function fn and line line, with one evidence of metric "m" whose value is v
// and whose threshold is thr. The code is "cpu.hot_path" and the profile is cpu.
func cmpFinding(fn string, line int, sev Severity, v, thr float64) Finding {
	f := validFinding()
	f.Code = "cpu.hot_path"
	f.Severity = sev
	f.Profile = string(KindCPU)
	f.Location = Location{Function: fn, Package: "pkg", File: "pkg/" + fn + ".go", Line: line}
	f.Evidence = []Evidence{{Metric: "m", Value: v, Unit: "ratio", Threshold: thr}}
	return f
}

// cmpReport returns a valid report that holds the given findings and the cpu profile.
func cmpReport(findings ...Finding) *Report {
	r := validReport()
	r.Findings = findings
	return r
}

// TestFourMarks is T6 of RFC-0010 §9: a worse, a better, a new and a resolved finding in one comparison.
func TestFourMarks(t *testing.T) {
	base := cmpReport(
		cmpFinding("A", 1, SeverityMedium, 10, 5),
		cmpFinding("B", 1, SeverityMedium, 10, 5),
		cmpFinding("C", 1, SeverityMedium, 10, 5),
	)
	head := cmpReport(
		cmpFinding("A", 1, SeverityMedium, 20, 5),
		cmpFinding("B", 1, SeverityMedium, 5, 5),
		cmpFinding("D", 1, SeverityMedium, 10, 5),
	)
	got, d := Compare(base, head, 0.10)
	if d == nil {
		t.Fatal("Diff is nil with a base")
	}
	marks := map[string]Mark{}
	for _, f := range got.Findings {
		marks[f.Location.Function] = f.Compare
	}
	if marks["A"] != MarkWorse || marks["B"] != MarkBetter || marks["D"] != MarkNew {
		t.Fatalf("marks = %v, want A worse, B better, D new", marks)
	}
	if len(d.Resolved) != 1 || d.Resolved[0].Location.Function != "C" {
		t.Fatalf("Resolved = %v, want C", d.Resolved)
	}
	want := map[Mark]int{MarkNew: 1, MarkWorse: 1, MarkBetter: 1, MarkResolved: 1}
	if !reflect.DeepEqual(d.Counts, want) {
		t.Fatalf("Counts = %v, want %v", d.Counts, want)
	}
}

// TestUnchangedNoMark: the same value gives no mark and an empty Diff.
func TestUnchangedNoMark(t *testing.T) {
	base := cmpReport(cmpFinding("A", 1, SeverityMedium, 10, 5))
	head := cmpReport(cmpFinding("A", 1, SeverityMedium, 10, 5))
	got, d := Compare(base, head, 0.10)
	if got.Findings[0].Compare != "" {
		t.Fatalf("mark = %q, want none", got.Findings[0].Compare)
	}
	if len(d.Counts) != 0 || len(d.Resolved) != 0 {
		t.Fatalf("Diff = %+v, want empty", d)
	}
}

// TestTolerance: a variation of 9% is inside the tolerance of 10%; 11% in either direction is a mark.
func TestTolerance(t *testing.T) {
	base := cmpReport(cmpFinding("A", 1, SeverityMedium, 100, 50))
	cases := []struct {
		v    float64
		want Mark
	}{
		{109, ""},
		{111, MarkWorse},
		{89, MarkBetter},
	}
	for _, c := range cases {
		head := cmpReport(cmpFinding("A", 1, SeverityMedium, c.v, 50))
		got, _ := Compare(base, head, 0.10)
		if got.Findings[0].Compare != c.want {
			t.Errorf("value %v: mark = %q, want %q", c.v, got.Findings[0].Compare, c.want)
		}
	}
}

// TestSeverityWins: the same value with a higher severity is worse; the severity prevails over the value.
func TestSeverityWins(t *testing.T) {
	base := cmpReport(cmpFinding("A", 1, SeverityMedium, 10, 5))
	head := cmpReport(cmpFinding("A", 1, SeverityHigh, 10, 5))
	got, _ := Compare(base, head, 0.10)
	if got.Findings[0].Compare != MarkWorse {
		t.Fatalf("mark = %q, want worse", got.Findings[0].Compare)
	}
}

// TestDirection: utilization is worse when it falls. The base value is below its threshold, so a fall is worse.
func TestDirection(t *testing.T) {
	base := cmpReport(cmpFinding("A", 1, SeverityMedium, 0.2, 0.5))
	down := cmpReport(cmpFinding("A", 1, SeverityMedium, 0.1, 0.5))
	up := cmpReport(cmpFinding("A", 1, SeverityMedium, 0.3, 0.5))
	if got, _ := Compare(base, down, 0.10); got.Findings[0].Compare != MarkWorse {
		t.Errorf("fall: mark = %q, want worse", got.Findings[0].Compare)
	}
	if got, _ := Compare(base, up, 0.10); got.Findings[0].Compare != MarkBetter {
		t.Errorf("rise: mark = %q, want better", got.Findings[0].Compare)
	}
}

// TestKeyIgnoresLine: the same code, function and file at lines 40 and 44 are the same problem (RFC-0010 §5 R8).
func TestKeyIgnoresLine(t *testing.T) {
	a := cmpFinding("A", 40, SeverityMedium, 10, 5)
	b := cmpFinding("A", 44, SeverityMedium, 10, 5)
	if Key(a) != Key(b) {
		t.Fatalf("Key changes with the line: %q != %q", Key(a), Key(b))
	}
	got, d := Compare(cmpReport(a), cmpReport(b), 0.10)
	if len(d.Counts) != 0 || len(d.Resolved) != 0 {
		t.Fatalf("line change became new or resolved: %+v", d)
	}
	if got.Findings[0].Compare != "" {
		t.Fatalf("mark = %q, want none", got.Findings[0].Compare)
	}
}

// TestKeyDistinguishesFunction: the same code in two functions is two problems.
func TestKeyDistinguishesFunction(t *testing.T) {
	if Key(cmpFinding("A", 1, SeverityMedium, 1, 1)) == Key(cmpFinding("B", 1, SeverityMedium, 1, 1)) {
		t.Fatal("Key is the same for two functions")
	}
	_, d := Compare(cmpReport(cmpFinding("A", 1, SeverityMedium, 1, 1)), cmpReport(cmpFinding("B", 1, SeverityMedium, 1, 1)), 0.10)
	if d.Counts[MarkNew] != 1 || d.Counts[MarkResolved] != 1 {
		t.Fatalf("Counts = %v, want one new and one resolved", d.Counts)
	}
}

// TestDifferentProfiles: a heap problem in the base and no heap profile in the head is not resolved; the Diff names
// the profile that is missing.
func TestDifferentProfiles(t *testing.T) {
	heap := cmpFinding("H", 1, SeverityMedium, 10, 5)
	heap.Code = "mem.heap_leak"
	heap.Profile = string(KindHeap)
	base := cmpReport(heap)
	head := cmpReport()
	head.Profiles = []ProfileSummary{{Kind: KindCPU}}
	_, d := Compare(base, head, 0.10)
	if len(d.Resolved) != 0 {
		t.Fatalf("Resolved = %v, want none: the head did not collect heap", d.Resolved)
	}
	if !slices.Contains(d.MissingProfiles, KindHeap) {
		t.Fatalf("MissingProfiles = %v, want heap", d.MissingProfiles)
	}
}

// TestCompareDoesNotMutate: base and head are equal before and after, and the result is another instance.
func TestCompareDoesNotMutate(t *testing.T) {
	build := func() (*Report, *Report) {
		return cmpReport(cmpFinding("A", 1, SeverityMedium, 10, 5), cmpFinding("B", 1, SeverityMedium, 10, 5)),
			cmpReport(cmpFinding("A", 1, SeverityMedium, 20, 5), cmpFinding("C", 1, SeverityHigh, 10, 5))
	}
	base, head := build()
	wantBase, wantHead := build()
	got, _ := Compare(base, head, 0.10)
	if !reflect.DeepEqual(base, wantBase) {
		t.Fatal("Compare changed base")
	}
	if !reflect.DeepEqual(head, wantHead) {
		t.Fatal("Compare changed head")
	}
	if got == head {
		t.Fatal("result is the head instance, want a copy")
	}
}

// TestCompareDeterministic: the resolved list keeps the order of the base list, and the JSON is the same in 20 runs.
func TestCompareDeterministic(t *testing.T) {
	base := cmpReport(cmpFinding("C", 1, SeverityMedium, 1, 1), cmpFinding("A", 1, SeverityMedium, 1, 1), cmpFinding("B", 1, SeverityMedium, 1, 1))
	head := cmpReport(cmpFinding("Z", 1, SeverityMedium, 1, 1))
	_, d := Compare(base, head, 0.10)
	var order []string
	for _, f := range d.Resolved {
		order = append(order, f.Location.Function)
	}
	if !slices.Equal(order, []string{"C", "A", "B"}) {
		t.Fatalf("Resolved order = %v, want the base order", order)
	}
	first, err := json.Marshal(mustCompare(t, base, head))
	if err != nil {
		t.Fatal(err)
	}
	for i := range 20 {
		again, err := json.Marshal(mustCompare(t, base, head))
		if err != nil {
			t.Fatal(err)
		}
		if string(again) != string(first) {
			t.Fatalf("run %d: JSON differs", i)
		}
	}
}

// mustCompare returns the compared head with the default tolerance, for the determinism test.
func mustCompare(t *testing.T, base, head *Report) *Report {
	t.Helper()
	got, _ := Compare(base, head, 0.10)
	return got
}

// TestNilBase: without a base, the result is a copy of head with no mark, and the Diff is nil.
func TestNilBase(t *testing.T) {
	head := cmpReport(cmpFinding("A", 1, SeverityMedium, 10, 5))
	got, d := Compare(nil, head, 0.10)
	if d != nil {
		t.Fatalf("Diff = %+v, want nil", d)
	}
	if got == head || got.Findings[0].Compare != "" {
		t.Fatalf("result = %+v, want a copy of head without marks", got.Findings)
	}
}

// TestCompareEdges covers the branches of markOf: a severity that falls is better, a head without evidence or with
// another metric gets no value mark, and a base of zero moves by an infinite relative change.
func TestCompareEdges(t *testing.T) {
	base := cmpReport(cmpFinding("A", 1, SeverityHigh, 10, 5))
	if got, _ := Compare(base, cmpReport(cmpFinding("A", 1, SeverityMedium, 10, 5)), 0.10); got.Findings[0].Compare != MarkBetter {
		t.Errorf("severity fall: mark = %q, want better", got.Findings[0].Compare)
	}
	noEvidence := cmpFinding("A", 1, SeverityHigh, 10, 5)
	noEvidence.Evidence = nil
	if got, _ := Compare(base, cmpReport(noEvidence), 0.10); got.Findings[0].Compare != "" {
		t.Errorf("no evidence: mark = %q, want none", got.Findings[0].Compare)
	}
	otherMetric := cmpFinding("A", 1, SeverityHigh, 99, 5)
	otherMetric.Evidence[0].Metric = "outra"
	if got, _ := Compare(base, cmpReport(otherMetric), 0.10); got.Findings[0].Compare != "" {
		t.Errorf("other metric: mark = %q, want none", got.Findings[0].Compare)
	}
	zero := cmpReport(cmpFinding("A", 1, SeverityMedium, 0, 0))
	if got, _ := Compare(zero, cmpReport(cmpFinding("A", 1, SeverityMedium, 5, 0)), 0.10); got.Findings[0].Compare != MarkWorse {
		t.Errorf("rise from zero: mark = %q, want worse", got.Findings[0].Compare)
	}
	if got, _ := Compare(zero, cmpReport(cmpFinding("A", 1, SeverityMedium, 0, 0)), 0.10); got.Findings[0].Compare != "" {
		t.Errorf("zero to zero: mark = %q, want none", got.Findings[0].Compare)
	}
}

// TestCloneIsDeep: the flame tree, the profile tops and the evidence of the result share no memory with head, and a nil
// profile list stays nil.
func TestCloneIsDeep(t *testing.T) {
	head := cmpReport(cmpFinding("A", 1, SeverityMedium, 1, 1))
	head.Profiles = []ProfileSummary{{
		Kind:    KindCPU,
		TopFlat: []FuncStat{{Function: "f", Value: 1}},
		Flame:   &FlameNode{Function: "root", Children: []*FlameNode{{Function: "leaf"}, nil}},
	}}
	got, _ := Compare(nil, head, 0.10)
	got.Profiles[0].Flame.Children[0].Function = "changed"
	got.Profiles[0].TopFlat[0].Value = 9
	got.Findings[0].Evidence[0].Value = 9
	if head.Profiles[0].Flame.Children[0].Function != "leaf" || head.Profiles[0].TopFlat[0].Value != 1 || head.Findings[0].Evidence[0].Value != 1 {
		t.Fatal("the copy shares memory with head")
	}
	head.Profiles = nil
	if got, _ := Compare(nil, head, 0.10); got.Profiles != nil {
		t.Fatalf("nil profiles became %v", got.Profiles)
	}
}

// TestDuplicatesInHead: two findings of the head with the same Key are each marked against the first finding of the base with
// that key, and the base findings that repeat a key resolve once.
func TestDuplicatesInHead(t *testing.T) {
	base := cmpReport(
		cmpFinding("A", 1, SeverityMedium, 10, 5),
		cmpFinding("A", 9, SeverityMedium, 1, 5),
		cmpFinding("Z", 1, SeverityMedium, 10, 5),
		cmpFinding("Z", 2, SeverityMedium, 10, 5),
	)
	head := cmpReport(
		cmpFinding("A", 1, SeverityMedium, 20, 5),
		cmpFinding("A", 3, SeverityMedium, 20, 5),
	)
	got, d := Compare(base, head, 0.10)
	for i, f := range got.Findings {
		if f.Compare != MarkWorse {
			t.Errorf("finding %d: mark %q, want worse (first base finding of the key has value 10)", i, f.Compare)
		}
	}
	if len(d.Resolved) != 1 || d.Counts[MarkResolved] != 1 {
		t.Errorf("Resolved = %d, Counts = %v, want one resolved for the repeated key of the base", len(d.Resolved), d.Counts)
	}
}
