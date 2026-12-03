// File content.go lays the Report out on A4 pages: the header with the notice on each page, the footer with the service, the date and
// "página N de M", and the blocks of the DOCX in the same order (RFC-0011 §5 R5, R6, R4 for the content).

package pdf

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/signintech/gopdf"
)

// Geometry of the A4 page, in points: 40 pt of margin on each side, the body between the header and the footer.
const (
	pageW   = 595.0
	pageH   = 842.0
	marginX = 40.0
	textW   = pageW - 2*marginX
	top     = 64.0  // first baseline of the body, below the header
	bottom  = 780.0 // the body stops here; the footer sits below it
	footerY = pageH - 30
	smallSz = 8.0
)

// Vertical rhythm of the body, in points (layout only, not a detector threshold): the space above a problem title, the rule between two
// problems, the section titles, the stack subtitle, and the extra leading of the field lines of a problem.
const (
	gapFinding = 14.0
	gapSection = 12.0
	gapStack   = 6.0
	fieldLead  = 3.0
	ruleGrey   = 180 // colour of the rule, in RGB
	ruleWidth  = 0.5
)

// topRows is how many functions a top table lists (RFC-0010 §5 R5).
const topRows = 20

// tableCols are the widths of the top table, which add up to textW: the function, then five numeric columns.
var tableCols = [6]float64{205, 62, 62, 62, 62, 62}

// severities are the levels in the order of the summary.
var severities = []string{"critical", "high", "medium", "low", "info"}

// style chooses the font of a line: the body, bold, or the monospaced font of the stack.
type style int

const (
	styleBody style = iota
	styleBold
	styleCode
)

// document is one layout of a report: the pages written so far, the cursor on the current page and the counters.
type document struct {
	pdf     gopdf.GoPdf
	lab     map[string]string
	code    string // language code for the numbers, as the DOCX uses it
	total   int    // pages of the document, known from the first pass
	page    int    // number of the current page
	missing int    // glyphs that the font did not have
	y       float64
	font    style   // style of the text written last, restored after a page break
	size    float64 // size of the text written last
	service string
	date    string
	notice  string
}

// newDocument starts a document with the fonts of cfg; each glyph the fonts lack is counted in missing (RFC-0011 §5 R5). total is the
// number of pages for the footers, 0 on the first pass.
func newDocument(cfg config, lang string, total int) (*document, error) {
	d := &document{lab: labelsOf(lang), code: resolve(lang), total: total}
	d.pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	opt := gopdf.TtfOption{OnGlyphNotFound: func(rune) { d.missing++ }}
	if err := d.pdf.AddTTFFontDataWithOption("regular", cfg.regular, opt); err != nil {
		return nil, fmt.Errorf("pdf: regular font: %w", err)
	}
	bold := opt
	bold.Style = gopdf.Bold
	if err := d.pdf.AddTTFFontDataWithOption("regular", cfg.bold, bold); err != nil {
		return nil, fmt.Errorf("pdf: bold font: %w", err)
	}
	if err := d.pdf.AddTTFFontDataWithOption("mono", cfg.mono, opt); err != nil {
		return nil, fmt.Errorf("pdf: monospaced font: %w", err)
	}
	return d, nil
}

// use sets the font of style s at size, for the text written next.
func (d *document) use(s style, size float64) error {
	d.font, d.size = s, size
	family, sty := "regular", ""
	switch s {
	case styleBold:
		sty = "B"
	case styleCode:
		family = "mono"
	}
	return d.pdf.SetFont(family, sty, size)
}

// wrap breaks text into lines of at most width points in the current font; a word longer than the width is broken inside (R5).
func (d *document) wrap(text string, width float64) ([]string, error) {
	if text == "" { // gopdf answers ErrEmptyString; an empty cell or title has no line to draw
		return nil, nil
	}
	return d.pdf.SplitTextWithWordWrap(text, width)
}

