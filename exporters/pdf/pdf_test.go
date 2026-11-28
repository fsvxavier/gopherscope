// File pdf_test.go checks the PDF exporter against RFC-0011 §5 R5 and R6, §9 T5 to T7 and the contract of report.Exporter (§4.1).
// The text is read back from the bytes the exporter writes with the standard library only (compress/zlib, regexp, unicode/utf16),
// so no external reader is needed; poppler is used only by hand, for the manual check T7 (ADR-0003).

package pdf

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/signintech/gopdf"
)

const testService = "checkout"

var testTime = time.Date(2026, 11, 28, 10, 20, 30, 0, time.UTC)

// titleText has accented letters on purpose: it is the phrase TestAccents looks for, with the accents, in the text read back (R5).
const titleText = "Alocação excessiva em função crítica"

// finding returns one problem with the texts, the location, the evidence and the stack that the page shows.
func finding() report.Finding {
	return report.Finding{
		Code:        "mem.alloc_hot",
		Severity:    report.SeverityHigh,
		Confidence:  report.ConfidenceHigh,
		Attribution: report.AttributionUser,
		Profile:     "allocs",
		Location:    report.Location{Function: "pedidos.Calcular", File: "/srv/app/pedidos/calc.go", Line: 42},
		Evidence:    []report.Evidence{{Metric: "alloc_share", Value: 0.35, Unit: "ratio", Threshold: 0.2}},
		Stack:       []report.Frame{{Function: "runtime.mallocgc", File: "/usr/local/go/src/runtime/malloc.go", Line: 10}},
		Title:       titleText,
		Why:         "Esta função aloca muito e pressiona o coletor de lixo.",
		Fix:         "Reutilize buffers e evite conversões repetidas.",
	}
}

// sample returns a finished report with the findings given and one cpu profile whose top table has one row (R5, T6).
func sample(fs ...report.Finding) *report.Report {
	return &report.Report{
		SchemaVersion: 1,
		Session:       report.Session{ID: "s-1", Service: testService, FinishedAt: testTime},
		Summary:       report.Summary{Counts: map[string]int64{"high": 1}},
		Findings:      fs,
		Profiles: []report.ProfileSummary{{
			Kind:        report.KindCPU,
			SampleTypes: []report.SampleType{{Name: "cpu", Unit: "nanoseconds"}},
			Totals:      map[string]int64{"cpu": 1000},
			TopFlat:     []report.FuncStat{{Function: "pedidos.Calcular", Value: 400, Origin: report.OriginUser}},
			TopCum:      []report.FuncStat{{Function: "pedidos.Calcular", Value: 700, Origin: report.OriginUser}},
		}},
	}
}

// export writes r with New(opts...) in lang and returns the bytes; any error fails the test.
func export(t *testing.T, r *report.Report, lang string, opts ...Option) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := New(opts...).Export(context.Background(), &buf, r, report.ExportOptions{Lang: lang}); err != nil {
		t.Fatalf("Export: %v", err)
	}
	return buf.Bytes()
}

// renderWith returns the output of the exporter of opts, with its counters, for the checks that need them.
func renderWith(t *testing.T, r *report.Report, lang string, opts ...Option) output {
	t.Helper()
	out, err := New(opts...).(exporter).render(context.Background(), r, lang)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return out
}

// withoutAccents returns a copy of a TrueType font whose cmap no longer maps U+00C0 to U+017F: the segment of format 4 that covers
// them ends at U+00BF. A font without those glyphs is the negative proof of TestAccents (R5): it must make the exporter count
// missing glyphs.
func withoutAccents(t *testing.T, ttf []byte) []byte {
	t.Helper()
	out := bytes.Clone(ttf)
	nt := int(binary.BigEndian.Uint16(out[4:]))
	cm := -1
	for i := range nt {
		rec := out[12+16*i:]
		if string(rec[:4]) == "cmap" {
			cm = int(binary.BigEndian.Uint32(rec[8:]))
		}
	}
	if cm < 0 {
		t.Fatal("font without cmap table")
	}
	n := int(binary.BigEndian.Uint16(out[cm+2:]))
	edited := 0
	for i := range n {
		sub := cm + int(binary.BigEndian.Uint32(out[cm+4+8*i+4:]))
		if binary.BigEndian.Uint16(out[sub:]) != 4 {
			continue
		}
		seg := int(binary.BigEndian.Uint16(out[sub+6:])) / 2
		ends, starts := sub+14, sub+14+2*seg+2
		for s := range seg {
			st := binary.BigEndian.Uint16(out[starts+2*s:])
			en := binary.BigEndian.Uint16(out[ends+2*s:])
			if st < 0xC0 && en >= 0xC0 {
				binary.BigEndian.PutUint16(out[ends+2*s:], 0xBF)
				edited++
			}
		}
	}
	if edited == 0 {
		t.Fatal("no cmap segment covers U+00C0: the font would not lose its accents")
	}
	return out
}

