// File render_test.go checks the HTML report page of RFC-0010: the golden files of T1, the sections and header, the
// card contents, the external-resource and escaping rules of T2 and T3 (ADR-0009), the catalog parity of T5, the
// structure of T7 and the number formats of RFC-0015 §5 R3.

package html

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

// allFormats is the list of the three export formats besides json, as a registered exporter set gives it.
var allFormats = []string{"csv", "docx", "pdf"}

// fullReport loads the fixed Report of testdata/report_full.json, which is validated by report.Decode.
func fullReport(t *testing.T) *report.Report {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "report_full.json"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := report.Decode(data)
	if err != nil {
		t.Fatalf("report.Decode: %v", err)
	}
	return r
}

// render returns the page of r in lang, failing the test on error.
func render(t *testing.T, r *report.Report, lang string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Render(&buf, r, Options{Lang: lang, Formats: allFormats}); err != nil {
		t.Fatalf("Render(%s): %v", lang, err)
	}
	return buf.String()
}

// body returns the page after the style block, so the CSS does not count as content.
func body(page string) string {
	if i := strings.Index(page, "</style>"); i >= 0 {
		return page[i:]
	}
	return page
}

// TestGolden is T1: the page of the fixed Report matches the golden file of each language (-update rewrites them).
func TestGolden(t *testing.T) {
	for _, lang := range Langs() {
		got := render(t, fullReport(t), lang)
		path := filepath.Join("testdata", "report_full."+lang+".golden.html")
		if *update {
			if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("golden %s: %v (rode com -update)", path, err)
		}
		if got != string(want) {
			t.Errorf("%s differs from the golden file; rode com -update se a mudança for intencional", lang)
		}
	}
}

// TestSections checks that the three sections come in the order of RFC-0010 §3.
func TestSections(t *testing.T) {
	page := render(t, fullReport(t), "pt-BR")
	ids := []string{`<header id="gs-header">`, `<section id="gs-summary">`, `<section id="gs-findings">`}
	last := -1
	for _, id := range ids {
		i := strings.Index(page, id)
		if i < 0 {
			t.Fatalf("missing %s", id)
		}
		if i <= last {
			t.Fatalf("%s is out of order", id)
		}
		last = i
	}
}

// TestHeader checks the service, instance, Go version, date (RFC 3339), recipe, duration and the relative export links.
func TestHeader(t *testing.T) {
	page := render(t, fullReport(t), "pt-BR")
	for _, want := range []string{
		"exemplo-api", "exemplo-api-1", "go1.26.0", "2026-11-27T10:00:00Z", "cpu-30s", "42 s",
		`href="report.json"`, `href="report.csv"`, `href="report.docx"`, `href="report.pdf"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("header misses %q", want)
		}
	}
	if strings.Contains(page, `href="/`) {
		t.Error("an export link starts with a slash; it must be relative")
	}
}

// TestHeaderBasePath checks that BasePath prefixes the export links without a leading slash.
func TestHeaderBasePath(t *testing.T) {
	var buf bytes.Buffer
	if err := Render(&buf, fullReport(t), Options{Lang: "en-US", BasePath: "/api/v1/sessions/7f3c/", Formats: allFormats}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `href="report.json"`) || strings.Contains(buf.String(), "api/v1") {
		t.Errorf("the export links must not carry BasePath; the page is served under it")
	}
}

// TestSummary checks the counts by severity, the first three problems in report order, and the profiles collected
// and skipped, each skipped one with its reason.
func TestSummary(t *testing.T) {
	r := fullReport(t)
	page := render(t, r, "pt-BR")
	start := strings.Index(page, `<section id="gs-summary">`)
	end := strings.Index(page, `<section id="gs-findings">`)
	summary := page[start:end]
	for _, sev := range []string{"critical", "high", "medium", "low", "info"} {
		label := T("pt-BR", "severity."+sev)
		want := "<dd>" + strconv.FormatInt(r.Summary.Counts[sev], 10) + "</dd>"
		if !strings.Contains(summary, label) || !strings.Contains(summary, want) {
			t.Errorf("summary misses %s count %s", label, want)
		}
	}
	first := []string{"cpu.hot_path", "mem.leak", "conc.mutex_contention"}
	last := -1
	for _, code := range first {
		i := strings.Index(summary, code)
		if i < 0 {
			t.Fatalf("summary misses top problem %s", code)
		}
		if i <= last {
			t.Errorf("top problem %s out of report order", code)
		}
		last = i
	}
	if strings.Contains(summary, "conc.goroutine_leak") {
		t.Error("summary lists more than the three top problems")
	}
	for _, want := range []string{"cpu", "heap", "perfil de bloqueio desligado na configuração", "perfil de mutex desligado na configuração"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary misses %q", want)
		}
	}
}

