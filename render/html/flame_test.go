// File flame_test.go checks the flame graph of RFC-0010 §5 R4 and §9 T3 and T4: the geometry of a small tree node by node, the
// widths of the children, the minimum share, the titles and the origin classes, the escaping of the names and the absence
// of script, the size of a large profile (R9), the place of the graph in the page and its print rule.

package html

import (
	"bytes"
	"encoding/xml"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// flameTestOpts are the options of the tests: a 1000 px wide graph, 20 px rows, every node above 0,5 % drawn and 64 levels.
func flameTestOpts() flameOpts {
	return flameOpts{Width: 1000, RowHeight: 20, MinShare: 0.005, MaxDepth: 64, Lang: "en-US", Unit: "nanoseconds"}
}

// fnode builds a node of the tree for the tests.
func fnode(fn string, v int64, origin report.Origin, kids ...*report.FlameNode) *report.FlameNode {
	return &report.FlameNode{Function: fn, File: "f.go", Line: 1, Origin: string(origin), Value: v, Children: kids}
}

// smallTree is the tree of analysis.TestBuildFlameSmall: main>a>b (10), main>a>c (5), main>d (5).
func smallTree() *report.FlameNode {
	return fnode("", 20, "", fnode("main", 20, report.OriginUser,
		fnode("a", 15, report.OriginUser, fnode("b", 10, report.OriginUser), fnode("c", 5, report.OriginUser)),
		fnode("d", 5, report.OriginUser),
	))
}

// rectOf returns the rect of the node with the function name fn, or fails the test.
func rectOf(t *testing.T, rects []flameRect, fn string) flameRect {
	t.Helper()
	for _, r := range rects {
		if r.Function == fn {
			return r
		}
	}
	t.Fatalf("no rect for %q among %d rects", fn, len(rects))
	return flameRect{}
}

// TestFlameSmall is T4: the tree of TestBuildFlameSmall at 1000 px gives x, y and width for each node: main (0, w=1000),
// a (0, 750), d (750, 250), b (0, 500), c (500, 250). The root is not drawn, so main is on the first row.
func TestFlameSmall(t *testing.T) {
	rects := flameLayout(smallTree(), flameTestOpts())
	want := []struct {
		fn      string
		x, y, w float64
	}{
		{"main", 0, 0, 1000},
		{"a", 0, 20, 750},
		{"d", 750, 20, 250},
		{"b", 0, 40, 500},
		{"c", 500, 40, 250},
	}
	if len(rects) != len(want) {
		t.Fatalf("got %d rects, want %d", len(rects), len(want))
	}
	for _, w := range want {
		r := rectOf(t, rects, w.fn)
		if r.X != w.x || r.Y != w.y || r.W != w.w {
			t.Errorf("%s = x %v y %v w %v, want x %v y %v w %v", w.fn, r.X, r.Y, r.W, w.x, w.y, w.w)
		}
	}
}

// TestWidthsConsistent checks, on random trees of a fixed seed, that the drawn children of a node lie inside it and that their
// widths add up to no more than its width, after the rounding of the positions to whole pixels.
func TestWidthsConsistent(t *testing.T) {
	rng := rand.New(rand.NewSource(20260701))
	for trial := range 50 {
		root := randomTree(rng, 5, 100000)
		o := flameTestOpts()
		o.Width, o.MinShare = 1201, 0
		rects := flameLayout(root, o)
		byNode := make(map[*report.FlameNode]flameRect, len(rects))
		for _, r := range rects {
			byNode[r.node] = r
		}
		for _, r := range rects {
			var sum float64
			for _, c := range r.node.Children {
				cr, ok := byNode[c]
				if !ok {
					continue
				}
				sum += cr.W
				if cr.X < r.X || cr.X+cr.W > r.X+r.W {
					t.Fatalf("trial %d: child %s (x %v w %v) outside %s (x %v w %v)", trial, c.Function, cr.X, cr.W, r.Function, r.X, r.W)
				}
			}
			if sum > r.W {
				t.Fatalf("trial %d: children of %s add to %v, more than its width %v", trial, r.Function, sum, r.W)
			}
		}
	}
}

// randomTree builds a tree of depth levels whose children share the value of their parent, split by random weights.
func randomTree(rng *rand.Rand, depth int, v int64) *report.FlameNode {
	n := &report.FlameNode{Function: "f", File: "f.go", Line: rng.Intn(5) + 1, Origin: string(report.OriginUser), Value: v}
	if depth == 0 {
		return n
	}
	k := rng.Intn(4) + 1
	weights := make([]int64, k)
	var total int64
	for i := range weights {
		weights[i] = int64(rng.Intn(5) + 1)
		total += weights[i]
	}
	for i := range weights {
		n.Children = append(n.Children, randomTree(rng, depth-1, v*weights[i]/total))
	}
	return n
}

// TestMinShare checks that a node under 0,5 % of the total width is not drawn, and that its parent keeps the whole width.
func TestMinShare(t *testing.T) {
	root := fnode("", 1000, "", fnode("main", 1000, report.OriginUser,
		fnode("big", 995, report.OriginUser),
		fnode("tiny", 4, report.OriginUser),
	))
	rects := flameLayout(root, flameTestOpts())
	for _, r := range rects {
		if r.Function == "tiny" {
			t.Fatalf("tiny is %v px, under 0,5 %% of 1000 px, and must not be drawn", r.W)
		}
	}
	if m := rectOf(t, rects, "main"); m.W != 1000 {
		t.Fatalf("main width = %v, want 1000", m.W)
	}
}

// TestTitle checks that every rect is in a group whose title gives the function, the file and line, the value, the share and
// the origin in words.
func TestTitle(t *testing.T) {
	var buf bytes.Buffer
	if err := flameSVG(&buf, smallTree(), flameTestOpts()); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if n := strings.Count(out, "<g "); n != 5 {
		t.Fatalf("groups = %d, want one per rect (5)", n)
	}
	if !strings.Contains(out, "<title>main (f.go:1) — ") || !strings.Contains(out, "100%") || !strings.Contains(out, "user") {
		t.Fatalf("titles do not give function, location, share and origin:\n%s", out)
	}
	if !strings.Contains(out, "<g class=\"gs-f-user\"><title>") {
		t.Fatalf("group of a user frame has no title or class:\n%s", out)
	}
}

// TestOriginClass checks the class of each origin, and that the stylesheet gives the user frames a highlight of their own.
func TestOriginClass(t *testing.T) {
	root := fnode("", 4, "", fnode("u", 1, report.OriginUser), fnode("d", 1, report.OriginDependency),
		fnode("s", 1, report.OriginStdlib), fnode("r", 1, report.OriginRuntime))
	o := flameTestOpts()
	o.Width = 4000
	rects := flameLayout(root, o)
	want := map[string]string{"u": "gs-f-user", "d": "gs-f-dependency", "s": "gs-f-stdlib", "r": "gs-f-runtime"}
	for fn, class := range want {
		if got := rectOf(t, rects, fn).Class; got != class {
			t.Errorf("%s class = %q, want %q", fn, got, class)
		}
	}
	if !strings.Contains(styleText, ".gs-f-user") {
		t.Fatal("the stylesheet has no rule for .gs-f-user")
	}
}

// TestFlameEscape is T3: a function named "<script>alert(1)</script>" and a name that tries to close the SVG and open a rect
// with an onload attribute come out escaped, and the SVG is still well-formed XML with no script and no onload attribute.
func TestFlameEscape(t *testing.T) {
	root := fnode("", 2, "", fnode("<script>alert(1)</script>", 1, report.OriginUser),
		fnode(`"/><rect onload="x`, 1, report.OriginUser))
	var buf bytes.Buffer
	if err := flameSVG(&buf, root, flameTestOpts()); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.Contains(out, "<script>") {
		t.Fatalf("the SVG carries a raw <script>:\n%s", out)
	}
	assertWellFormed(t, out)
	for _, bad := range attributesOf(t, out) {
		if strings.HasPrefix(bad, "on") {
			t.Fatalf("the SVG has the attribute %q", bad)
		}
	}
}

// TestNoScript checks that the SVG has no script, no foreignObject, no event attribute and no link to an external resource.
func TestNoScript(t *testing.T) {
	var buf bytes.Buffer
	if err := flameSVG(&buf, smallTree(), flameTestOpts()); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, tag := range []string{"<script", "<foreignObject"} {
		if strings.Contains(out, tag) {
			t.Fatalf("the SVG contains %s", tag)
		}
	}
	for _, attr := range attributesOf(t, out) {
		if strings.HasPrefix(attr, "on") || strings.Contains(attr, "href") || strings.Contains(attr, "src") {
			t.Fatalf("the SVG has the attribute %q", attr)
		}
	}
}

// TestDeterministic renders the small tree twice and compares the bytes with the golden file testdata/flame_small.golden.svg
// (go test -args -update rewrites it).
func TestDeterministic(t *testing.T) {
	var a, b bytes.Buffer
	if err := flameSVG(&a, smallTree(), flameTestOpts()); err != nil {
		t.Fatal(err)
	}
	if err := flameSVG(&b, smallTree(), flameTestOpts()); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Fatal("two renderings of the same tree differ")
	}
	path := filepath.Join("testdata", "flame_small.golden.svg")
	if *update {
		if err := os.WriteFile(path, a.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	golden, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("golden %s: %v (rode com -update)", path, err)
	}
	if !bytes.Equal(golden, a.Bytes()) {
		t.Fatalf("%s differs from the golden file; rode com -update se a mudança for intencional", path)
	}
	if strings.Contains(a.String(), "<script") {
		t.Fatal("the golden SVG has a script")
	}
	assertWellFormed(t, a.String())
}

// TestLargeProfile is T4 and R9. A profile of about 200 000 nodes, with 200 children of 6 px each, stays under 512 KiB. A chain
// tree that could give 12 800 rects is cut at the budget of flameMaxRects, so the size holds.
func TestLargeProfile(t *testing.T) {
	fan := &report.FlameNode{Function: "", Value: 200000}
	for i := range 200 {
		c := fnode("f"+string(rune('a'+i%26)), 1000, report.OriginUser)
		for range 1000 {
			c.Children = append(c.Children, fnode("leaf", 1, report.OriginUser))
		}
		fan.Children = append(fan.Children, c)
	}
	var buf bytes.Buffer
	if err := flameSVG(&buf, fan, flameTestOpts()); err != nil {
		t.Fatal(err)
	}
	if buf.Len() > 512<<10 {
		t.Fatalf("SVG of 200 000 nodes is %d bytes, over 512 KiB", buf.Len())
	}

	chain := &report.FlameNode{Function: "", Value: 200}
	for range 200 {
		c := fnode("chain", 1, report.OriginUser)
		cur := c
		for range 63 {
			next := fnode("chain", 1, report.OriginUser)
			cur.Children = []*report.FlameNode{next}
			cur = next
		}
		chain.Children = append(chain.Children, c)
	}
	o := flameTestOpts()
	o.Width, o.MaxDepth = 1200, 64
	if rects := flameLayout(chain, o); len(rects) != flameMaxRects {
		t.Fatalf("chain gives %d rects, want the budget of %d", len(rects), flameMaxRects)
	}
	buf.Reset()
	if err := flameSVG(&buf, chain, o); err != nil {
		t.Fatal(err)
	}
	if buf.Len() > 512<<10 {
		t.Fatalf("SVG of the chain is %d bytes, over 512 KiB", buf.Len())
	}
}

// TestDeepRecursion renders a chain of 10 000 frames with the limit of 64: the SVG has at most 64 rows and no stack overflow.
func TestDeepRecursion(t *testing.T) {
	root := &report.FlameNode{Value: 1}
	cur := root
	for range 10000 {
		next := fnode("rec", 1, report.OriginUser)
		cur.Children = []*report.FlameNode{next}
		cur = next
	}
	o := flameTestOpts()
	rects := flameLayout(root, o)
	if len(rects) == 0 || len(rects) > 64 {
		t.Fatalf("rects = %d, want between 1 and 64 (one per level)", len(rects))
	}
	var buf bytes.Buffer
	if err := flameSVG(&buf, root, o); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `height="1280"`) && !strings.Contains(buf.String(), `viewBox="0 0 1000 1280"`) {
		t.Fatalf("the SVG is not 64 rows of 20 px:\n%.200s", buf.String())
	}
}