// pdfFile is what the tests read back from the exporter's bytes: the box and the text lines of each page.
type pdfFile struct{ pages []pdfPage }

type pdfPage struct {
	box   []float64
	lines []string
	sizes []float64 // font size of each line, from the Tf in force when its first glyph was written
}

// text joins the lines of every page, one per line.
func (f pdfFile) text() string {
	var b strings.Builder
	for _, p := range f.pages {
		for _, l := range p.lines {
			b.WriteString(l)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

var (
	objRe   = regexp.MustCompile(`(?s)(\d+) 0 obj(.*?)endobj`)
	kidsRe  = regexp.MustCompile(`/Kids\s*\[([^\]]*)\]`)
	refRe   = regexp.MustCompile(`(\d+) 0 R`)
	contRe  = regexp.MustCompile(`/Contents\s+(\d+) 0 R`)
	resRe   = regexp.MustCompile(`/Resources\s+(\d+) 0 R`)
	fontRe  = regexp.MustCompile(`/(F\d+)\s+(\d+) 0 R`)
	toUniRe = regexp.MustCompile(`/ToUnicode\s+(\d+) 0 R`)
	mboxRe  = regexp.MustCompile(`/MediaBox\s*\[\s*([\d.]+)\s+([\d.]+)\s+([\d.]+)\s+([\d.]+)\s*\]`)
	bfRe    = regexp.MustCompile(`<([0-9A-Fa-f]{4})><([0-9A-Fa-f]{4})><([0-9A-Fa-f]+)>`)
	opRe    = regexp.MustCompile(`(?s)/(F\d+)\s+([\d.]+)\s+Tf|(BT)|\[([^\]]*)\]\s*TJ|<([0-9A-Fa-f]+)>\s*Tj`)
	hexRe   = regexp.MustCompile(`<([0-9A-Fa-f]*)>`)
)

// readPDF reads the pages of a PDF written by the exporter. Streams are inflated with compress/zlib; the glyph codes of each font are
// mapped to text with its ToUnicode table, so the text is the one a reader shows (T5).
func readPDF(t *testing.T, data []byte) pdfFile {
	t.Helper()
	type object struct {
		dict string
		data []byte
	}
	objs := map[int]object{}
	for _, m := range objRe.FindAllSubmatch(data, -1) {
		n, _ := strconv.Atoi(string(m[1]))
		body := m[2]
		o := object{dict: string(body)}
		if i := bytes.Index(body, []byte("stream\n")); i >= 0 {
			o.dict = string(body[:i])
			raw := body[i+len("stream\n") : bytes.LastIndex(body, []byte("endstream"))]
			if bytes.Contains(body[:i], []byte("/FlateDecode")) {
				zr, err := zlib.NewReader(bytes.NewReader(raw))
				if err != nil {
					t.Fatalf("object %d: %v", n, err)
				}
				if o.data, err = io.ReadAll(zr); err != nil {
					t.Fatalf("object %d: %v", n, err)
				}
			} else {
				o.data = raw
			}
		}
		objs[n] = o
	}
	var root string
	for _, o := range objs {
		if strings.Contains(o.dict, "/Type /Pages") {
			root = o.dict
		}
	}
	km := kidsRe.FindStringSubmatch(root)
	if km == nil {
		t.Fatal("no /Kids in the page tree")
	}
	cmaps := map[int]map[uint16]rune{}
	var f pdfFile
	for _, k := range refRe.FindAllStringSubmatch(km[1], -1) {
		id, _ := strconv.Atoi(k[1])
		page := objs[id]
		var pg pdfPage
		box := page.dict
		if !mboxRe.MatchString(box) {
			box = root // gopdf writes the MediaBox once, in the page tree
		}
		if m := mboxRe.FindStringSubmatch(box); m != nil {
			for _, v := range m[1:] {
				x, _ := strconv.ParseFloat(v, 64)
				pg.box = append(pg.box, x)
			}
		}
		fonts := map[string]map[uint16]rune{}
		resText := page.dict
		if m := resRe.FindStringSubmatch(page.dict); m != nil {
			rn, _ := strconv.Atoi(m[1])
			resText = objs[rn].dict
		}
		for _, m := range fontRe.FindAllStringSubmatch(resText, -1) {
			fid, _ := strconv.Atoi(m[2])
			tu := toUniRe.FindStringSubmatch(objs[fid].dict)
			if tu == nil {
				t.Fatalf("font %s has no ToUnicode", m[1])
			}
			uid, _ := strconv.Atoi(tu[1])
			if cmaps[uid] == nil {
				cmaps[uid] = parseCMap(objs[uid].data)
			}
			fonts[m[1]] = cmaps[uid]
		}
		cm := contRe.FindStringSubmatch(page.dict)
		if cm == nil {
			t.Fatal("page without /Contents")
		}
		cid, _ := strconv.Atoi(cm[1])
		pg.lines, pg.sizes = contentLines(objs[cid].data, fonts)
		f.pages = append(f.pages, pg)
	}
	return f
}

// parseCMap reads the bfrange entries of a ToUnicode table: glyph code to the first rune of its UTF-16 text.
func parseCMap(data []byte) map[uint16]rune {
	out := map[uint16]rune{}
	for _, m := range bfRe.FindAllSubmatch(data, -1) {
		lo, _ := strconv.ParseUint(string(m[1]), 16, 16)
		hi, _ := strconv.ParseUint(string(m[2]), 16, 16)
		dst, _ := hexBytes(m[3])
		units := make([]uint16, 0, len(dst)/2)
		for i := 0; i+1 < len(dst); i += 2 {
			units = append(units, uint16(dst[i])<<8|uint16(dst[i+1]))
		}
		runes := utf16.Decode(units)
		if len(runes) == 0 {
			continue
		}
		for g := lo; g <= hi; g++ {
			out[uint16(g)] = runes[0] + rune(g-lo)
		}
	}
	return out
}

// contentLines returns the text of a content stream, one line per BT, decoding every glyph with the table of its font.
func contentLines(content []byte, fonts map[string]map[uint16]rune) ([]string, []float64) {
	var lines []string
	var sizes []float64
	var cur strings.Builder
	var font map[uint16]rune
	var size, lineSize float64
	flush := func() {
		if cur.Len() > 0 {
			lines = append(lines, cur.String())
			sizes = append(sizes, lineSize)
			cur.Reset()
		}
	}
	for _, m := range opRe.FindAllSubmatch(content, -1) {
		switch {
		case m[1] != nil:
			font = fonts[string(m[1])]
			size, _ = strconv.ParseFloat(string(m[2]), 64)
		case m[3] != nil:
			flush()
		case m[4] != nil:
			if cur.Len() == 0 {
				lineSize = size
			}
			for _, g := range hexRe.FindAllSubmatch(m[4], -1) {
				decodeGlyphs(&cur, font, g[1])
			}
		case m[5] != nil:
			if cur.Len() == 0 {
				lineSize = size
			}
			decodeGlyphs(&cur, font, m[5])
		}
	}
	flush()
	return lines, sizes
}

// decodeGlyphs appends the text of the glyph codes in hex, four digits each.
func decodeGlyphs(b *strings.Builder, font map[uint16]rune, hex []byte) {
	for i := 0; i+4 <= len(hex); i += 4 {
		g, _ := strconv.ParseUint(string(hex[i:i+4]), 16, 16)
		if r, ok := font[uint16(g)]; ok {
			b.WriteRune(r)
		} else {
			b.WriteRune('?')
		}
	}
}

// hexBytes decodes an even number of hex digits.
func hexBytes(h []byte) ([]byte, error) {
	out := make([]byte, len(h)/2)
	for i := range out {
		v, err := strconv.ParseUint(string(h[2*i:2*i+2]), 16, 8)
		if err != nil {
			return nil, err
		}
		out[i] = byte(v)
	}
	return out, nil
}

// TestExporterContract checks the port of report.Exporter: the format is "pdf" and the media type is application/pdf (RFC-0011 §4.1).
func TestExporterContract(t *testing.T) {
	e := New()
	if e.Format() != "pdf" || e.ContentType() != "application/pdf" {
		t.Errorf("Format() = %q, ContentType() = %q", e.Format(), e.ContentType())
	}
}

// TestHeader (T5): the file starts with %PDF- and ends with %%EOF, and has at least one page.
func TestHeader(t *testing.T) {
	data := export(t, sample(finding()), "")
	if !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF")) {
		t.Fatalf("not a PDF file: starts %q, ends %q", data[:min(len(data), 8)], data[max(0, len(data)-8):])
	}
	if n := len(readPDF(t, data).pages); n < 1 {
		t.Errorf("pages = %d, want at least 1", n)
	}
}

// TestTitleExtractable (T5): the title of the first problem is in the text read back from the file.
func TestTitleExtractable(t *testing.T) {
	text := readPDF(t, export(t, sample(finding()), "")).text()
	if !strings.Contains(text, titleText) {
		t.Errorf("title not in the extracted text:\n%s", text)
	}
}

// TestAccents (T5, R5): the phrase with accents is extracted whole, and the embedded fonts have every glyph the text needs.
func TestAccents(t *testing.T) {
	out := renderWith(t, sample(finding()), "")
	text := readPDF(t, out.data).text()
	if !strings.Contains(text, titleText) {
		t.Errorf("%q not extracted whole:\n%s", titleText, text)
	}
	if strings.Contains(text, "?") {
		t.Errorf("a glyph was replaced by ?: the text has a question mark")
	}
	if out.missing != 0 {
		t.Errorf("%d glyphs missing from the embedded font", out.missing)
	}
}

// TestAccentsNegativeProof is the negative proof of TestAccents (R5, prova negativa da BE-F3-003): with a font without the accented
// letters the exporter counts missing glyphs and the phrase is not extracted whole, which is what TestAccents would report.
func TestAccentsNegativeProof(t *testing.T) {
	d := defaultConfig()
	out := renderWith(t, sample(finding()), "", WithFont(withoutAccents(t, d.regular), withoutAccents(t, d.bold)))
	if out.missing == 0 {
		t.Fatal("a font without accents counted no missing glyph: TestAccents would prove nothing")
	}
	if strings.Contains(readPDF(t, out.data).text(), titleText) {
		t.Errorf("the phrase came out whole with a font without accents")
	}
}

// TestContentParity (R5, §9 T5): the PDF carries the blocks of the DOCX: the title, the notice (R6), the summary, one block per
// problem with its why and its fix, the profiles and the top table with its header.
func TestContentParity(t *testing.T) {
	text := readPDF(t, export(t, sample(finding()), "")).text()
	c := labelsOf("pt-BR")
	for _, want := range []string{
		c["report"], c["notice"], c["summary"], c["findings"], c["profiles"],
		c["why"], c["fix"], c["own_pct"], "Calcular",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%q not in the text", want)
		}
	}
}

// TestHeaderFooter (R5, R6): every page carries the notice in the header, and the service, the session date and "página N de M" in
// the footer. Forty problems make more than one page, so the numbering is checked on each one.
func TestHeaderFooter(t *testing.T) {
	fs := make([]report.Finding, 40)
	for i := range fs {
		fs[i] = finding()
	}
	pdf := readPDF(t, export(t, sample(fs...), ""))
	n := len(pdf.pages)
	if n < 2 {
		t.Fatalf("pages = %d, want at least 2", n)
	}
	c := labelsOf("pt-BR")
	for i, p := range pdf.pages {
		text := strings.Join(p.lines, "\n")
		for _, want := range []string{c["notice"], testService, "2026-11-28 10:20 UTC", fmt.Sprintf(c["page"], i+1, n)} {
			if !strings.Contains(text, want) {
				t.Errorf("page %d/%d: %q not in the page", i+1, n, want)
			}
		}
	}
}

// TestPageBreakKeepsBodyFont (R5): after the header and the footer of a new page, the body goes on at its own size. The first body line
// of every page after the first is at the size of a body style (16, 12, 11 or 10 pt); the header and the footer are 8 pt. It also checks that the confidence
// is shown as its value alone, as the page does (render/html finding.tmpl).
func TestPageBreakKeepsBodyFont(t *testing.T) {
	fs := make([]report.Finding, 40)
	for i := range fs {
		fs[i] = finding()
	}
	pdf := readPDF(t, export(t, sample(fs...), ""))
	c := labelsOf("pt-BR")
	if len(pdf.pages) < 2 {
		t.Fatalf("pages = %d, want at least 2", len(pdf.pages))
	}
	for i, p := range pdf.pages[1:] {
		for j, l := range p.lines {
			if l == c["notice"] || strings.Contains(l, "página ") || strings.Contains(l, testService+" · ") {
				continue // header and footer
			}
			// the first body line is a title (16 pt), a heading (12 or 11 pt) or a paragraph (10 pt); 8 pt is the header and footer size
			if !slices.Contains([]float64{10, 11, 12, 16}, p.sizes[j]) {
				t.Errorf("page %d: first body line %q is at %.0f pt, the header and footer size", i+2, l, p.sizes[j])
			}
			break
		}
	}
	text := pdf.text()
	if !strings.Contains(text, "confiança alta") || strings.Contains(text, "Confiança: confiança") {
		t.Errorf("confidence is not shown as its value alone")
	}
}

// TestA4 (R5, §9): the media box of every page is 595 by 842 points, with a tolerance of one point.
func TestA4(t *testing.T) {
	for i, p := range readPDF(t, export(t, sample(finding()), "")).pages {
		if len(p.box) != 4 || math.Abs(p.box[2]-595) > 1 || math.Abs(p.box[3]-842) > 1 {
			t.Errorf("page %d: MediaBox %v, want 595 x 842", i+1, p.box)
		}
	}
}

// TestLongFunctionWraps (R5): a function name of 300 characters goes into lines that stay inside the margins; with no space it is
// broken inside the word, and the lines joined give the name back.
func TestLongFunctionWraps(t *testing.T) {
	const width = 515.0 // A4 minus the 40 pt margins on each side
	d, err := newDocument(defaultConfig(), "pt-BR", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.use(styleBody, 10); err != nil {
		t.Fatal(err)
	}
	for _, long := range []string{strings.Repeat("abcdefghij", 30), strings.Repeat("Calcular pedido ", 20)} {
		lines, err := d.wrap(long, width)
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) < 2 {
			t.Fatalf("300 characters in %d line, want several", len(lines))
		}
		for _, l := range lines {
			w, err := d.pdf.MeasureTextWidth(l)
			if err != nil {
				t.Fatal(err)
			}
			if w > width+0.5 {
				t.Errorf("line %q is %.1f pt wide, the margin is %.0f", l, w, width)
			}
		}
		if got := strings.ReplaceAll(strings.Join(lines, ""), " ", ""); got != strings.ReplaceAll(long, " ", "") {
			t.Errorf("the lines give back %d characters, want %d", len(got), len(strings.ReplaceAll(long, " ", "")))
		}
	}
}

// TestEmptyReport (T6): a report without problems is a valid PDF of one page that says so.
func TestEmptyReport(t *testing.T) {
	out := renderWith(t, sample(), "")
	if out.pages != 1 {
		t.Errorf("pages = %d, want 1", out.pages)
	}
	if text := readPDF(t, out.data).text(); !strings.Contains(text, labelsOf("pt-BR")["empty"]) {
		t.Errorf("empty message not in the text:\n%s", text)
	}
}

// TestRecover (R5, prova de segurança): a report with nil fields and texts of 1 MiB gives an error or a PDF, never a panic; a font that
// the library cannot read is an error; and a panic of the library itself, here a Cell without a font, becomes an error of run.
func TestRecover(t *testing.T) {
	huge := strings.Repeat("x", 1<<20)
	odd := &report.Report{
		Findings: []report.Finding{{
			Title:    huge,
			Location: report.Location{Function: huge, File: huge, Line: -1},
			Evidence: []report.Evidence{{Metric: "", Unit: "", Value: math.NaN()}},
		}},
		Profiles: []report.ProfileSummary{{TopFlat: []report.FuncStat{{Function: huge, Value: 1}}}},
	}
	var buf bytes.Buffer
	_ = New().Export(context.Background(), &buf, odd, report.ExportOptions{})

	err := run(func() error {
		var p gopdf.GoPdf
		p.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
		p.AddPage()
		return p.Cell(nil, "sem fonte")
	})
	if err == nil {
		t.Fatal("a panic of the library did not become an error")
	}
	if err := New(WithFont([]byte("não é uma fonte"), nil)).Export(context.Background(), &buf, sample(finding()), report.ExportOptions{}); err == nil {
		t.Error("a font that is not TrueType did not fail the export")
	}
	if err := run(func() error { return nil }); err != nil {
		t.Errorf("run without panic: %v", err)
	}
}

// TestFontLicensePresent (R5, PRJ-12 §3.5): the license of the font is in fonts/ and THIRD_PARTY.md names the library and the font with
// their versions and licenses.
func TestFontLicensePresent(t *testing.T) {
	lic, err := os.ReadFile("fonts/Go-LICENSE.txt")
	if err != nil || len(bytes.TrimSpace(lic)) == 0 {
		t.Fatalf("fonts/Go-LICENSE.txt: %v", err)
	}
	if !strings.Contains(string(lic), "Bigelow & Holmes") {
		t.Error("the license file does not name the copyright holder of the font")
	}
	third, err := os.ReadFile("THIRD_PARTY.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"github.com/signintech/gopdf", "v0.38.6", "Go fonts", "2.010", "BSD-3", "Go-Regular.ttf", "Go-Bold.ttf", "Go-Mono.ttf"} {
		if !strings.Contains(string(third), want) {
			t.Errorf("THIRD_PARTY.md does not say %q", want)
		}
	}
}

// TestLanguages (R5, RFC-0015 §3.1): the labels come in pt-BR, en-US and es-ES; a language without labels falls back to pt-BR, as the
// DOCX does.
func TestLanguages(t *testing.T) {
	for _, lang := range []string{"pt-BR", "en-US", "es-ES"} {
		c := labelsOf(lang)
		text := readPDF(t, export(t, sample(finding()), lang)).text()
		for _, want := range []string{c["report"], c["notice"], c["summary"]} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: %q not in the text", lang, want)
			}
		}
	}
	if text := readPDF(t, export(t, sample(finding()), "fr-FR")).text(); !strings.Contains(text, labelsOf("pt-BR")["summary"]) {
		t.Error("a language without labels did not fall back to pt-BR")
	}
}