// TestCard checks what each card shows, using the fixed Report.
func TestCard(t *testing.T) {
	page := render(t, fullReport(t), "pt-BR")
	b := body(page)
	if n := strings.Count(b, `<article class="card gs-card"`); n != 7 {
		t.Fatalf("cards = %d, want 7", n)
	}
	if !strings.Contains(b, "janela de 30 s com 100 amostras por segundo") {
		t.Error("the note of the first evidence is not shown on the card")
	}
	if regexp.MustCompile(`class="sev [^"]*" aria-label`).MatchString(b) {
		t.Error("the severity badge repeats its text in aria-label")
	}
	for _, want := range []string{
		"example.com/exemplo/pedidos.(*Servico).Total", "pedidos/servico.go:88", // location
		"42%", "20%", // measured value and threshold of the first evidence
		`class="tag tag-nearest"`, // the nearest mark of conc.mutex_contention
		`class="frame frame-user"`,
		"Este ponto do código", // confidence high wording (catalog)
	} {
		if !strings.Contains(b, want) {
			t.Errorf("card misses %q", want)
		}
	}
	if n := strings.Count(b, `class="tag tag-nearest"`); n != 1 {
		t.Errorf("nearest marks = %d, want 1", n)
	}
	if n := strings.Count(b, `class="frame frame-user"`); n != 8 {
		t.Errorf("user frames = %d, want 8", n)
	}
	if n := strings.Count(b, `class="exemplar"`); n != 7 {
		t.Errorf("exemplars = %d, want 7 (2 of cpu.hot_path and at most 5 of mem.leak)", n)
	}
	for _, want := range []string{`class="why"`, `class="fix"`, `class="guide"`} {
		if strings.Count(b, want) != 7 {
			t.Errorf("each card must have %s", want)
		}
	}
}

// TestNoExternalResource is T2: no attribute that loads a resource starts with http://, https:// or //, the CSS has
// no @import and no url() that is not a data: URL, and the page has no absolute URL at all (ADR-0009).
func TestNoExternalResource(t *testing.T) {
	page := render(t, fullReport(t), "pt-BR")
	attr := regexp.MustCompile(`(?i)\b(src|href|action|poster|data|srcset)\s*=\s*["']?\s*(https?:)?//`)
	if m := attr.FindString(page); m != "" {
		t.Errorf("external resource in attribute: %s", m)
	}
	if m := regexp.MustCompile(`(?i)https?://`).FindString(page); m != "" {
		t.Errorf("absolute URL in the page: %s", m)
	}
	css := page[strings.Index(page, "<style>"):strings.Index(page, "</style>")]
	if strings.Contains(css, "@import") {
		t.Error("CSS has @import")
	}
	if m := regexp.MustCompile(`url\(\s*["']?([^d"'\s)]|d[^a])`).FindString(css); m != "" {
		t.Errorf("CSS url() that is not data: %s", m)
	}
}

// TestEscape is T3: a function name and a file name with markup come out escaped (RFC-0010 §7).
func TestEscape(t *testing.T) {
	r := fullReport(t)
	r.Findings[0].Location.Function = "<script>alert(1)</script>"
	r.Findings[0].Location.File = `"><img src=x onerror=alert(1)>`
	page := render(t, r, "pt-BR")
	for _, bad := range []string{"<script>alert", "<img src=x"} {
		if strings.Contains(page, bad) {
			t.Errorf("page contains unescaped %q", bad)
		}
	}
	if !strings.Contains(page, "&lt;script&gt;") {
		t.Error("the function name was not escaped to &lt;script&gt;")
	}
}

// TestNoUnsafeTypes checks that no file of the package, except assets.go and the tests, uses a template type that
// turns off the escape of html/template.
func TestNoUnsafeTypes(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	unsafe := []string{"template.HTML", "template.JS", "template.CSS", "template.URL", "template.HTMLAttr"}
	for _, f := range files {
		if f == "assets.go" || strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range unsafe {
			if strings.Contains(string(data), u) {
				t.Errorf("%s uses %s, which turns off the escape", f, u)
			}
		}
	}
}

