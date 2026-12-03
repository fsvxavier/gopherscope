// File docx_test.go tests the DOCX exporter against RFC-0011 §5 R4, R6 and §9 T3, T4, T6, T7 and against the contract of ADR-0010.

package docx

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"flag"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// update rewrites testdata/sample.docx when set: go test -run TestWriteSample -update ./render/docx/...
var update = flag.Bool("update", false, "rewrite testdata/sample.docx")

// partNames is the set of parts of the package, in the order the exporter writes them (RFC-0011 §5 R4 and the revision of §10.1).
var partNames = []string{"[Content_Types].xml", "_rels/.rels", "word/_rels/document.xml.rels", "word/document.xml", "word/styles.xml"}

// fixture returns the fixed full report of the HTML exporter, which has findings and profiles.
func fixture(t *testing.T) *report.Report {
	t.Helper()
	return fullReport(t)
}

// fullReport loads the fixed Report of render/html/testdata/report_full.json, which report.Decode validates.
func fullReport(t *testing.T) *report.Report {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "html", "testdata", "report_full.json"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := report.Decode(data)
	if err != nil {
		t.Fatalf("report.Decode: %v", err)
	}
	return r
}

// export runs the exporter on r in lang and returns the bytes.
func export(t *testing.T, r *report.Report, lang string) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := New().Export(context.Background(), &buf, r, report.ExportOptions{Lang: lang}); err != nil {
		t.Fatalf("Export: %v", err)
	}
	return buf.Bytes()
}

// unzip returns the parts of the package by name, and the names in the order of the archive.
func unzip(t *testing.T, b []byte) (map[string]string, []string) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	parts := map[string]string{}
	var names []string
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		parts[f.Name] = string(data)
		names = append(names, f.Name)
	}
	return parts, names
}

// wellFormed decodes every token of s and fails the test when the XML is not well formed.
func wellFormed(t *testing.T, name, s string) {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(s))
	for {
		_, err := d.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Fatalf("%s is not well formed: %v", name, err)
		}
	}
}

// text returns the character data of every w:t element of document.xml, in order.
func text(t *testing.T, doc string) string {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(doc))
	var b strings.Builder
	in := false
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return b.String()
		}
		if err != nil {
			t.Fatalf("document.xml: %v", err)
		}
		switch v := tok.(type) {
		case xml.StartElement:
			in = v.Name.Local == "t"
		case xml.EndElement:
			in = false
		case xml.CharData:
			if in {
				b.Write(v)
				b.WriteByte('\n')
			}
		}
	}
}

// TestParts (T3): the package opens as a ZIP, holds exactly the parts of the list, each one is well-formed XML, and [Content_Types].xml
// declares the main document and the styles.
func TestParts(t *testing.T) {
	parts, names := unzip(t, export(t, fixture(t), "pt-BR"))
	if strings.Join(names, ",") != strings.Join(partNames, ",") {
		t.Fatalf("parts = %v, want %v", names, partNames)
	}
	for _, n := range names {
		wellFormed(t, n, parts[n])
	}
	ct := parts["[Content_Types].xml"]
	for _, want := range []string{
		`/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"`,
		`/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"`,
	} {
		if !strings.Contains(ct, want) {
			t.Errorf("[Content_Types].xml lacks %s", want)
		}
	}
}