// TestMaxDepthOption checks that a lower limit (html.flame_max_depth) draws only the rows above it.
func TestMaxDepthOption(t *testing.T) {
	o := flameTestOpts()
	o.MaxDepth = 1
	rects := flameLayout(smallTree(), o)
	if len(rects) != 1 || rects[0].Function != "main" {
		t.Fatalf("with MaxDepth 1 the rects are %+v, want main alone", rects)
	}
}

// TestViewBox checks the viewBox and width of the SVG, and that it has role img and the title of the graph in the language.
func TestViewBox(t *testing.T) {
	var buf bytes.Buffer
	if err := flameSVG(&buf, smallTree(), flameTestOpts()); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{`viewBox="0 0 1000 60"`, `width="100%"`, `role="img"`, `aria-label="` + T("en-US", "flame.title") + `"`} {
		if !strings.Contains(out, want) {
			t.Errorf("the SVG lacks %s:\n%.300s", want, out)
		}
	}
}

// TestInPage is the place of the graph in the page: Render puts one SVG in the div.gs-flame of each profile that has a tree,
// and a profile without a tree has an empty div.
func TestInPage(t *testing.T) {
	r := fullReport(t)
	r.Profiles[0].Flame = smallTree()
	var buf bytes.Buffer
	if err := Render(&buf, r, Options{Lang: "en-US"}); err != nil {
		t.Fatal(err)
	}
	page := buf.String()
	if n := strings.Count(page, `class="gs-flame-svg"`); n != 1 {
		t.Fatalf("SVGs in the page = %d, want 1 for the one profile with a tree", n)
	}
	kind := string(r.Profiles[0].Kind)
	if !strings.Contains(page, `<div class="gs-flame" data-kind="`+kind+`"><h4>`+T("en-US", "flame.title")+`</h4><svg`) {
		t.Fatalf("the heading and the SVG are not in the div of profile %s", kind)
	}
	if len(r.Profiles) > 1 && !strings.Contains(page, `data-kind="`+string(r.Profiles[1].Kind)+`"></div>`) {
		t.Fatal("a profile without a tree must have an empty div")
	}
}

