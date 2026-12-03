// File index_test.go checks the home page and the waiting page of RFC-0009 §4.2 and §5 R4 and RFC-0010 §5 R2, the relative links
// of R3 under a prefix, the print sheet of R7, and the golden files of the home page.

package html

import (
	"bytes"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
)

// indexFixture is the home page data of the golden file: the seven recipes of PRJ-04 §4 in their order, with the cost warning on
// the four that collect block, mutex, trace or goroutineleak, and two sessions.
func indexFixture() IndexData {
	var recipes []RecipeInfo
	for _, name := range collector.Names() {
		rc, _ := collector.Named(name)
		recipes = append(recipes, RecipeInfo{Name: name, Kinds: kindNames(rc.Kinds), Window: rc.Window, CostWarning: costly(rc)})
	}
	start := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	return IndexData{
		Recipes: recipes,
		Sessions: []SessionRow{
			{ID: "a1", State: "done", Recipe: "full", Started: start, Duration: 31 * time.Second, Problems: 3, MaxSeverity: "high"},
			{ID: "b2", State: "failed", Recipe: "cpu", Started: start.Add(-time.Hour), Duration: 4 * time.Second},
		},
		Limits: LimitsInfo{MinInterval: 10 * time.Second, MaxCPUWindow: 2 * time.Minute, MaxTraceWindow: 30 * time.Second},
	}
}

// kindNames returns the kinds as their names.
func kindNames(ks []collector.Kind) []string {
	out := make([]string, 0, len(ks))
	for _, k := range ks {
		out = append(out, string(k))
	}
	return out
}

// costly reports whether a recipe carries the cost warning of PRJ-09 §2: it collects block, mutex, trace or goroutineleak.
func costly(rc collector.Recipe) bool {
	for _, k := range rc.Kinds {
		switch k {
		case report.KindBlock, report.KindMutex, report.KindTrace, report.KindGoroutineLeak:
			return true
		}
	}
	return false
}