// TestCanceled: a context already done stops the export with its error before anything is written.
func TestCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var buf bytes.Buffer
	if err := New().Export(ctx, &buf, sample(finding()), report.ExportOptions{}); err == nil || buf.Len() != 0 {
		t.Errorf("canceled export: err %v, %d bytes written", err, buf.Len())
	}
}

// TestWithScope (RFC-0011 §5 R7, §6, §9 T5): through the public handler of gopherscope, GET report.pdf answers 200 with the media type
// and the attachment name when the exporter is registered, and 404 exporter_unavailable without it.
func TestWithScope(t *testing.T) {
	s, err := gopherscope.New(gopherscope.WithService(testService), gopherscope.WithInsecureNoAuth(), gopherscope.WithExporter(New()))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	id := startSession(t, srv)
	resp, err := srv.Client().Get(srv.URL + "/sessions/" + id + "/report.pdf")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !bytes.HasPrefix(body, []byte("%PDF-")) {
		t.Fatalf("report.pdf: status %d, body starts %q", resp.StatusCode, body[:min(len(body), 400)])
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/pdf" {
		t.Errorf("Content-Type = %q", ct)
	}

	bare, err := gopherscope.New(gopherscope.WithInsecureNoAuth())
	if err != nil {
		t.Fatal(err)
	}
	srv2 := httptest.NewServer(bare.Handler())
	defer srv2.Close()
	id2 := startSession(t, srv2)
	resp2, err := srv2.Client().Get(srv2.URL + "/sessions/" + id2 + "/report.pdf")
	if err != nil {
		t.Fatal(err)
	}
	msg, _ := io.ReadAll(resp2.Body)
	_ = resp2.Body.Close()
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(msg, &e)
	if resp2.StatusCode != http.StatusNotFound || e.Error.Code != "exporter_unavailable" {
		t.Errorf("without WithExporter: status %d, code %q, want 404 exporter_unavailable", resp2.StatusCode, e.Error.Code)
	}
	// RFC-0011 §6: the 404 names the module to import (httpapi exporterHint).
	if !strings.Contains(string(msg), "github.com/fsvxavier/gopherscope/exporters/pdf") {
		t.Errorf("exporter_unavailable message = %s, want it to name the pdf module", msg)
	}
}