// TestContent (T3): the title with the service, the notice, the summary, one block per finding and the top table of each profile come in
// this order.
func TestContent(t *testing.T) {
	r := fixture(t)
	r.Localize("pt-BR") // the titles are the texts of the catalog, as the exporter renders them
	parts, _ := unzip(t, export(t, r, "pt-BR"))
	doc := parts["word/document.xml"]
	txt := text(t, doc)
	marks := []string{r.Session.Service, catalog("pt-BR")["notice"], catalog("pt-BR")["summary"], r.Findings[0].Title,
		catalog("pt-BR")["profiles"]}
	last := -1
	for _, m := range marks {
		i := strings.Index(txt, m)
		if i < 0 {
			t.Fatalf("document lacks %q", m)
		}
		if i <= last {
			t.Fatalf("%q comes before the element of the previous mark", m)
		}
		last = i
	}
	for _, f := range r.Findings {
		if !strings.Contains(txt, f.Title) || !strings.Contains(txt, f.Location.File) {
			t.Errorf("finding %q lacks its title or its file", f.Code)
		}
	}
	// The fixture profiles have no table (no top_flat), so the top table is checked on a profile with 25 functions: 20 rows and the header.
	r.Profiles[0].TopFlat = nil
	for i := range 25 {
		r.Profiles[0].TopFlat = append(r.Profiles[0].TopFlat, report.FuncStat{Function: "f" + strconv.Itoa(i), Value: int64(100 - i)})
	}
	doc = parts2(t, r)
	if n := strings.Count(doc, "<w:tbl>"); n != 1 {
		t.Errorf("tables = %d, want 1 (only the profile with frames)", n)
	}
	if n := strings.Count(doc, "<w:tr>"); n != 21 {
		t.Errorf("table rows = %d, want 21 (header and 20 functions)", n)
	}
}

// parts2 returns word/document.xml of r in pt-BR.
func parts2(t *testing.T, r *report.Report) string {
	t.Helper()
	parts, _ := unzip(t, export(t, r, "pt-BR"))
	return parts["word/document.xml"]
}

// TestStyles: the styles used in document.xml exist in styles.xml.
func TestStyles(t *testing.T) {
	parts, _ := unzip(t, export(t, fixture(t), "pt-BR"))
	styles := parts["word/styles.xml"]
	used := map[string]bool{}
	for _, m := range regexp.MustCompile(`w:pStyle w:val="([^"]+)"`).FindAllStringSubmatch(parts["word/document.xml"], -1) {
		used[m[1]] = true
	}
	for _, want := range []string{"Title", "Heading1", "Heading2", "Heading3", "Code"} {
		if !used[want] {
			t.Errorf("style %s is not used by the document", want)
		}
	}
	for name := range used {
		if !strings.Contains(styles, `w:styleId="`+name+`"`) {
			t.Errorf("style %s is used but not in styles.xml", name)
		}
	}
}

// TestEscape (T4): function `a<b>&"c"` and file `x'y.go` give well-formed XML, and the text read back is the original.
func TestEscape(t *testing.T) {
	r := fixture(t)
	const fn, file = `a<b>&"c"`, `x'y.go`
	r.Findings[0].Location.Function = fn
	r.Findings[0].Location.File = file
	parts, _ := unzip(t, export(t, r, "pt-BR"))
	wellFormed(t, "word/document.xml", parts["word/document.xml"])
	txt := text(t, parts["word/document.xml"])
	if !strings.Contains(txt, fn) || !strings.Contains(txt, file) {
		t.Errorf("text read back lacks %q or %q", fn, file)
	}
}

// TestControlChars: a function with NUL and VT gives the invalid characters as U+FFFD, and the XML stays well formed.
func TestControlChars(t *testing.T) {
	r := fixture(t)
	r.Findings[0].Location.Function = "f\x00g\x0bh￾i"
	parts, _ := unzip(t, export(t, r, "pt-BR"))
	wellFormed(t, "word/document.xml", parts["word/document.xml"])
	if !strings.Contains(text(t, parts["word/document.xml"]), "f�g�h�i") {
		t.Error("control characters were not replaced by U+FFFD")
	}
}

// TestPreserveSpace: leading blanks survive, because the text element carries xml:space="preserve".
func TestPreserveSpace(t *testing.T) {
	r := fixture(t)
	r.Findings[0].Location.Function = "  indentado"
	parts, _ := unzip(t, export(t, r, "pt-BR"))
	doc := parts["word/document.xml"]
	if !strings.Contains(doc, `<w:t xml:space="preserve">`) {
		t.Error("w:t without xml:space=\"preserve\"")
	}
	if !strings.Contains(text(t, doc), "  indentado") {
		t.Error("leading blanks were lost")
	}
}