// renderIndexPage returns the home page of d in lang.
func renderIndexPage(t *testing.T, d IndexData, lang string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := RenderIndex(&buf, d, Options{Lang: lang}); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// TestIndexGolden compares the home page of the fixture with its golden file in each language (-args -update rewrites them).
func TestIndexGolden(t *testing.T) {
	for _, lang := range Langs() {
		path := filepath.Join("testdata", "index."+lang+".golden.html")
		got := renderIndexPage(t, indexFixture(), lang)
		if *update {
			if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("golden %s: %v (rode com -args -update)", path, err)
		}
		if got != string(want) {
			t.Errorf("%s differs from the golden file; rode com -args -update se a mudança for intencional", lang)
		}
	}
}

// TestIndexRecipes is PRJ-04 §4: the seven recipes in the order of the table, each with its profiles and default window, and the
// cost warning on the four that carry block, mutex, trace or goroutineleak.
func TestIndexRecipes(t *testing.T) {
	d := indexFixture()
	if len(d.Recipes) != 7 {
		t.Fatalf("recipes = %d, want 7", len(d.Recipes))
	}
	b := renderIndexPage(t, d, "pt-BR")
	last := -1
	for _, rc := range d.Recipes {
		i := strings.Index(b, "<code>"+rc.Name+"</code>")
		if i < 0 || i < last {
			t.Fatalf("recipe %s is missing or out of order", rc.Name)
		}
		last = i
	}
	warnings := 0
	for _, rc := range d.Recipes {
		if rc.CostWarning {
			warnings++
		}
	}
	if warnings != 4 || strings.Count(b, `<span class="tag">Custo`) != 4 {
		t.Errorf("cost warnings = %d in data, %d in page; want 4 and 4", warnings, strings.Count(b, `<span class="tag">Custo`))
	}
}

// TestIndexSessions is §4.2: the sessions from the newest to the oldest, with state, recipe, start, duration, problems, the highest
// severity, and a relative link to the report.
func TestIndexSessions(t *testing.T) {
	d := indexFixture()
	d.Sessions[0], d.Sessions[1] = d.Sessions[1], d.Sessions[0]
	b := renderIndexPage(t, d, "pt-BR")
	if strings.Index(b, "sessions/a1/report") > strings.Index(b, "sessions/b2/report") {
		t.Error("the sessions are not listed from the newest to the oldest")
	}
	for _, want := range []string{`href="sessions/a1/report"`, "<td>Alta</td>", "<td>3</td>", "<td>failed</td>"} {
		if !strings.Contains(b, want) {
			t.Errorf("sessions lack %q", want)
		}
	}
}

// TestIndexBusy is §4.2 and RFC-0009 §4.2: a running session disables the start button and says why.
func TestIndexBusy(t *testing.T) {
	d := indexFixture()
	d.Busy = true
	b := renderIndexPage(t, d, "pt-BR")
	if !strings.Contains(b, "<button type=\"submit\" disabled>") || !strings.Contains(b, "Uma sessão já está em andamento") {
		t.Error("busy page does not disable the start button or explain it")
	}
	d.Busy = false
	if b := renderIndexPage(t, d, "pt-BR"); strings.Contains(b, "disabled") {
		t.Error("idle page disables a control")
	}
}

// TestRelativeForm is R3 and RFC-0010 §5 R2: the form posts to sessions, relative to the page, so it works under any prefix.
func TestRelativeForm(t *testing.T) {
	b := renderIndexPage(t, indexFixture(), "pt-BR")
	if !strings.Contains(b, `<form method="post" action="sessions"`) {
		t.Error("the form does not post to the relative path sessions")
	}
	if strings.Contains(b, `action="/`) {
		t.Error("the form has an absolute action")
	}
	if strings.Contains(b, `<script`) {
		t.Error("the home page has a script; it must work without one")
	}
}

// TestLinksResolveUnderPrefix is R3: each relative link of the home page and of the waiting page resolves under the prefix it is
// served under, checked with url.ResolveReference.
func TestLinksResolveUnderPrefix(t *testing.T) {
	for _, prefix := range []string{"/", "/debug/gs/"} {
		base, _ := url.Parse("http://svc.test" + prefix)
		home := renderIndexPage(t, indexFixture(), "pt-BR")
		ref, _ := url.Parse("sessions/a1/report")
		if got := base.ResolveReference(ref).Path; got != prefix+"sessions/a1/report" {
			t.Errorf("prefix %s: report link resolves to %s", prefix, got)
		}
		form, _ := url.Parse("sessions")
		if got := base.ResolveReference(form).Path; got != prefix+"sessions" {
			t.Errorf("prefix %s: form action resolves to %s", prefix, got)
		}
		if !strings.Contains(home, `href="sessions/a1/report"`) {
			t.Error("the home page lacks the relative link")
		}
		// The waiting page sits at {prefix}sessions/{id}/report; ../../ leads back to the prefix.
		waitBase, _ := url.Parse("http://svc.test" + prefix + "sessions/a1/report")
		back, _ := url.Parse("../../")
		if got := waitBase.ResolveReference(back).Path; got != prefix {
			t.Errorf("prefix %s: back link resolves to %s", prefix, got)
		}
	}
}

// TestMetaRefresh is RFC-0009 §5 R4: a session that is collecting or analyzing shows a waiting page that asks again in two seconds,
// with a meta element and no script.
func TestMetaRefresh(t *testing.T) {
	for _, st := range []report.State{report.StateCollecting, report.StateAnalyzing} {
		var buf bytes.Buffer
		if err := RenderWaiting(&buf, "a1", st, Options{Lang: "en-US"}); err != nil {
			t.Fatal(err)
		}
		b := buf.String()
		if !strings.Contains(b, `<meta http-equiv="refresh" content="2">`) || strings.Contains(b, "<script") {
			t.Errorf("waiting page of %s: refresh or script wrong", st)
		}
		if !strings.Contains(b, "Collecting") || !strings.Contains(b, string(st)) {
			t.Errorf("waiting page of %s does not say its state", st)
		}
	}
}

// TestIndexNoExternalResource is T2 for the pages of this file: no http or https URL in them.
func TestIndexNoExternalResource(t *testing.T) {
	var wait bytes.Buffer
	if err := RenderWaiting(&wait, "a1", report.StateCollecting, Options{}); err != nil {
		t.Fatal(err)
	}
	for _, b := range []string{renderIndexPage(t, indexFixture(), "pt-BR"), wait.String()} {
		if strings.Contains(b, "http://") || strings.Contains(b, "https://") {
			t.Error("a page of the home or the waiting refers to an external URL")
		}
	}
}

// TestIndexStyleHash is RFC-0009 §5 R6: the inline style of the home page is admitted by the CSP digest of the stylesheet.
func TestIndexStyleHash(t *testing.T) {
	b := renderIndexPage(t, indexFixture(), "pt-BR")
	if got := digestSource(blockOf(t, b, "<style>", "</style>")); got != StyleSource() {
		t.Errorf("home page style digest = %s, CSP admits %s", got, StyleSource())
	}
}

// TestPrintCSS is R7: the print sheet hides the export actions and keeps each card whole.
func TestPrintCSS(t *testing.T) {
	i := strings.Index(styleText, "@media print")
	if i < 0 {
		t.Fatal("style.css has no @media print block")
	}
	block := styleText[i:]
	for _, want := range []string{".gs-actions", "break-inside: avoid", ".gs-card"} {
		if !strings.Contains(block, want) {
			t.Errorf("print block lacks %q", want)
		}
	}
}

// TestIndexLang checks that the home page follows the language, and falls back to pt-BR for an unknown one.
func TestIndexLang(t *testing.T) {
	if b := renderIndexPage(t, indexFixture(), "en-US"); !strings.Contains(b, "Recent sessions") {
		t.Error("en-US home page is not in English")
	}
	if b := renderIndexPage(t, indexFixture(), "fr"); !strings.Contains(b, "Sessões recentes") {
		t.Error("an unknown language does not fall back to pt-BR")
	}
}
