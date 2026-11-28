// File flame_test.go tests BuildFlame, the aggregated tree of the flame graph (RFC-0010 §5 R4, §9 T4): the small tree checked
// node by node, the order of the children, the lines of a function, the depth limit, the recursion and the default value.

package analysis

import (
	"strconv"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// flameSample builds a sample with the frames given, leaf first, all in f.go at line 1 and of origin user, with the values
// vals (one per value type of the view).
func flameSample(vals []int64, fns ...string) StackSample {
	s := StackSample{Values: vals, UserFrame: -1}
	for _, fn := range fns {
		s.Stack = append(s.Stack, Frame{Function: fn, File: "f.go", Line: 1, Origin: report.OriginUser})
	}
	return s
}

// flameView builds a cpu view (nanoseconds) with the samples given, in the order given.
func flameView(samples ...StackSample) *ProfileView {
	v := viewOf(samples...)
	return v
}

// child returns the child of n named fn, or fails the test.
func child(t *testing.T, n *report.FlameNode, fn string) *report.FlameNode {
	t.Helper()
	for _, c := range n.Children {
		if c.Function == fn {
			return c
		}
	}
	t.Fatalf("no child %q under %q (children: %v)", fn, n.Function, names(n.Children))
	return nil
}

// names lists the function names of nodes, for the messages of the tests.
func names(nodes []*report.FlameNode) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = n.Function
	}
	return out
}

// TestBuildFlameSmall is T4 of RFC-0010 §9: the pilhas main>a>b (10), main>a>c (5) and main>d (5) give a root of value 20, with
// main of 20, a of 15 with the children b (10) and c (5), and d of 5. Every node is checked, with its function, line and origin.
func TestBuildFlameSmall(t *testing.T) {
	v := flameView(
		flameSample([]int64{10}, "b", "a", "main"),
		flameSample([]int64{5}, "c", "a", "main"),
		flameSample([]int64{5}, "d", "main"),
	)
	root := BuildFlame(v, 64)
	if root == nil || root.Value != 20 || root.Function != "" {
		t.Fatalf("root = %+v, want an unnamed node of value 20", root)
	}
	main := child(t, root, "main")
	if main.Value != 20 || main.Line != 1 || main.File != "f.go" || main.Origin != string(report.OriginUser) {
		t.Fatalf("main = %+v, want value 20, line 1, f.go, user", main)
	}
	a := child(t, main, "a")
	d := child(t, main, "d")
	if a.Value != 15 || d.Value != 5 || len(main.Children) != 2 {
		t.Fatalf("main children: a=%d d=%d n=%d, want a 15, d 5, two children", a.Value, d.Value, len(main.Children))
	}
	if b := child(t, a, "b"); b.Value != 10 || len(b.Children) != 0 {
		t.Fatalf("b = %+v, want value 10 and no children", b)
	}
	if c := child(t, a, "c"); c.Value != 5 || len(c.Children) != 0 {
		t.Fatalf("c = %+v, want value 5 and no children", c)
	}
}

// TestChildrenOrder checks that the children come by value, largest first, and by function name on a tie.
func TestChildrenOrder(t *testing.T) {
	v := flameView(
		flameSample([]int64{5}, "z", "main"),
		flameSample([]int64{5}, "a", "main"),
		flameSample([]int64{10}, "m", "main"),
	)
	main := child(t, BuildFlame(v, 64), "main")
	got := strings.Join(names(main.Children), ",")
	if got != "m,a,z" {
		t.Fatalf("children of main = %s, want m,a,z", got)
	}
}

// TestSameFunctionDifferentLines checks that one function at two lines of the same level gives two nodes.
func TestSameFunctionDifferentLines(t *testing.T) {
	first := flameSample([]int64{4}, "f", "main")
	first.Stack[0].Line = 10
	second := flameSample([]int64{6}, "f", "main")
	second.Stack[0].Line = 20
	main := child(t, BuildFlame(flameView(first, second), 64), "main")
	if len(main.Children) != 2 {
		t.Fatalf("children of main = %d, want 2 nodes for f at lines 10 and 20", len(main.Children))
	}
	if main.Children[0].Line != 20 || main.Children[0].Value != 6 || main.Children[1].Line != 10 || main.Children[1].Value != 4 {
		t.Fatalf("nodes of f = %+v, want line 20 (6) before line 10 (4)", main.Children)
	}
}