// TestNotice (R6): the notice comes before the summary, with the service and the date, in the language asked.
func TestNotice(t *testing.T) {
	r := fixture(t)
	parts, _ := unzip(t, export(t, r, "en-US"))
	txt := text(t, parts["word/document.xml"])
	n := strings.Index(txt, catalog("en-US")["notice"])
	s := strings.Index(txt, catalog("en-US")["summary"])
	if n < 0 || s < 0 || n > s {
		t.Fatalf("notice at %d, summary at %d: the notice must come first", n, s)
	}
	if !strings.Contains(txt, r.Session.Service) {
		t.Error("notice lacks the service")
	}
}

// TestEmptyReport (T6): a report without findings gives a valid document that says so.
func TestEmptyReport(t *testing.T) {
	r := fixture(t)
	r.Findings = nil
	parts, _ := unzip(t, export(t, r, "pt-BR"))
	wellFormed(t, "word/document.xml", parts["word/document.xml"])
	if !strings.Contains(text(t, parts["word/document.xml"]), "Nenhum problema encontrado") {
		t.Error("empty report lacks the sentence")
	}
}

// TestDeterministic: two exports of the same report give identical bytes (fixed time in the ZIP entries, fixed order of the maps).
func TestDeterministic(t *testing.T) {
	r := fixture(t)
	if !bytes.Equal(export(t, r, "pt-BR"), export(t, r, "pt-BR")) {
		t.Fatal("two exports of the same report differ")
	}
}

// TestNoImage: the package has no image part and no relationship to one.
func TestNoImage(t *testing.T) {
	parts, names := unzip(t, export(t, fixture(t), "pt-BR"))
	for _, n := range names {
		if strings.Contains(n, "media/") {
			t.Errorf("image part %s", n)
		}
	}
	if strings.Contains(parts["word/_rels/document.xml.rels"], "/image") {
		t.Error("relationship to an image")
	}
}

// TestLang: en-US changes the labels and the texts of the catalog.
func TestLang(t *testing.T) {
	parts, _ := unzip(t, export(t, fixture(t), "en-US"))
	txt := text(t, parts["word/document.xml"])
	if !strings.Contains(txt, catalog("en-US")["summary"]) || strings.Contains(txt, catalog("pt-BR")["summary"]) {
		t.Error("en-US did not change the labels")
	}
}

// TestContentType: Format and ContentType are the ones of RFC-0011 §4.1 and of the route.
func TestContentType(t *testing.T) {
	e := New()
	if e.Format() != "docx" {
		t.Errorf("Format = %q", e.Format())
	}
	if e.ContentType() != "application/vnd.openxmlformats-officedocument.wordprocessingml.document" {
		t.Errorf("ContentType = %q", e.ContentType())
	}
}

// TestCancelled: a context that is done before the export gives its error and writes nothing.
func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var buf bytes.Buffer
	if err := New().Export(ctx, &buf, fixture(t), report.ExportOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if buf.Len() != 0 {
		t.Error("bytes written after cancellation")
	}
}

// failWriter fails on every write, so the error of the final write reaches the caller.
type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

// TestWriteError: the error of the writer is returned.
func TestWriteError(t *testing.T) {
	if err := New().Export(context.Background(), failWriter{}, fixture(t), report.ExportOptions{}); err == nil {
		t.Fatal("no error from a writer that fails")
	}
}