// newPage starts a page, draws the notice in its header (R6) and the service, the date and the page number in its footer (R5).
func (d *document) newPage() error {
	font, size := d.font, d.size
	d.pdf.AddPage()
	d.page++
	d.y = top
	if err := d.use(styleBody, smallSz); err != nil {
		return err
	}
	lines, err := d.wrap(d.notice, textW)
	if err != nil {
		return err
	}
	for i, l := range lines {
		d.pdf.SetXY(marginX, 22+float64(i)*10)
		if err := d.pdf.Cell(nil, l); err != nil {
			return err
		}
	}
	right := fmt.Sprintf(d.lab["page"], d.page, d.total)
	rw, err := d.pdf.MeasureTextWidth(right)
	if err != nil {
		return err
	}
	d.pdf.SetXY(pageW-marginX-rw, footerY)
	if err := d.pdf.Cell(nil, right); err != nil {
		return err
	}
	left, err := d.wrap(d.service+" · "+d.date, textW-rw-12)
	if err != nil {
		return err
	}
	if len(left) > 0 {
		d.pdf.SetXY(marginX, footerY)
		if err := d.pdf.Cell(nil, left[0]); err != nil {
			return err
		}
	}
	if size == 0 {
		return nil // first page: the body sets its own font
	}
	// The header and the footer changed the font; the body that goes on this page needs the one it had (BUG: body line in 8 pt).
	return d.use(font, size)
}

// place draws one line of the body at x, on a new page when the body is full, and moves the cursor down by lh.
func (d *document) place(text string, x, lh float64) error {
	if d.y+lh > bottom {
		if err := d.newPage(); err != nil {
			return err
		}
	}
	d.pdf.SetXY(x, d.y)
	if err := d.pdf.Cell(nil, text); err != nil {
		return err
	}
	d.y += lh
	return nil
}

// paragraph writes text in style s at size from the left margin, wrapped to the text width, and leaves a gap after it.
func (d *document) paragraph(s style, size float64, text string) error {
	return d.leaded(s, size, 0, text)
}

// leaded is paragraph with lead more points between its lines; the field lines of a problem take fieldLead.
func (d *document) leaded(s style, size, lead float64, text string) error {
	if err := d.use(s, size); err != nil {
		return err
	}
	lines, err := d.wrap(clean(text), textW)
	if err != nil {
		return err
	}
	for _, l := range lines {
		if err := d.place(l, marginX, size*1.45+lead); err != nil {
			return err
		}
	}
	d.y += 4
	return nil
}

// space leaves g points above the next block, unless the cursor is at the top of a page.
func (d *document) space(g float64) {
	if d.y > top {
		d.y += g
	}
}

// rule draws the thin grey line at y across the text width, between two problems.
func (d *document) rule(y float64) {
	d.pdf.SetStrokeColor(ruleGrey, ruleGrey, ruleGrey)
	d.pdf.SetLineWidth(ruleWidth)
	d.pdf.Line(marginX, y, pageW-marginX, y)
}

