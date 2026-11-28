// File flame.go lays out the flame graph of RFC-0010 §5 R4 for the page: it walks the aggregated tree of a profile
// (report.FlameNode, built by analysis.BuildFlame) breadth first, turns each node into a rectangle in whole pixels, and gives
// the rectangles to templates/flame.svg.tmpl, which writes the SVG with html/template (§7). The graph has no script and loads
// nothing (ADR-0009).

package html

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// Defaults of the flame graph thresholds (ADR-0013); the values in use come from the Report, as for html.max_html_bytes.
const (
	flameDefaultWidth    = 1200
	flameDefaultMinShare = 0.005
	flameDefaultMaxDepth = 64
)

// flameCut is the name of the node that holds the stacks cut at the depth limit (analysis.BuildFlame).
const flameCut = "…"

// Layout constants. They are not thresholds: they only give the size of a row and of a label.
const (
	flameRowHeight = 20 // px per row of the graph
	flameCharWidth = 7  // px per character of a label, an estimate for a 12 px font
	flameLabelPad  = 3  // px between the left edge of a rect and its label
	// flameMaxRects is the budget of rectangles per profile: a graph past it is cut by rows, breadth first, so the SVG stays
	// under 512 KiB (RFC-0010 §5 R9, T4). shortcut: a budget of count, not of bytes; raise it when a profile needs more detail.
	flameMaxRects = 1500
	// flameCutDepth and flameCutShare are the limits of a reduced page (RFC-0010 §5 R9): fewer rows, and only the wider nodes.
	flameCutDepth = 16
	flameCutShare = 0.02
)

// init declares the thresholds of the graph (ADR-0013), so the appendix lists them and a session can change them.
func init() {
	detector.DeclareThreshold("html.flame_min_share", flameDefaultMinShare, "ratio", detector.Domain{Min: 0, Max: 1})
	detector.DeclareThreshold("html.flame_max_depth", flameDefaultMaxDepth, "frames", detector.Domain{Min: 1, Max: math.Inf(1)})
	detector.DeclareThreshold("html.flame_width", flameDefaultWidth, "px", detector.Domain{Min: 200, Max: 4000})
}

// flameOpts are the choices of one graph: its width in px, the height of a row, the smallest share of the width that is
// drawn, the deepest row, and the language and unit of the titles.
type flameOpts struct {
	Width, RowHeight int
	MinShare         float64
	MaxDepth         int
	Lang, Unit       string
}

// flameRect is one node of the graph in whole pixels: its box, its label and its title, and the class of its origin (RFC-0010
// §5 R3: the origin is also in the title, not only in the color). node is the tree node, for the tests.
type flameRect struct {
	X, Y, W, H     float64
	LabelX, LabelY float64
	Label, Title   string
	Class          string
	Function       string
	node           *report.FlameNode
}

// flameItem is a node waiting to be laid out: its span in px before rounding, and its depth (the root is 0).
type flameItem struct {
	node       *report.FlameNode
	start, end float64
	depth      int
}

// flameLayout returns the rectangles of the graph of root in breadth-first order. The root is not drawn; its children are the
// first row. A node takes the share of its parent's span that its value gives, and positions are rounded to whole pixels at
// each boundary, so the children of a node always lie inside it and their widths add up to no more than its width. A node
// under MinShare of the width is not drawn, and neither are the nodes below MaxDepth rows or past the budget flameMaxRects.
// It returns nil when root is nil or has no value.
func flameLayout(root *report.FlameNode, o flameOpts) []flameRect {
	if root == nil || root.Value <= 0 {
		return nil
	}
	width := float64(o.Width)
	total := root.Value
	minWidth := o.MinShare * width
	var rects []flameRect
	queue := []flameItem{{node: root, start: 0, end: width}}
	for len(queue) > 0 && len(rects) < flameMaxRects {
		it := queue[0]
		queue = queue[1:]
		depth := it.depth + 1
		if depth > o.MaxDepth {
			continue
		}
		x := it.start
		for _, c := range it.node.Children {
			if len(rects) >= flameMaxRects {
				break
			}
			end := min(x+float64(c.Value)*width/float64(total), it.end)
			start := x
			x = end
			if end-start < minWidth || end <= start {
				continue
			}
			x0, x1 := math.Round(start), math.Round(end)
			if x1 <= x0 {
				continue
			}
			rects = append(rects, flameRectOf(c, o, depth, x0, x1-x0, total))
			queue = append(queue, flameItem{node: c, start: start, end: end, depth: depth})
		}
	}
	return rects
}

// flameRectOf builds the rectangle of node n at row depth, from x0 with width w, in pixels; total is the value of the root, over
// which the share of the title is taken.
func flameRectOf(n *report.FlameNode, o flameOpts, depth int, x0, w float64, total int64) flameRect {
	y := float64(depth-1) * float64(o.RowHeight)
	fn := xmlText(n.Function)
	label := flameLabel(fn, w)
	return flameRect{
		X: x0, Y: y, W: w, H: float64(o.RowHeight),
		LabelX: x0 + flameLabelPad, LabelY: y + float64(o.RowHeight) - 6,
		Label:    label,
		Title:    flameTitle(o, n, total),
		Class:    flameClass(n),
		Function: fn,
		node:     n,
	}
}

// flameTitle writes the title of a node: the function, its file and line, the value in the unit of the profile, its share of
// the whole profile, and the origin in words (RFC-0010 §5 R3).
func flameTitle(o flameOpts, n *report.FlameNode, total int64) string {
	loc := xmlText(n.Function)
	if n.File != "" {
		loc += " (" + xmlText(where(n.File, n.Line)) + ")"
	}
	val := measured(o.Lang, report.Evidence{Value: float64(n.Value), Unit: o.Unit})
	share := report.FormatPercent(o.Lang, float64(n.Value)/float64(total))
	return fmt.Sprintf("%s — %s, %s — %s", loc, val, share, flameOriginLabel(o.Lang, n.Origin))
}

