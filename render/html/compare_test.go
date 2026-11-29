// File compare_test.go checks the comparison in the page (RFC-0010 §5 R8, §9 T6): the marks on the cards with their text and
// icon, the difference in the summary, the resolved section, the golden files in each language and the tolerance threshold.

package html

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// comparePair returns the reference and the current report of the comparison fixture. The reference is report_full. The
// current one has cpu.hot_path worse (its flat share rises), mem.leak gone (resolved: the heap profile is still there),
// io.n_plus_one new, mem.string_concat better (its severity falls), and cpu.gc_pressure moved by 1%, which is no mark.
func comparePair(t *testing.T) (base, head *report.Report) {
	t.Helper()
	base, head = fullReport(t), fullReport(t)
	head.Session.ID = "7f3c2a1e-0000-4000-8000-000000000002"
	head.Session.StartedAt = base.Session.StartedAt.Add(time.Hour)
	head.Session.FinishedAt = base.Session.FinishedAt.Add(time.Hour)
	var kept []report.Finding
	for _, f := range head.Findings {
		switch f.Code {
		case "mem.leak":
			continue
		case "cpu.hot_path":
			f.Evidence[0].Value = 0.6
		case "mem.string_concat":
			f.Severity = report.SeverityLow
		case "cpu.gc_pressure":
			f.Evidence[0].Value = 0.0315
		}
		kept = append(kept, f)
	}
	added := kept[len(kept)-1]
	added.Code = "io.n_plus_one"
	added.Location.Function = "example.com/exemplo/pedidos.(*Repo).Novo"
	head.Findings = append(kept, added)
	return base, head
}

// renderCompare renders head against base in lang.
func renderCompare(t *testing.T, base, head *report.Report, lang string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Render(&buf, head, Options{Lang: lang, Formats: allFormats, Compare: base}); err != nil {
		t.Fatalf("Render(%s): %v", lang, err)
	}
	return buf.String()
}

// TestCompareCards: each marked card has its mark text and icon, with the previous value beside the current one; a card with
// no mark has none, and a page with no comparison has no mark at all.
func TestCompareCards(t *testing.T) {
	base, head := comparePair(t)
	for _, lang := range Langs() {
		page := renderCompare(t, base, head, lang)
		for _, m := range []report.Mark{report.MarkWorse, report.MarkBetter, report.MarkNew} {
			if !strings.Contains(page, T(lang, "compare."+string(m))) || !strings.Contains(page, markIcon[m]) {
				t.Errorf("%s: page lacks the mark %s with its text and icon", lang, m)
			}
		}
		if n := strings.Count(page, `class="mark mark-`); n != 3 {
			t.Errorf("%s: %d marked cards, want 3 (worse, better, new)", lang, n)
		}
		if !strings.Contains(page, T(lang, "compare.previous")) {
			t.Errorf("%s: the previous value is not shown", lang)
		}
	}
	if strings.Contains(render(t, head, "pt-BR"), `class="mark mark-`) {
		t.Fatal("a page with no comparison has a mark")
	}
}

// TestCompareSummary: the summary shows the four counts and the identification of both sessions: ID, date and recipe.
func TestCompareSummary(t *testing.T) {
	base, head := comparePair(t)
	for _, lang := range Langs() {
		page := renderCompare(t, base, head, lang)
		for _, want := range []string{T(lang, "compare.counts"), base.Session.ID, head.Session.ID, "2026-11-27T10:00:00Z", "2026-11-27T11:00:00Z", "cpu-30s"} {
			if !strings.Contains(page, want) {
				t.Errorf("%s: summary lacks %q", lang, want)
			}
		}
		for _, m := range []report.Mark{report.MarkNew, report.MarkWorse, report.MarkBetter, report.MarkResolved} {
			if !strings.Contains(page, "<dt>"+T(lang, "compare."+string(m))+"</dt>") {
				t.Errorf("%s: the count of %s is missing", lang, m)
			}
		}
	}
}

// TestResolvedSection: the problem that went away has its own section, with its code and its text; the section is absent
// with no comparison.
func TestResolvedSection(t *testing.T) {
	base, head := comparePair(t)
	page := renderCompare(t, base, head, "pt-BR")
	start := strings.Index(page, `<section id="gs-resolved">`)
	if start < 0 {
		t.Fatal("the page has no resolved section")
	}
	section := page[start:]
	section = section[:strings.Index(section, "</section>")]
	if !strings.Contains(section, "mem.leak") || !strings.Contains(section, T("pt-BR", "compare.resolved")) {
		t.Errorf("resolved section = %q, want mem.leak marked as resolved", section)
	}
	if strings.Contains(render(t, head, "pt-BR"), "gs-resolved") {
		t.Fatal("the resolved section is in a page with no comparison")
	}
}

// TestCompareTolerance: the tolerance the report carries is the one Compare uses, so a larger tolerance removes the marks of a
// variation that the default still marks.
func TestCompareTolerance(t *testing.T) {
	base, head := comparePair(t)
	if _, d := Compare(base, head); d.Counts[report.MarkWorse] != 1 {
		t.Fatalf("default tolerance: worse = %d, want 1", d.Counts[report.MarkWorse])
	}
	head.Thresholds = map[string]float64{compareToleranceName: 0.5}
	if _, d := Compare(base, head); d.Counts[report.MarkWorse] != 0 {
		t.Fatalf("tolerance 0.5: worse = %d, want 0", d.Counts[report.MarkWorse])
	}
	declared := false
	for _, ti := range detector.Declared() {
		declared = declared || ti.Name == compareToleranceName
	}
	if !declared {
		t.Fatal("report.compare_tolerance is not declared, so the appendix does not list it")
	}
}

// TestGoldenCompare compares the comparison page with its golden file in each language (-args -update rewrites them).
func TestGoldenCompare(t *testing.T) {
	base, head := comparePair(t)
	for _, lang := range Langs() {
		got := renderCompare(t, base, head, lang)
		path := filepath.Join("testdata", "report_compare."+lang+".golden.html")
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
