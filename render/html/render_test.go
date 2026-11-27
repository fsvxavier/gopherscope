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
	"strconv"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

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
	if err := Render(&buf, r, Options{Lang: lang}); err != nil {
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
	for _, lang := range []string{"pt-BR", "en-US"} {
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
	if err := Render(&buf, fullReport(t), Options{Lang: "en-US", BasePath: "/api/v1/sessions/7f3c/"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `href="api/v1/sessions/7f3c/report.json"`) {
		t.Errorf("BasePath not applied as a relative prefix: %s", buf.String())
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
	if n := strings.Count(b, `<article class="card"`); n != 7 {
		t.Fatalf("cards = %d, want 7", n)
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

// TestSeverityHasText checks that every severity badge carries visible text and the same text as aria-label (R3).
func TestSeverityHasText(t *testing.T) {
	page := render(t, fullReport(t), "pt-BR")
	badge := regexp.MustCompile(`<span class="sev[^"]*" aria-label="([^"]+)"><span aria-hidden="true">[^<]+</span> ([^<]+)</span>`)
	all := strings.Count(page, `class="sev `)
	matches := badge.FindAllStringSubmatch(page, -1)
	if all != 7 || len(matches) != 7 {
		t.Fatalf("badges = %d, with text and label = %d; want 7 and 7", all, len(matches))
	}
	for _, m := range matches {
		if m[1] != m[2] || strings.TrimSpace(m[2]) == "" {
			t.Errorf("badge without visible text matching its aria-label: %q", m[0])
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
	pt, en := load("pt-BR"), load("en-US")
	if len(pt) == 0 || len(pt) != len(en) {
		t.Fatalf("catalog sizes differ: pt-BR %d, en-US %d", len(pt), len(en))
	}
	for k, v := range pt {
		if _, ok := en[k]; !ok {
			t.Errorf("key %s is missing in en-US", k)
		}
		if strings.TrimSpace(v) == "" || strings.TrimSpace(en[k]) == "" {
			t.Errorf("key %s has an empty value", k)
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
	if got := strings.Join(Langs(), ","); got != "pt-BR,en-US" {
		t.Errorf("Langs() = %s", got)
	}
	if T("en-US", "severity.critical") != "Critical" {
		t.Errorf("T en-US severity.critical = %q", T("en-US", "severity.critical"))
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

// TestNumberFormats checks the formats of RFC-0015 §5 R3 in both languages (T2 subset).
func TestNumberFormats(t *testing.T) {
	cases := []struct {
		name, lang, got, want string
	}{
		{"pct 42", "pt-BR", pctText("pt-BR", 0.4213), "42%"},
		{"pct 3.5", "pt-BR", pctText("pt-BR", 0.035), "3,5%"},
		{"pct 3.5 en", "en-US", pctText("en-US", 0.035), "3.5%"},
		{"pct below 0.1", "pt-BR", pctText("pt-BR", 0.0005), "< 0,1%"},
		{"pct below 0.1 en", "en-US", pctText("en-US", 0.0005), "< 0.1%"},
		{"dur ms", "pt-BR", durText("pt-BR", 350_000_000), "350 ms"},
		{"dur s", "pt-BR", durText("pt-BR", 42_000_000_000), "42 s"},
		{"dur 1.5 s", "pt-BR", durText("pt-BR", 1_500_000_000), "1,5 s"},
		{"dur 1.5 s en", "en-US", durText("en-US", 1_500_000_000), "1.5 s"},
		{"dur zero", "pt-BR", durText("pt-BR", 0), "0 ns"},
		{"dur micro", "en-US", durText("en-US", 2_000), "2.0 µs"},
		{"dur min", "pt-BR", durText("pt-BR", 90_000_000_000), "1,5 min"},
		{"bytes GiB", "pt-BR", bytesText("pt-BR", 1_288_490_188), "1,2 GiB"},
		{"bytes GiB en", "en-US", bytesText("en-US", 1_288_490_188), "1.2 GiB"},
		{"bytes under 1024", "pt-BR", bytesText("pt-BR", 1023), "1023 B"},
		{"bytes 1024", "pt-BR", bytesText("pt-BR", 1024), "1,0 KiB"},
		{"bytes 500 MiB", "en-US", bytesText("en-US", 500*1024*1024), "500 MiB"},
		{"count thousands", "pt-BR", countText("pt-BR", 12345), "12.345"},
		{"count thousands en", "en-US", countText("en-US", 12345), "12,345"},
		{"count small", "pt-BR", countText("pt-BR", 999), "999"},
		{"count negative", "pt-BR", countText("pt-BR", -12345), "-12.345"},
		{"value ratio", "pt-BR", valueText("pt-BR", report.Evidence{Unit: "ratio", Value: 0.42}), "42%"},
		{"value count", "en-US", valueText("en-US", report.Evidence{Unit: "count", Value: 14}), "14"},
		{"value unknown unit", "pt-BR", valueText("pt-BR", report.Evidence{Unit: "outra", Value: 1.5}), "1,5 outra"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, c.got, c.want)
		}
	}
}