// TestWriteSample writes testdata/sample.docx from the full fixture; it runs only with -update (Passo 6 of BE-F3-002).
func TestWriteSample(t *testing.T) {
	if !*update {
		t.Skip("run with -update to rewrite testdata/sample.docx")
	}
	if err := os.MkdirAll("testdata", 0o755); err != nil {
		t.Fatal(err)
	}
	// The fixture profiles have no top_flat, so the sample gets one table per profile: the table is what a reader is most likely to reject.
	r := fixture(t)
	for i := range r.Profiles {
		r.Profiles[i].TopFlat = []report.FuncStat{{Function: "main.hot<T>", Value: 600, Origin: "user"}, {Function: "runtime.mallocgc", Value: 300}}
		r.Profiles[i].TopCum = []report.FuncStat{{Function: "main.hot<T>", Value: 900}}
	}
	if err := os.WriteFile(filepath.Join("testdata", "sample.docx"), export(t, r, "pt-BR"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestCatalogKeys: the three catalogs have the same keys, so no label falls back by mistake.
func TestCatalogKeys(t *testing.T) {
	want := catalog("pt-BR")
	for _, lang := range []string{"en-US", "es-ES"} {
		got := catalog(lang)
		if len(got) != len(want) {
			t.Errorf("%s has %d keys, pt-BR has %d", lang, len(got), len(want))
		}
		for k := range want {
			if _, ok := got[k]; !ok {
				t.Errorf("%s lacks key %s", lang, k)
			}
		}
	}
}

// TestLangFallback: a language without a catalog is rendered in pt-BR, and an empty one keeps the stored texts.
func TestLangFallback(t *testing.T) {
	parts, _ := unzip(t, export(t, fixture(t), "xx"))
	if !strings.Contains(text(t, parts["word/document.xml"]), catalog("pt-BR")["summary"]) {
		t.Error("unknown language did not fall back to pt-BR")
	}
	parts, _ = unzip(t, export(t, fixture(t), ""))
	if !strings.Contains(text(t, parts["word/document.xml"]), catalog("pt-BR")["summary"]) {
		t.Error("empty language did not use pt-BR labels")
	}
}

// TestTopRowsAndTotals: a function in TopCum gets its cumulative cells, one missing from it leaves them empty, and a profile without
// sample types has a total of zero, so its shares are zero.
func TestTopRowsAndTotals(t *testing.T) {
	ps := report.ProfileSummary{
		Kind:    "cpu",
		TopFlat: []report.FuncStat{{Function: "a", Value: 50}, {Function: "b", Value: 10}},
		TopCum:  []report.FuncStat{{Function: "a", Value: 80}},
	}
	ps.SampleTypes = []report.SampleType{{Name: "samples", Unit: "count"}}
	ps.Totals = map[string]int64{"samples/count": 200}
	rows := topRowsOf("en-US", ps)
	if rows[0][2] != "25%" || rows[0][4] != "40%" {
		t.Errorf("row a shares = %v", rows[0])
	}
	if rows[1][3] != "" || rows[1][4] != "" {
		t.Errorf("row b without cum = %v", rows[1])
	}
	if got := sampleTotal(report.ProfileSummary{}); got != 0 {
		t.Errorf("sampleTotal without types = %d", got)
	}
	if rows := topRowsOf("en-US", report.ProfileSummary{TopFlat: []report.FuncStat{{Function: "z", Value: 5}}}); rows[0][2] != "0%" {
		t.Errorf("share without total = %v", rows[0])
	}
}

// TestTopHumanUnits (B2): the top table shows the values in human units of the default sample type, with the decimal separator of
// the language, and the shares as percentages of that language.
func TestTopHumanUnits(t *testing.T) {
	ps := report.ProfileSummary{
		Kind:        "cpu",
		SampleTypes: []report.SampleType{{Name: "samples", Unit: "count"}, {Name: "cpu", Unit: "nanoseconds"}},
		Totals:      map[string]int64{"cpu": 2_000_000_000},
		TopFlat:     []report.FuncStat{{Function: "hot", Value: 1_500_000_000}},
	}
	for _, c := range []struct{ lang, value, share string }{
		{"pt-BR", "1,5 s", "75%"},
		{"es-ES", "1,5 s", "75%"},
		{"en-US", "1.5 s", "75%"},
	} {
		row := topRowsOf(c.lang, ps)[0]
		if row[1] != c.value || row[2] != c.share {
			t.Errorf("%s: value %q share %q, want %q %q", c.lang, row[1], row[2], c.value, c.share)
		}
	}
}

// TestSessionDate (B3): a session without an end time shows a dash, and a session with one shows it in UTC.
func TestSessionDate(t *testing.T) {
	if got := sessionDate(time.Time{}); got != "—" {
		t.Errorf("zero time = %q, want a dash", got)
	}
	if got := sessionDate(time.Date(2026, 11, 28, 5, 4, 0, 0, time.UTC)); got != "2026-11-28 05:04 UTC" {
		t.Errorf("date = %q", got)
	}
	r := fixture(t)
	r.Session.FinishedAt = time.Time{}
	parts, _ := unzip(t, export(t, r, "pt-BR"))
	if txt := text(t, parts["word/document.xml"]); strings.Contains(txt, "0001-01-01") || !strings.Contains(txt, "—") {
		t.Error("zero session end shows the zero time instead of a dash")
	}
}

// TestTableStructure: every table has a w:tblGrid with one w:gridCol per column, and every cell ends with a paragraph, which Word needs;
// a table is followed by a paragraph, so the document never ends with a table or has two in a row.
func TestTableStructure(t *testing.T) {
	r := fixture(t)
	for i := range r.Profiles {
		r.Profiles[i].TopFlat = []report.FuncStat{{Function: "f", Value: 1}}
	}
	doc := parts2(t, r)
	if n := strings.Count(doc, "<w:tbl>"); n != 2 {
		t.Fatalf("tables = %d, want 2", n)
	}
	if n := strings.Count(doc, "<w:gridCol "); n != 12 {
		t.Errorf("gridCol = %d, want 12 (6 per table)", n)
	}
	if strings.Contains(doc, "</w:tbl><w:tbl>") || strings.Contains(doc, "</w:tbl></w:body>") {
		t.Error("a table is followed by another table or by the end of the body")
	}
	if n := strings.Count(doc, "<w:tc><w:tcPr>"); n != strings.Count(doc, "</w:p></w:tc>") {
		t.Errorf("a cell does not end with a paragraph")
	}
}

// TestInvalidXMLChars: every character that XML 1.0 forbids comes out as U+FFFD, in a function, a file and a fix, so Word never gets
// a character it refuses; the tab, the line feed and the carriage return stay legal.
func TestInvalidXMLChars(t *testing.T) {
	bad := "\x00\x01\x08\x0b\x0c\x0e\x1f\ufffe\uffff\xff"
	r := fixture(t)
	r.Findings[0].Location.Function = "fn" + bad
	r.Findings[0].Location.File = "f" + bad + ".go"
	r.Findings[0].Fix = "fix" + bad
	doc := parts2(t, r)
	wellFormed(t, "document.xml", doc)
	for _, c := range []string{"\x00", "\x01", "\x08", "\x0b", "\x0c", "\x0e", "\x1f", "\ufffe", "\uffff"} {
		if strings.Contains(doc, c) {
			t.Errorf("document.xml keeps the forbidden character %U", []rune(c)[0])
		}
	}
}

// TestEntryNames: no entry of the ZIP has a path that leaves the package (no "..", no leading slash, no backslash).
func TestEntryNames(t *testing.T) {
	_, names := unzip(t, export(t, fixture(t), "pt-BR"))
	for _, n := range names {
		if strings.Contains(n, "..") || strings.HasPrefix(n, "/") || strings.Contains(n, "\\") {
			t.Errorf("unsafe entry name %q", n)
		}
	}
}

// TestUnknownUnit: an evidence whose unit has no format fails the export before any byte is written (RFC-0015 §5 R3).
func TestUnknownUnit(t *testing.T) {
	r := fixture(t)
	r.Findings[0].Evidence[0].Unit = "parsecs"
	var buf bytes.Buffer
	if err := New().Export(context.Background(), &buf, r, report.ExportOptions{}); err == nil {
		t.Fatal("no error for a unit without format")
	}
	if buf.Len() != 0 {
		t.Error("bytes written despite the error")
	}
	r = fixture(t)
	r.Findings[0].Evidence[0].Threshold = math.NaN() // the threshold is formatted too, so its error also stops the export
	if err := New().Export(context.Background(), &buf, r, report.ExportOptions{}); err == nil {
		t.Fatal("no error for a non-finite threshold")
	}
}

// TestSampleTotalByName: the total is found by the name of the sample type alone as well as by "name/unit".
func TestSampleTotalByName(t *testing.T) {
	ps := report.ProfileSummary{SampleTypes: []report.SampleType{{Name: "inuse_space", Unit: "bytes"}}, Totals: map[string]int64{"inuse_space": 7}}
	if got := sampleTotal(ps); got != 7 {
		t.Errorf("sampleTotal = %d, want 7", got)
	}
}