// TestRootRowAtBottom is the orientation of the classic flame graph: the outermost frames are in the lowest row, the callees up.
func TestRootRowAtBottom(t *testing.T) {
	d := flameDataOf(smallTree(), flameOpts{Width: 1000, RowHeight: 20, MinShare: 0, MaxDepth: 64, Lang: "en-US"})
	var main, leaf *flameRect
	for i := range d.Rects {
		switch d.Rects[i].Function {
		case "main":
			main = &d.Rects[i]
		case "b":
			leaf = &d.Rects[i]
		}
	}
	if main == nil || leaf == nil || main.Y+main.H != d.H || leaf.Y >= main.Y {
		t.Fatalf("main %+v leaf %+v height %v: the outermost frame must be at the bottom", main, leaf, d.H)
	}
}

// TestPrint checks that the print rule gives the SVG the full width of the page (RFC-0010 §5 R7).
func TestPrint(t *testing.T) {
	i := strings.Index(styleText, "@media print")
	if i < 0 {
		t.Fatal("the stylesheet has no @media print block")
	}
	if !strings.Contains(styleText[i:], ".gs-flame svg") || !strings.Contains(styleText[i:], "width: 100%") {
		t.Fatal("the print block does not give .gs-flame svg a width of 100%")
	}
}

// TestReducedPage is R9 on the page: with a limit of size the page is built again with the graph reduced, and it says so. The
// reduced graph has fewer rects than the full one.
func TestReducedPage(t *testing.T) {
	chain := &report.FlameNode{Value: 200}
	for range 200 {
		c := fnode("chain", 1, report.OriginUser)
		cur := c
		for range 63 {
			next := fnode("chain", 1, report.OriginUser)
			cur.Children = []*report.FlameNode{next}
			cur = next
		}
		chain.Children = append(chain.Children, c)
	}
	r := fullReport(t)
	r.Profiles[0].Flame = chain
	var full, cut bytes.Buffer
	if err := Render(&full, r, Options{Lang: "pt-BR"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(full.String(), "flame graph reduzido") {
		t.Fatal("a page under the limit must not say the graph is reduced")
	}
	r.Thresholds = map[string]float64{"html.max_html_bytes": 1}
	if err := Render(&cut, r, Options{Lang: "pt-BR"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cut.String(), "flame graph reduzido") {
		t.Fatal("the reduced page does not warn about the flame graph")
	}
	if strings.Count(cut.String(), "<rect ") >= strings.Count(full.String(), "<rect ") {
		t.Fatal("the reduced page has no fewer rects than the full one")
	}
}

// assertWellFormed fails the test when out is not well-formed XML.
func assertWellFormed(t *testing.T, out string) {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(out))
	for {
		_, err := d.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Fatalf("the SVG is not well-formed XML: %v", err)
		}
	}
}

// attributesOf returns the names of all the attributes of the elements of out, parsed as XML.
func attributesOf(t *testing.T, out string) []string {
	t.Helper()
	var names []string
	d := xml.NewDecoder(strings.NewReader(out))
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return names
		}
		if err != nil {
			t.Fatalf("the SVG is not well-formed XML: %v", err)
		}
		if se, ok := tok.(xml.StartElement); ok {
			for _, a := range se.Attr {
				names = append(names, a.Name.Local)
			}
		}
	}
}