// xmlText replaces the characters that XML 1.0 does not allow, the control characters but tab, line feed and carriage return,
// and the noncharacters U+FFFE and U+FFFF, with U+FFFD. Invalid UTF-8 already reads as U+FFFD, so the SVG stays well-formed
// whatever the profile holds; html/template escapes the markup characters, but not these (RFC-0010 §5 R4).
func xmlText(s string) string {
	return strings.Map(func(r rune) rune {
		if (r < 0x20 && r != '\t' && r != '\n' && r != '\r') || r == 0xFFFE || r == 0xFFFF {
			return utf8.RuneError
		}
		return r
	}, s)
}

// flameOriginLabel returns the origin of a frame in words in lang. An empty origin, which the profile did not classify, has
// its own word.
func flameOriginLabel(lang, origin string) string {
	if origin == "" {
		return T(lang, "flame.origin.none")
	}
	return T(lang, "flame.origin."+origin)
}

// flameClass returns the CSS class of node n: gs-f-user, gs-f-dependency, gs-f-stdlib or gs-f-runtime by its origin. The cut
// node "…" has gs-f-cut whatever its origin, and a frame without origin gs-f-none.
func flameClass(n *report.FlameNode) string {
	switch {
	case n.Function == flameCut:
		return "gs-f-cut"
	case n.Origin == "":
		return "gs-f-none"
	}
	return "gs-f-" + n.Origin
}

// flameLabel returns the function name cut to the number of characters that fit in w px, with "…" at the end when it is cut.
// A rect too narrow for two characters has no label.
func flameLabel(fn string, w float64) string {
	n := int((w - 2*flameLabelPad) / flameCharWidth)
	if n < 2 {
		return ""
	}
	if utf8.RuneCountInString(fn) <= n {
		return fn
	}
	return string([]rune(fn)[:n-1]) + "…"
}

// flameData is the data of templates/flame.svg.tmpl.
type flameData struct {
	W, H  float64
	Label string
	Rects []flameRect
}

// flameDataOf returns the data of the SVG of the graph of root, or nil when there is nothing to draw.
func flameDataOf(root *report.FlameNode, o flameOpts) *flameData {
	rects := flameLayout(root, o)
	if len(rects) == 0 {
		return nil
	}
	rows := 0
	for _, r := range rects {
		rows = max(rows, int(r.Y)/o.RowHeight+1)
	}
	// Classic orientation (Gregg): the root row at the bottom, the leaves up. flameLayout puts the root row at y 0.
	h := float64(rows * o.RowHeight)
	for i := range rects {
		rects[i].Y = h - rects[i].Y - float64(o.RowHeight)
		rects[i].LabelY = rects[i].Y + float64(o.RowHeight) - 6
	}
	return &flameData{W: float64(o.Width), H: h, Label: T(o.Lang, "flame.title"), Rects: rects}
}

// flameSVG writes the SVG of the graph of root to w, from the template flame.svg.tmpl. A tree with nothing to draw writes
// nothing. Every name of the profile reaches the SVG through a template action, so it is escaped (RFC-0010 §7).
func flameSVG(w io.Writer, root *report.FlameNode, o flameOpts) error {
	d := flameDataOf(root, o)
	if d == nil {
		return nil
	}
	return pageTemplates.ExecuteTemplate(w, "flame.svg.tmpl", d)
}

// flameFor returns the data of the graph of the profile pr for the page, with the limits of the Report r. cut reduces the graph
// (RFC-0010 §5 R9). A profile without a tree has no graph: nil. The page writes it with {{template "flame.svg.tmpl"}}, so the
// names of the profile are escaped by the template (§7).
func flameFor(lang string, r *report.Report, pr report.ProfileSummary, cut bool) *flameData {
	if pr.Flame == nil {
		return nil
	}
	o := flameOptsFor(lang, r.Thresholds, cut)
	if def, _, ok := defaultSample(pr); ok {
		o.Unit = def.Unit
	}
	return flameDataOf(pr.Flame, o)
}

// flameOptsFor returns the options of the graph from the thresholds of the Report in. With cut, the graph has at most
// flameCutDepth rows and draws only the nodes of at least flameCutShare of the width (RFC-0010 §5 R9).
func flameOptsFor(lang string, in map[string]float64, cut bool) flameOpts {
	o := flameOpts{
		Width:     int(thresholdOr(in, "html.flame_width", flameDefaultWidth)),
		RowHeight: flameRowHeight,
		MinShare:  thresholdOr(in, "html.flame_min_share", flameDefaultMinShare),
		MaxDepth:  int(thresholdOr(in, "html.flame_max_depth", flameDefaultMaxDepth)),
		Lang:      lang,
	}
	if cut {
		o.MinShare = max(o.MinShare, flameCutShare)
		o.MaxDepth = min(o.MaxDepth, flameCutDepth)
	}
	return o
}

// thresholdOr returns the value of name in in, or def when in does not carry it.
func thresholdOr(in map[string]float64, name string, def float64) float64 {
	if v, ok := in[name]; ok {
		return v
	}
	return def
}

// formatNum writes a coordinate of the SVG in the shortest exact form, without an exponent.
func formatNum(x float64) string {
	return strconv.FormatFloat(x, 'f', -1, 64)
}

// anyFlame reports whether some profile of r has a tree, which is when the reduced page warns about the graph.
func anyFlame(r *report.Report) bool {
	for _, p := range r.Profiles {
		if p.Flame != nil {
			return true
		}
	}
	return false
}