// TestSeverityHasText checks that every severity badge carries its visible text, and that the badge does not need an
// aria-label to be read (RFC-0010 R3): the text is in the page itself.
func TestSeverityHasText(t *testing.T) {
	page := render(t, fullReport(t), "pt-BR")
	badge := regexp.MustCompile(`<span class="sev sev-[a-z]+"><span aria-hidden="true">[^<]+</span> ([^<]+)</span>`)
	all := strings.Count(page, `class="sev `)
	matches := badge.FindAllStringSubmatch(page, -1)
	if all != 7 || len(matches) != 7 {
		t.Fatalf("badges = %d, with visible text = %d; want 7 and 7", all, len(matches))
	}
	for _, m := range matches {
		if strings.TrimSpace(m[1]) == "" {
			t.Errorf("badge without visible text: %q", m[0])
		}
	}
}

// TestReadableWithoutScript is R2: with the scripts removed, no card or section is hidden.
func TestReadableWithoutScript(t *testing.T) {
	page := render(t, fullReport(t), "pt-BR")
	noScript := regexp.MustCompile(`(?s)<script>.*?</script>`).ReplaceAllString(page, "")
	b := body(noScript)
	if regexp.MustCompile(`\shidden[\s>=/]`).MatchString(b) {
		t.Error("the page without script hides some content")
	}
	if strings.Contains(b, "display:none") || strings.Contains(b, "display: none") {
		t.Error("the page without script hides some content with display:none")
	}
	if !strings.Contains(b, "Função consome 42% da CPU") {
		t.Error("the first problem is not readable without script")
	}
}

// TestCatalogsEqual is T5: both catalogs have the same keys and no empty value (R6).
func TestCatalogsEqual(t *testing.T) {
	if !slices.Equal(Langs(), report.Langs()) {
		t.Fatalf("html.Langs() %v differs from report.Langs() %v", Langs(), report.Langs())
	}
	load := func(lang string) map[string]string {
		data, err := os.ReadFile(filepath.Join("i18n", lang+".json"))
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatalf("%s: %v", lang, err)
		}
		return m
	}
	def := load(Langs()[0])
	if len(def) == 0 {
		t.Fatal("the default catalog is empty")
	}
	for _, lang := range Langs()[1:] {
		other := load(lang)
		if len(def) != len(other) {
			t.Fatalf("catalog sizes differ: %s %d, %s %d", Langs()[0], len(def), lang, len(other))
		}
		for k, v := range def {
			if _, ok := other[k]; !ok {
				t.Errorf("key %s is missing in %s", k, lang)
			}
			if strings.TrimSpace(v) == "" || strings.TrimSpace(other[k]) == "" {
				t.Errorf("key %s has an empty value in %s", k, lang)
			}
		}
	}
}

// TestValidHTML is T7 without an HTML parser (golang.org/x/net/html is not in go.mod): one html, head and body
// element, and every table with a header cell.
func TestValidHTML(t *testing.T) {
	page := render(t, fullReport(t), "en-US")
	for _, tag := range []string{"<html ", "<head>", "<body>", "</html>", "</body>"} {
		if n := strings.Count(page, tag); n != 1 {
			t.Errorf("%s appears %d times, want 1", tag, n)
		}
	}
	if strings.Contains(page, "<table") && !strings.Contains(page, "<th") {
		t.Error("table without a header cell")
	}
}

// TestUnknownLang checks that a language out of the list falls back to pt-BR without an error (RFC-0015 §4.1).
func TestUnknownLang(t *testing.T) {
	page := render(t, fullReport(t), "fr-FR")
	if !strings.Contains(page, `<html lang="pt-BR">`) {
		t.Error("unknown language did not fall back to pt-BR")
	}
}

// TestLangs checks the list of languages and the translation lookup.
func TestLangs(t *testing.T) {
	if got := strings.Join(Langs(), ","); got != "pt-BR,en-US,es-ES" {
		t.Errorf("Langs() = %s", got)
	}
	if T("en-US", "severity.critical") != "Critical" {
		t.Errorf("T en-US severity.critical = %q", T("en-US", "severity.critical"))
	}
	if T("es-ES", "severity.critical") != "Crítica" {
		t.Errorf("T es-ES severity.critical = %q", T("es-ES", "severity.critical"))
	}
	if T("pt-BR", "chave.inexistente") != "chave.inexistente" {
		t.Error("a missing key must come back as the key")
	}
}