// TestFlameEdgeCases covers the frames without an origin, the cut node "…", a label that is cut, a rect too narrow for a label,
// the empty tree, and the defaults and the reduced limits of the options when the Report has no threshold.
func TestFlameEdgeCases(t *testing.T) {
	long := strings.Repeat("abcdefghij", 6)
	root := fnode("", 201, "",
		fnode("unknown", 50, ""),
		fnode("…", 50, ""),
		fnode(long, 50, report.OriginStdlib),
		fnode("tiny", 1, report.OriginUser),
	)
	o := flameTestOpts()
	o.Width = 1000
	rects := flameLayout(root, o)
	if got := rectOf(t, rects, "unknown").Class; got != "gs-f-none" {
		t.Errorf("unknown class = %q, want gs-f-none", got)
	}
	if got := rectOf(t, rects, "…").Class; got != "gs-f-cut" {
		t.Errorf("… class = %q, want gs-f-cut", got)
	}
	if got := rectOf(t, rects, "unknown").Title; !strings.Contains(got, "no origin") {
		t.Errorf("title without origin = %q, want the word no origin", got)
	}
	if lbl := rectOf(t, rects, long).Label; !strings.HasSuffix(lbl, "…") || utf8Len(lbl) != 34 {
		t.Errorf("label of a long name = %q (%d characters), want 34 ending in …", lbl, utf8Len(lbl))
	}
	for _, r := range rects {
		if r.Function == "tiny" {
			t.Errorf("tiny is %v px, under 0,5 %% of 1000 px, and must not be drawn", r.W)
		}
	}
	if flameLabel("abc", 10) != "" || flameLabel("abc", 1000) != "abc" {
		t.Error("a rect too narrow for two characters must have no label, and a wide one keeps its name")
	}

	var buf bytes.Buffer
	if err := flameSVG(&buf, nil, o); err != nil || buf.Len() != 0 {
		t.Fatalf("flameSVG of nil wrote %d bytes, err %v; want nothing", buf.Len(), err)
	}
	if err := flameSVG(&buf, &report.FlameNode{}, o); err != nil || buf.Len() != 0 {
		t.Fatalf("flameSVG of an empty tree wrote %d bytes, err %v; want nothing", buf.Len(), err)
	}

	def := flameOptsFor("en-US", map[string]float64{}, false)
	if def.Width != flameDefaultWidth || def.MinShare != flameDefaultMinShare || def.MaxDepth != flameDefaultMaxDepth {
		t.Fatalf("defaults = %+v, want the declared defaults", def)
	}
	cut := flameOptsFor("en-US", map[string]float64{"html.flame_max_depth": 40, "html.flame_min_share": 0.001}, true)
	if cut.MaxDepth != flameCutDepth || cut.MinShare != flameCutShare {
		t.Fatalf("reduced options = depth %d share %v, want %d and %v", cut.MaxDepth, cut.MinShare, flameCutDepth, flameCutShare)
	}
}

// utf8Len counts the characters of s.
func utf8Len(s string) int { return len([]rune(s)) }

// TestFlameControlChars checks that a name with control characters and invalid UTF-8 still gives a well-formed SVG: those
// characters become U+FFFD, which html/template does not escape by itself (RFC-0010 §5 R4).
func TestFlameControlChars(t *testing.T) {
	root := fnode("", 2, "", fnode("a\x01b\x7fc\xffd￾", 1, report.OriginUser), fnode("ok", 1, report.OriginUser))
	var buf bytes.Buffer
	if err := flameSVG(&buf, root, flameTestOpts()); err != nil {
		t.Fatal(err)
	}
	assertWellFormed(t, buf.String())
	if strings.Contains(buf.String(), "\x01") || strings.Contains(buf.String(), "￾") {
		t.Fatal("the SVG carries a character XML does not allow")
	}
}
