// File render_test.go renders one finding of each I/O code in pt-BR and en-US with report.Localize, and checks that each text is
// filled, with no placeholder left (RFC-0015 §4; PRJ-08 §7). The rendered texts are read with go test -v -run TestRenderTexts.

package ioint

import (
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/report"
)

// renderFindings returns one finding of each code, from the synthetic cases of the rules' tests.
func renderFindings(t *testing.T) []report.Finding {
	t.Helper()
	slow := run(t, extCall{}, dumpBundle(t, dumpText(blk{n: 60, state: "IO wait", stack: fetch})))
	pool := run(t, connPool{}, dumpBundle(t, dumpText(blk{n: 12, state: "select", stack: sqlConn + sqlQuery + userFrame("repo.Load", 7)})))
	var s []analysistest.Sample
	for i := 0; i < 14; i++ {
		s = append(s, listOrders())
	}
	for i := 0; i < 6; i++ {
		s = append(s, otherCaller())
	}
	s = append(s, nplusPlain(80)...)
	n := nplusDetect(t, s...)
	out := append(append(slow, pool...), n...)
	if len(out) != 3 {
		t.Fatalf("findings = %d, want one of each code", len(out))
	}
	return out
}

// TestRenderTexts renders the findings in both languages: every title, why and fix is filled, and none has a missing value.
func TestRenderTexts(t *testing.T) {
	for _, lang := range []string{"pt-BR", "en-US"} {
		for _, f := range renderFindings(t) {
			r := report.Report{Findings: []report.Finding{f}}
			r.Localize(lang)
			g := r.Findings[0]
			if g.Title == "" || g.Why == "" || g.Fix == "" {
				t.Errorf("%s %s: empty text: title %q why %q fix %q", lang, g.Code, g.Title, g.Why, g.Fix)
			}
			for _, s := range []string{g.Title, g.Why, g.Fix} {
				if strings.Contains(s, "<no value>") || strings.Contains(s, "{{") {
					t.Errorf("%s %s: placeholder left: %q", lang, g.Code, s)
				}
			}
			t.Logf("[%s] %s\n  title: %s\n  why:   %s\n  fix:   %s", lang, g.Code, g.Title, g.Why, g.Fix)
		}
	}
}