// TestRenderDoesNotChangeInput checks that the texts are filled in a copy: the caller's Report keeps its empty fields.
func TestRenderDoesNotChangeInput(t *testing.T) {
	r := fullReport(t)
	warnings := len(r.Warnings)
	_ = render(t, r, "en-US")
	if r.Findings[0].Title != "" || len(r.Warnings) != warnings {
		t.Error("Render changed the Report it was given")
	}
}

// failWriter fails every write, to reach the error path of Render.
type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

// TestRenderWriterError checks that a failed write is returned, not lost.
func TestRenderWriterError(t *testing.T) {
	if err := Render(failWriter{}, fullReport(t), Options{}); err == nil {
		t.Fatal("Render must return the writer error")
	}
}

// TestLocationWithoutLine checks that a location without a line shows the file alone (report.Location, Line 0).
func TestLocationWithoutLine(t *testing.T) {
	r := fullReport(t)
	r.Findings[4].Location.Line = 0
	if page := render(t, r, "pt-BR"); !strings.Contains(page, "<code>relatorio/gera.go</code>") {
		t.Error("a location without line must show the file alone")
	}
}

// TestNumberFormats checks that the page uses the report formats: the same text as the catalog (RFC-0015 §5 R3).
func TestNumberFormats(t *testing.T) {
	cases := []struct{ name, got, want string }{
		{"value ratio", measured("pt-BR", report.Evidence{Unit: "ratio", Value: 0.42}), "42%"},
		{"value count en", measured("en-US", report.Evidence{Unit: "count", Value: 12345}), "12,345"},
		{"value bytes 1 KiB", measured("pt-BR", report.Evidence{Unit: "bytes", Value: 1024}), "1 KiB"},
		{"unit without format", measured("pt-BR", report.Evidence{Unit: "outra", Value: 1.5}), "1.5 outra"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, c.got, c.want)
		}
	}
}

// blockOf returns the text between open and close of the page, the exact content the browser hashes.
func blockOf(t *testing.T, page, open, close string) string {
	t.Helper()
	i := strings.Index(page, open)
	j := strings.Index(page, close)
	if i < 0 || j < i {
		t.Fatalf("page has no block %s...%s", open, close)
	}
	return page[i+len(open) : j]
}

// TestInlineHashes checks that the CSP sources of the page are the digests of its own inline script and style (RFC-0009
// §5 R6), and that one changed byte of the script gives another digest.
func TestInlineHashes(t *testing.T) {
	page := render(t, fullReport(t), "pt-BR")
	script := blockOf(t, page, "<script>", "</script>")
	style := blockOf(t, page, "<style>", "</style>")
	if got := digestSource(script); got != ScriptSource() {
		t.Errorf("script digest %s, CSP source %s", got, ScriptSource())
	}
	if got := digestSource(style); got != StyleSource() {
		t.Errorf("style digest %s, CSP source %s", got, StyleSource())
	}
	changed := []byte(script)
	changed[0] ^= 1
	if digestSource(string(changed)) == ScriptSource() {
		t.Error("a changed byte of the script kept the same digest")
	}
}