// startSession starts a session on srv and waits until its report is ready, as the root tests do.
func startSession(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	resp, err := srv.Client().Post(srv.URL+"/sessions", "application/json", strings.NewReader(`{"recipe":"cpu-high","window":"1s"}`))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST /sessions: status %d, want 202", resp.StatusCode)
	}
	for range 250 {
		r, err := srv.Client().Get(srv.URL + "/sessions/" + out.ID + "/report.json")
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Body.Close()
		if r.StatusCode == http.StatusOK {
			return out.ID
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("session %s did not end", out.ID)
	return ""
}

// TestFontsAndBranches covers the options and the branches the layout takes on profiles and findings: a font that the library cannot
// read fails the export, WithMonoFont replaces the stack font, a profile without frames says so, a profile without the sample type
// of its total uses the key with the unit, a zero total gives 0.00, a finding without stack has no stack block, and an evidence unit
// without a format fails the export (RFC-0015 §5 R3).
func TestFontsAndBranches(t *testing.T) {
	bad := []byte("não é uma fonte")
	for name, opt := range map[string]Option{"regular": WithFont(bad, nil), "bold": WithFont(nil, bad), "mono": WithMonoFont(bad)} {
		if err := New(opt).Export(context.Background(), io.Discard, sample(finding()), report.ExportOptions{}); err == nil {
			t.Errorf("%s: a font that is not TrueType did not fail the export", name)
		}
	}
	export(t, sample(finding()), "", WithMonoFont(defaultConfig().mono))

	r := sample(finding())
	noStack := finding()
	noStack.Stack = nil
	r.Findings = append(r.Findings, noStack)
	r.Profiles = append(r.Profiles, report.ProfileSummary{Kind: report.KindHeap})
	r.Profiles[0].SampleTypes = []report.SampleType{{Name: "alloc", Unit: "bytes"}}
	r.Profiles[0].Totals = map[string]int64{"alloc/bytes": 1000}
	text := readPDF(t, export(t, r, "")).text()
	if !strings.Contains(text, labelsOf("pt-BR")["no_table"]) || !strings.Contains(text, "40%") {
		t.Errorf("profiles: no-table line or the percentage with the sample type key is missing:\n%s", text)
	}
	if _, p := measuredShare("pt-BR", "bytes", 1, 0); p != "0%" {
		t.Errorf("share of a zero total = %q, want 0%%", p)
	}
	if _, p := measuredShare("en-US", "bytes", 1, 4); p != "25%" {
		t.Errorf("share = %q, want 25%%", p)
	}
	if v, _ := measuredShare("pt-BR", "furlong", 3, 4); v != "3 furlong" {
		t.Errorf("value of a unit without format = %q, want it raw with its unit", v)
	}

	bad2 := finding()
	bad2.Evidence = []report.Evidence{{Metric: "x", Unit: "furlong", Value: 1}}
	var buf bytes.Buffer
	if err := New().Export(context.Background(), &buf, sample(bad2), report.ExportOptions{}); err == nil {
		t.Error("an evidence unit without a format did not fail the export")
	}
}

// failWriter fails every write.
type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

// TestEmptyFieldsAndHostileText (R5): empty cells (a function absent from TopCum, an empty title or origin) must not fail the export,
// which gopdf does for an empty text to wrap (found as an intermittent 500 on report.pdf); control, bidirectional and NUL characters
// become spaces, and a text over maxRunes is cut with "...".
func TestEmptyFieldsAndHostileText(t *testing.T) {
	f := finding()
	f.Title = ""
	f.Location.Function = "pkg.\x00Fn\u202egnp.\n\tx"
	f.Fix = ""
	r := sample(f)
	r.Profiles[0].TopFlat = append(r.Profiles[0].TopFlat, report.FuncStat{Function: "so.flat", Value: 5})
	r.Profiles[0].TopCum = nil
	r.Session.FinishedAt = time.Time{}
	text := readPDF(t, export(t, r, "en-US")).text()
	if !strings.Contains(text, "—") || !strings.Contains(text, "so.flat") {
		t.Errorf("rows without a cumulative value are missing:\n%s", text)
	}
	for _, bad := range []string{"\x00", "\u202e"} {
		if strings.Contains(text, bad) {
			t.Errorf("control character %q reached the text", bad)
		}
	}
	if got := clean(strings.Repeat("ç", maxRunes+5)); len([]rune(got)) != maxRunes+3 || !strings.HasSuffix(got, "...") {
		t.Errorf("clean did not cut a long text: %d runes", len([]rune(got)))
	}
	if d := sessionDate(time.Time{}); d != "—" {
		t.Errorf("zero session date = %q", d)
	}
}

// TestExportErrors (R5): a writer that fails, a context that ends between two problems and a font the library cannot read each return
// an error, never a partial success.
func TestExportErrors(t *testing.T) {
	r := sample(finding())
	if err := New().Export(context.Background(), failWriter{}, r, report.ExportOptions{}); err == nil {
		t.Error("a failing writer did not fail the export")
	}
	ctx, cancel := context.WithCancel(context.Background())
	many := make([]report.Finding, 5)
	for i := range many {
		many[i] = finding()
	}
	cancel()
	if err := New().Export(ctx, io.Discard, sample(many...), report.ExportOptions{}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled context: err = %v", err)
	}
	for _, c := range []config{{}, {regular: defaultConfig().regular}, {regular: defaultConfig().regular, bold: defaultConfig().bold}} {
		if _, err := newDocument(c, "", 0); err == nil {
			t.Error("newDocument accepted a missing font")
		}
	}
}

// TestLongTextTime (R5, shortcut of clean): a function name of 1 MiB is cut and the export stays fast.
func TestLongTextTime(t *testing.T) {
	f := finding()
	f.Location.Function = strings.Repeat("x", 1<<20)
	start := time.Now()
	export(t, sample(f), "")
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("export of a 1 MiB name took %v", d)
	}
}

