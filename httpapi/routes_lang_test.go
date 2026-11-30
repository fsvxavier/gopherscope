// File routes_lang_test.go checks that ?lang= on the report route turns the humanized texts of the findings into that
// language, and not only the labels of the page (BE-F2-008, RFC-0010 §5 R6, RFC-0015 §4.1 and §6). It drives the handler
// of New with a fake Service, as routes_test.go does.

package httpapi

import (
	"context"
	stdhtml "html"
	"net/http"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
)

// langReport returns a fake Service whose finding carries the texts of the Scope's language (pt-BR), as Scope.Run leaves
// them, and the finding itself, so the test can ask RenderText for the expected title of each language.
func langReport(t *testing.T) (fakeSvc, report.Finding) {
	t.Helper()
	f := report.Finding{
		Code: "cpu.hot_path", Severity: report.SeverityHigh, Confidence: report.ConfidenceHigh,
		Attribution: report.AttributionUser, Location: report.Location{Function: "orders.Total", File: "orders/total.go", Line: 12},
		Evidence: []report.Evidence{{Metric: "primary", Value: 0.42, Unit: "ratio", Threshold: 0.2, WindowNS: 30000000000}},
	}
	pt, err := report.RenderText(f, "pt-BR")
	if err != nil {
		t.Fatalf("RenderText pt-BR: %v", err)
	}
	f.Title, f.Why, f.Fix, f.Runbook = pt.Title, pt.Why, pt.Fix, pt.Runbook
	svc := fakeSvc{fn: func(_ context.Context, rc collector.Recipe, meta Meta) Result {
		r := doneReport(rc, meta)
		r.Findings = []report.Finding{f}
		return Result{Report: r}
	}}
	return svc, f
}

// TestReportLang checks the three cases of the route: ?lang=en-US gives the English texts, an unknown value falls to the
// language of the Scope (RFC-0015 §6), and the stored session keeps its texts, so a later request without ?lang= is the
// Scope's again.
func TestReportLang(t *testing.T) {
	svc, f := langReport(t)
	en, err := report.RenderText(f, "en-US")
	if err != nil {
		t.Fatalf("RenderText en-US: %v", err)
	}
	es, err := report.RenderText(f, "es-ES")
	if err != nil {
		t.Fatalf("RenderText es-ES: %v", err)
	}
	pt, err := report.RenderText(f, "pt-BR")
	if err != nil {
		t.Fatalf("RenderText pt-BR: %v", err)
	}
	if en.Title == pt.Title || es.Title == pt.Title || es.Title == en.Title {
		t.Fatalf("the two titles are equal (%q): the test cannot tell the languages apart", en.Title)
	}
	h := New(svc, Config{Authorize: allowAll, Store: NewMemStore(5, 64<<20), Lang: "pt-BR"})
	id := startSession(t, h, `{"recipe":"cpu-high","window":"1s"}`)
	waitState(t, h, id, "done")

	cases := []struct {
		name, target, wantLang, wantTitle string
	}{
		{"en-US query gives English texts", "?lang=en-US", "en-US", en.Title},
		{"es-ES query gives Spanish texts", "?lang=es-ES", "es-ES", es.Title},
		{"unknown query falls to the Scope", "?lang=xx", "pt-BR", pt.Title},
		{"no query gives the Scope's language", "", "pt-BR", pt.Title},
	}
	for _, c := range cases {
		rec := do(h, http.MethodGet, "/sessions/"+id+"/report"+c.target, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d, want 200", c.name, rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
			t.Errorf("%s: Content-Type %q, want text/html; charset=utf-8", c.name, got)
		}
		page := rec.Body.String()
		if want := `<html lang="` + c.wantLang + `">`; !strings.Contains(page, want) {
			t.Errorf("%s: page does not have %s", c.name, want)
		}
		if want := stdhtml.EscapeString(c.wantTitle); !strings.Contains(page, want) {
			t.Errorf("%s: page does not carry the title %q", c.name, c.wantTitle)
		}
	}
	// The session keeps its own texts: the English request above did not rewrite them.
	rec := do(h, http.MethodGet, "/sessions/"+id+"/report", "", nil)
	if !strings.Contains(rec.Body.String(), stdhtml.EscapeString(pt.Title)) {
		t.Errorf("the stored session lost its Scope texts after a ?lang= request")
	}
}