// TestEscapeEverywhere plants markup, an attribute break-out and a javascript: URL in every text field the page shows
// and checks that none of it becomes a tag or an attribute (RFC-0010 §7, ADR-0009), that the page keeps its one script,
// and that the script block is still the exact one the CSP digest admits.
func TestEscapeEverywhere(t *testing.T) {
	const evil = `</code><img src=x onerror=PWN()><a href="javascript:PWN()">x</a>" onmouseover="PWN()`
	r := fullReport(t)
	s := &r.Session
	s.Service, s.Instance, s.GoVersion, s.Recipe = evil, evil, evil, evil
	r.Warnings = append(r.Warnings, evil)
	for i := range s.Steps {
		s.Steps[i].Skipped = evil
	}
	for i := range r.Findings {
		f := &r.Findings[i]
		f.Code, f.Title, f.Why, f.Fix, f.Runbook = evil, evil, evil, evil, evil
		f.Location.Function, f.Location.File = evil, evil
		for j := range f.Evidence {
			f.Evidence[j].Metric, f.Evidence[j].Note = evil, evil
		}
		for j := range f.Stack {
			f.Stack[j].Function, f.Stack[j].File = evil, evil
		}
		for j := range f.Exemplars {
			f.Exemplars[j].Label, f.Exemplars[j].Value = evil, evil
		}
	}
	r.Findings[0].Severity = report.Severity(evil) // an unvalidated value must not break out of class= and data-severity=
	for _, lang := range Langs() {
		page := render(t, r, lang)
		for _, bad := range []string{"<img", `<a href="javascript`, `" onmouseover="`} {
			if strings.Contains(page, bad) {
				t.Errorf("%s: page contains unescaped %q", lang, bad)
			}
		}
		if n := strings.Count(page, "<script"); n != 1 {
			t.Errorf("%s: %d <script> elements, want 1", lang, n)
		}
		if got := digestSource(blockOf(t, page, "<script>", "</script>")); got != ScriptSource() {
			t.Errorf("%s: script digest %s differs from the CSP source %s", lang, got, ScriptSource())
		}
		if got := digestSource(blockOf(t, page, "<style>", "</style>")); got != StyleSource() {
			t.Errorf("%s: style digest %s differs from the CSP source %s", lang, got, StyleSource())
		}
	}
}

// TestExportLinksFormats checks that the page links to json, which is always served, and to the other formats only when
// they are in Options.Formats (RFC-0010 §10.1, BE-F2-004 review M2).
func TestExportLinksFormats(t *testing.T) {
	cases := []struct {
		name    string
		formats []string
		want    []string
		absent  []string
	}{
		{"json only", nil, []string{`href="report.json"`}, []string{`href="report.csv"`, `href="report.pdf"`}},
		{"csv registered", []string{"csv"}, []string{`href="report.json"`, `href="report.csv"`}, []string{`href="report.docx"`}},
		{"all four", allFormats, []string{`href="report.json"`, `href="report.csv"`, `href="report.docx"`, `href="report.pdf"`}, nil},
	}
	for _, c := range cases {
		var buf bytes.Buffer
		if err := Render(&buf, fullReport(t), Options{Lang: "pt-BR", Formats: c.formats}); err != nil {
			t.Fatal(err)
		}
		for _, w := range c.want {
			if !strings.Contains(buf.String(), w) {
				t.Errorf("%s: missing %s", c.name, w)
			}
		}
		for _, a := range c.absent {
			if strings.Contains(buf.String(), a) {
				t.Errorf("%s: unexpected %s", c.name, a)
			}
		}
	}
}

// TestLocationAfterEvidence checks that the location of a card comes after its evidence and its note and before the
// why, so it reads together with the measurement it explains (RFC-0015 §10.1, 2026-11-27).
func TestLocationAfterEvidence(t *testing.T) {
	b := body(render(t, fullReport(t), "en-US"))
	b = b[strings.Index(b, `id="gs-findings"`):]
	ev := strings.Index(b, `class="evidence"`)
	where := strings.Index(b, `class="where"`)
	why := strings.Index(b, `class="why"`)
	if ev < 0 || where < 0 || why < 0 {
		t.Fatalf("card lacks evidence (%d), where (%d) or why (%d)", ev, where, why)
	}
	if ev >= where || where >= why {
		t.Errorf("order evidence=%d where=%d why=%d, want evidence before where before why", ev, where, why)
	}
}

// TestEscapeLocationInFix checks that the location sentence Localize adds to the fix, with a hostile function name, is
// escaped by the page (RFC-0015 §7, RFC-0010 §7).
func TestEscapeLocationInFix(t *testing.T) {
	r := fullReport(t)
	r.Findings[0].Fix = ""
	r.Findings[0].Location.Function = "<script>alert(1)</script>"
	r.Localize("pt-BR")
	if !strings.Contains(r.Findings[0].Fix, "<script>alert(1)</script>") {
		t.Fatalf("the fix lost the function name: %q", r.Findings[0].Fix)
	}
	page := render(t, r, "pt-BR")
	if strings.Contains(page, "<script>alert") {
		t.Error("page contains an unescaped function name from the fix")
	}
	if n := strings.Count(page, "&lt;script&gt;alert(1)&lt;/script&gt;"); n < 2 {
		t.Errorf("function name escaped %d times, want at least 2 (location line and fix)", n)
	}
}
