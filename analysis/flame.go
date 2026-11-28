// File flame.go builds the aggregated tree of the flame graph (RFC-0010 §5 R4): the stacks of a profile, counted by its default
// sample type, merged by function, file and line from the outermost frame down, and cut at a depth limit.

package analysis

import (
	"sort"

	"github.com/fsvxavier/gopherscope/report"
)

// flameCut is the name of the node that holds the value of the stacks cut at the depth limit (RFC-0010 §5 R4).
const flameCut = "…"

// flameKey identifies a node among the children of one parent: the same function at the same file and line is one node, so
// the same function at two lines of one level gives two nodes.
type flameKey struct {
	function, file string
	line           int
}

// flameAgg is a node under construction. Its children are kept in kids, indexed by flameKey, and are copied to node.Children,
// sorted, by finish.
type flameAgg struct {
	node *report.FlameNode
	kids map[flameKey]*flameAgg
}

// child returns the child of a under k, creating it with origin when it is new, and adds val to its value.
func (a *flameAgg) child(k flameKey, origin report.Origin, val int64) *flameAgg {
	if a.kids == nil {
		a.kids = make(map[flameKey]*flameAgg)
	}
	c, ok := a.kids[k]
	if !ok {
		c = &flameAgg{node: &report.FlameNode{Function: k.function, File: k.file, Line: k.line, Origin: string(origin)}}
		a.kids[k] = c
	}
	c.node.Value += val
	return c
}

// BuildFlame returns the aggregated tree of the stacks of v for the flame graph (RFC-0010 §5 R4). The value is the last value
// of v, the default sample type of DER-02 §4; a sample whose value is not positive is left out. Each stack is walked from its
// outermost frame, so a node's value is the sum of the samples that pass through it: the root has the value of the whole
// profile and an empty Function. Below maxDepth frames the stack is cut: the node at depth maxDepth gets one child "…" with
// the value of the cut part. A maxDepth below 1 is taken as 1. The children are sorted by value, largest first, then by
// function, file and line, so the tree is the same on every run. It returns nil when v is nil or has no sample with a positive
// value. The walk is iterative, so a recursive stack of any depth does not overflow the goroutine stack.
//
// Example: the samples main>a>b (10), main>a>c (5) and main>d (5), leaf first, give a root of 20, main of 20, a of 15 with b
// (10) and c (5) under it, and d of 5. With maxDepth 2, a stack of four frames stops at its second frame and gets a "…" child.
func BuildFlame(v *ProfileView, maxDepth int) *report.FlameNode {
	if v == nil || len(v.values) == 0 {
		return nil
	}
	maxDepth = max(maxDepth, 1)
	idx := len(v.values) - 1
	root := &flameAgg{node: &report.FlameNode{}}
	found := false
	for _, s := range v.samples {
		if idx >= len(s.Values) || s.Values[idx] <= 0 {
			continue
		}
		found = true
		val := s.Values[idx]
		root.node.Value += val
		cur := root
		for d := 1; d <= len(s.Stack); d++ {
			if d > maxDepth {
				cur.child(flameKey{function: flameCut}, "", val)
				break
			}
			f := s.Stack[len(s.Stack)-d]
			cur = cur.child(flameKey{function: f.Function, file: f.File, line: int(f.Line)}, f.Origin, val)
		}
	}
	if !found {
		return nil
	}
	return finish(root)
}

// finish copies the children of every node to node.Children, sorted by flameLess, and returns the root node. It walks the tree
// breadth first with a queue, so the depth of the tree does not matter.
func finish(root *flameAgg) *report.FlameNode {
	queue := []*flameAgg{root}
	for len(queue) > 0 {
		a := queue[0]
		queue = queue[1:]
		if len(a.kids) == 0 {
			continue
		}
		nodes := make([]*report.FlameNode, 0, len(a.kids))
		for _, k := range a.kids {
			nodes = append(nodes, k.node)
			queue = append(queue, k)
		}
		sort.Slice(nodes, func(i, j int) bool { return flameLess(nodes[i], nodes[j]) })
		a.node.Children = nodes
	}
	return root.node
}

// flameLess orders two siblings: the larger value first, then the function name, the file and the line. Two siblings never
// share all four, so the order is total and the tree does not depend on map iteration.
func flameLess(a, b *report.FlameNode) bool {
	if a.Value != b.Value {
		return a.Value > b.Value
	}
	if a.Function != b.Function {
		return a.Function < b.Function
	}
	if a.File != b.File {
		return a.File < b.File
	}
	return a.Line < b.Line
}