// build writes the whole document: the title, the summary, one block per problem, and the profiles with their top tables. It stops with
// the error of ctx when the context is done between two problems.
func (d *document) build(ctx context.Context, r *report.Report) error {
	c := d.lab
	d.service = clean(r.Session.Service)
	d.date = sessionDate(r.Session.FinishedAt)
	d.notice = clean(c["notice"])
	if err := d.newPage(); err != nil {
		return err
	}
	steps := []func() error{
		func() error { return d.paragraph(styleBold, 16, c["report"]+": "+r.Session.Service) },
		func() error {
			return d.paragraph(styleBody, 10, c["service"]+": "+r.Session.Service+" · "+c["date"]+": "+d.date)
		},
		func() error { d.space(gapSection); return d.paragraph(styleBold, 12, c["summary"]) },
		func() error { return d.paragraph(styleBody, 10, c["counts"]) },
	}
	for _, s := range severities {
		steps = append(steps, func() error {
			return d.paragraph(styleBody, 10, c["severity."+s]+": "+strconv.FormatInt(r.Summary.Counts[s], 10))
		})
	}
	steps = append(steps, func() error { d.space(gapSection); return d.paragraph(styleBold, 12, c["findings"]) })
	if len(r.Findings) == 0 {
		steps = append(steps, func() error { return d.paragraph(styleBody, 10, c["empty"]) })
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	for i := range r.Findings {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := d.finding(&r.Findings[i], i > 0); err != nil {
			return err
		}
	}
	d.space(gapSection)
	if err := d.paragraph(styleBold, 12, c["profiles"]); err != nil {
		return err
	}
	if len(r.Profiles) == 0 {
		return d.paragraph(styleBody, 10, c["profiles_none"])
	}
	for _, ps := range r.Profiles {
		if err := d.paragraph(styleBold, 11, string(ps.Kind)); err != nil {
			return err
		}
		if len(ps.TopFlat) == 0 {
			if err := d.paragraph(styleBody, 10, c["no_table"]); err != nil {
				return err
			}
			continue
		}
		if err := d.table([]string{c["function"], c["own"], c["own_pct"], c["cum"], c["cum_pct"], c["origin"]}, topRowsOf(d.code, ps)); err != nil {
			return err
		}
	}
	return nil
}

// finding writes the block of one problem: title, code, severity, confidence, function, file and line, evidence, why, fix and stack.
// sep is true for every problem but the first: a rule separates it from the one before. When the title, its gap and its first field
// line do not fit on the page, the block starts a new page, so that no title stays alone at the foot of a page.
// It fails when an evidence value has no format in the language (RFC-0015 §5 R3).
func (d *document) finding(f *report.Finding, sep bool) error {
	c := d.lab
	if err := d.use(styleBold, 12); err != nil {
		return err
	}
	tl, err := d.wrap(clean(f.Title), textW)
	if err != nil {
		return err
	}
	need := gapFinding + float64(max(len(tl), 1))*12*1.45 + 10*1.45 + fieldLead
	switch {
	case d.y+need > bottom:
		if err := d.newPage(); err != nil {
			return err
		}
	case sep:
		d.rule(d.y + gapFinding/2)
		d.y += gapFinding
	default:
		d.space(gapFinding)
	}
	if err := d.paragraph(styleBold, 12, f.Title); err != nil {
		return err
	}
	lines := []struct {
		s    style
		size float64
		text string
	}{
		{styleBody, 10, c["code"] + ": " + f.Code},
		// The page shows the confidence as its value alone (render/html finding.tmpl, ConfLabel), without a prefix.
		{styleBody, 10, c["severity"] + ": " + c["severity."+string(f.Severity)] + " · " + c["confidence."+string(f.Confidence)]},
		{styleBody, 10, c["function"] + ": " + f.Location.Function},
		{styleBody, 10, c["location"] + ": " + f.Location.File + ":" + strconv.Itoa(f.Location.Line)},
	}
	for _, l := range lines {
		if err := d.leaded(l.s, l.size, fieldLead, l.text); err != nil {
			return err
		}
	}
	for _, e := range f.Evidence {
		v, err := report.FormatValue(d.code, e)
		if err != nil {
			return err
		}
		th := e
		th.Value = e.Threshold
		t, err := report.FormatValue(d.code, th)
		if err != nil {
			return err
		}
		if err := d.leaded(styleBody, 10, fieldLead, c["evidence"]+": "+e.Metric+" = "+v+" · "+c["threshold"]+": "+t); err != nil {
			return err
		}
	}
	if err := d.leaded(styleBody, 10, fieldLead, c["why"]+": "+f.Why); err != nil {
		return err
	}
	if err := d.leaded(styleBody, 10, fieldLead, c["fix"]+": "+f.Fix); err != nil {
		return err
	}
	if len(f.Stack) == 0 {
		return nil
	}
	d.space(gapStack)
	if err := d.paragraph(styleBold, 10, c["stack"]); err != nil {
		return err
	}
	for _, fr := range f.Stack {
		if err := d.paragraph(styleCode, 8, fmt.Sprintf("%s  %s:%d", fr.Function, fr.File, fr.Line)); err != nil {
			return err
		}
	}
	return nil
}

// table writes the header and the rows of a top table; a row that does not fit goes to the next page, and the cells wrap inside
// their column.
func (d *document) table(headers []string, rows [][]string) error {
	if err := d.row(headers, styleBold); err != nil {
		return err
	}
	for _, r := range rows {
		if err := d.row(r, styleBody); err != nil {
			return err
		}
	}
	d.y += 6
	return nil
}

// row writes the cells of one table row in style s, at the size of the table, with the height of its longest cell.
func (d *document) row(cells []string, s style) error {
	const size, lh = 8.0, 11.0
	if err := d.use(s, size); err != nil {
		return err
	}
	wrapped := make([][]string, len(cells))
	most := 1
	for i, c := range cells {
		lines, err := d.wrap(clean(c), tableCols[i]-6)
		if err != nil {
			return err
		}
		wrapped[i] = lines
		most = max(most, len(lines))
	}
	h := float64(most)*lh + 4
	if d.y+h > bottom {
		if err := d.newPage(); err != nil {
			return err
		}
		if err := d.use(s, size); err != nil {
			return err
		}
	}
	x := marginX
	for i := range cells {
		for j, l := range wrapped[i] {
			d.pdf.SetXY(x+3, d.y+2+float64(j)*lh)
			if err := d.pdf.Cell(nil, l); err != nil {
				return err
			}
		}
		x += tableCols[i]
	}
	d.y += h
	return nil
}

// topRowsOf returns the rows of the top table of ps in lang, as the page and the DOCX show them: the first functions by their own
// value, each value in human units of the default sample type and each share by report.FormatPercent. A function that is not in
// TopCum leaves its cumulative cells empty (RFC-0011 §5 R2, RFC-0010 §5 R5).
func topRowsOf(lang string, ps report.ProfileSummary) [][]string {
	unit, total := defaultUnit(ps), sampleTotal(ps)
	cum := make(map[string]report.FuncStat, len(ps.TopCum))
	for _, x := range ps.TopCum {
		if _, ok := cum[x.Function]; !ok {
			cum[x.Function] = x
		}
	}
	rows := make([][]string, 0, topRows)
	for _, f := range ps.TopFlat[:min(len(ps.TopFlat), topRows)] {
		own, ownPct := measuredShare(lang, unit, f.Value, total)
		cv, cp := "", ""
		if x, ok := cum[f.Function]; ok {
			cv, cp = measuredShare(lang, unit, x.Value, total)
		}
		rows = append(rows, []string{f.Function, own, ownPct, cv, cp, string(f.Origin)})
	}
	return rows
}

// measuredShare returns v in human units of unit and its share of total in lang. A total that is not positive gives a share of zero,
// and a value without a text format in unit is written raw.
func measuredShare(lang, unit string, v, total int64) (string, string) {
	share := 0.0
	if total > 0 {
		share = float64(v) / float64(total)
	}
	e := report.Evidence{Value: float64(v), Unit: unit}
	s, err := report.FormatValue(lang, e)
	if err != nil {
		s = strconv.FormatFloat(e.Value, 'g', -1, 64) + " " + unit
	}
	return s, report.FormatPercent(lang, share)
}

// defaultUnit returns the unit of the default sample type of ps, which is the last one, or "" without sample types.
func defaultUnit(ps report.ProfileSummary) string {
	if len(ps.SampleTypes) == 0 {
		return ""
	}
	return ps.SampleTypes[len(ps.SampleTypes)-1].Unit
}

// sessionDate returns the end of the session in UTC; a session without an end time shows a dash, not the zero time.
func sessionDate(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.UTC().Format("2006-01-02 15:04 UTC")
}

// sampleTotal returns the total of the default sample type of ps, which is the last one (the analysis ranks by it).
func sampleTotal(ps report.ProfileSummary) int64 {
	if len(ps.SampleTypes) == 0 {
		return 0
	}
	def := ps.SampleTypes[len(ps.SampleTypes)-1]
	if t, ok := ps.Totals[def.Name]; ok {
		return t
	}
	return ps.Totals[def.Name+"/"+def.Unit]
}

// maxRunes bounds the text of one field. shortcut: gopdf measures every prefix of a text when it wraps it, so the time grows with the
// square of the length; a 1 MiB name took 28 s in a test. Upgrade when SplitTextWithWordWrap of gopdf stops being quadratic.
const maxRunes = 2000

// clean turns control and bidirectional-control characters into spaces, so that a line break in a name does not split a cell, and cuts a text longer than
// maxRunes with "...".
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) || r == 0x2028 || r == 0x2029 || r == 0x200e || r == 0x200f ||
			(r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
			return ' '
		}
		return r
	}, s)
	if utf8.RuneCountInString(s) > maxRunes {
		return string([]rune(s)[:maxRunes]) + "..."
	}
	return s
}