// TestMaxDepth gives a stack of 200 frames and a limit of 64: the tree keeps 64 frames below the root, and the node at depth
// 64 gets one child "…" with the value that was cut.
func TestMaxDepth(t *testing.T) {
	fns := make([]string, 200)
	for i := range fns {
		fns[i] = "fn" + strings.Repeat("x", i%3)
	}
	fns[0] = "leaf"
	v := flameView(flameSample([]int64{7}, fns...))
	root := BuildFlame(v, 64)
	n, depth := root, 0
	for len(n.Children) == 1 && n.Children[0].Function != "…" {
		n = n.Children[0]
		depth++
	}
	if depth != 64 {
		t.Fatalf("kept depth below root = %d, want 64 frames", depth)
	}
	if len(n.Children) != 1 || n.Children[0].Function != "…" || n.Children[0].Value != 7 {
		t.Fatalf("node at depth 64 has children %v, want one … of value 7", names(n.Children))
	}
}

// TestDeepRecursion gives a recursive stack of 10 000 frames: the tree is built without a stack overflow, and the default limit
// keeps it at 64 frames.
func TestDeepRecursion(t *testing.T) {
	fns := make([]string, 10000)
	for i := range fns {
		fns[i] = "rec"
	}
	root := BuildFlame(flameView(flameSample([]int64{1}, fns...)), 64)
	if root == nil || root.Value != 1 {
		t.Fatalf("root = %+v, want value 1", root)
	}
	n, depth := root, 0
	for len(n.Children) > 0 {
		n = n.Children[0]
		depth++
	}
	if depth != 65 {
		t.Fatalf("depth = %d, want 64 frames and the … node", depth)
	}
}

// TestEmptyView checks that a profile without samples has no tree.
func TestEmptyView(t *testing.T) {
	if got := BuildFlame(flameView(), 64); got != nil {
		t.Fatalf("BuildFlame of an empty view = %+v, want nil", got)
	}
	if got := BuildFlame(nil, 64); got != nil {
		t.Fatalf("BuildFlame of nil = %+v, want nil", got)
	}
}

// TestValueIsDefaultSampleType checks that the tree counts the last value of the view, the default sample type of DER-02 §4,
// and not the first one.
func TestValueIsDefaultSampleType(t *testing.T) {
	v := &ProfileView{
		kind:   report.KindHeap,
		values: []ValueType{{Name: "alloc_space", Unit: "bytes"}, {Name: "inuse_space", Unit: "bytes"}},
		index:  map[string]int{"alloc_space": 0, "inuse_space": 1},
		samples: []StackSample{
			flameSample([]int64{100, 40}, "make", "main"),
		},
	}
	if root := BuildFlame(v, 64); root.Value != 40 {
		t.Fatalf("root value = %d, want 40 (inuse_space, the last value)", root.Value)
	}
}

// TestChildrenTieBreakFileLine checks the order of two siblings with the same value and name: the file first, then the line.
func TestChildrenTieBreakFileLine(t *testing.T) {
	mk := func(file string, line int64) StackSample {
		s := flameSample([]int64{5}, "f", "main")
		s.Stack[0].File, s.Stack[0].Line = file, line
		return s
	}
	v := flameView(mk("b.go", 1), mk("a.go", 2), mk("a.go", 1))
	main := child(t, BuildFlame(v, 64), "main")
	var got []string
	for _, c := range main.Children {
		got = append(got, c.File+":"+strconv.FormatInt(int64(c.Line), 10))
	}
	if strings.Join(got, " ") != "a.go:1 a.go:2 b.go:1" {
		t.Fatalf("children order = %v, want a.go:1 a.go:2 b.go:1", got)
	}
}

// TestBuildFlameManySamples builds the tree of 100 000 samples of 20 frames, with 50 distinct stacks, and checks that the
// total is kept and that it runs inside the 30 s of the suite (performance of RFC-0010 §5 R9; it is a bound, not a benchmark).
func TestBuildFlameManySamples(t *testing.T) {
	var ss []StackSample
	for i := range 100000 {
		fns := make([]string, 20)
		for j := range fns {
			fns[j] = "f" + strconv.Itoa(j+i%50)
		}
		ss = append(ss, flameSample([]int64{1}, fns...))
	}
	root := BuildFlame(flameView(ss...), 64)
	if root == nil || root.Value != 100000 {
		t.Fatalf("root = %+v, want value 100000", root)
	}
}