// update regrava testdata/sample.pdf: go test -count=1 -run TestWriteSample . -args -update. Sem a flag o teste não faz nada.
var update = flag.Bool("update", false, "regrava testdata/sample.pdf")

// TestWriteSample writes testdata/sample.pdf for the manual check T7 (RFC-0011 §9): pt-BR, accents, several problems, a top table with
// the own and the cumulative values, and a function name of more than 300 characters. It only runs with -update.
func TestWriteSample(t *testing.T) {
	if !*update {
		t.Skip("sem -update: testdata/sample.pdf não é regravado")
	}
	fs := []report.Finding{finding()}
	long := finding()
	long.Title = "Contenção em função com nome muito longo"
	long.Location.Function = strings.Repeat("github.com/fsvxavier/gopherscope/exemplo.", 8) + "Calcular"
	fs = append(fs, long)
	for i := range 12 {
		f := finding()
		f.Title = fmt.Sprintf("Alocação excessiva em função crítica %d", i+1)
		fs = append(fs, f)
	}
	r := sample(fs...)
	r.Summary = report.Summary{Counts: map[string]int64{"high": int64(len(fs))}, MaxSeverity: report.SeverityHigh}
	r.Profiles[0].TopFlat = append(r.Profiles[0].TopFlat,
		report.FuncStat{Function: "pedidos.Validar", Value: 250, Origin: report.OriginUser},
		report.FuncStat{Function: "encoding/json.Marshal", Value: 90, Origin: report.OriginStdlib})
	r.Profiles[0].TopCum = append(r.Profiles[0].TopCum, report.FuncStat{Function: "pedidos.Validar", Value: 300, Origin: report.OriginUser})
	var buf bytes.Buffer
	if err := New().Export(context.Background(), &buf, r, report.ExportOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("testdata/sample.pdf", buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestFindingMovesTitleToNewPage (R5): a problem whose title, gap and first field line do not fit at the foot of the page starts the
// next page, so no title is left alone there; with room to spare it stays on the page.
func TestFindingMovesTitleToNewPage(t *testing.T) {
	d, err := newDocument(defaultConfig(), "pt-BR", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.newPage(); err != nil {
		t.Fatal(err)
	}
	f := finding()
	d.y = bottom - 20
	if err := d.finding(&f, true); err != nil {
		t.Fatal(err)
	}
	if d.page != 2 {
		t.Errorf("title at the foot of page 1: the document has page %d, want 2", d.page)
	}
	d.y = top
	if err := d.finding(&f, true); err != nil {
		t.Fatal(err)
	}
	if d.page != 2 {
		t.Errorf("problem with room on page 2: the document has page %d, want 2", d.page)
	}
}
