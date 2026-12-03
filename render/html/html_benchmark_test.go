// File html_benchmark_test.go measures html.Render over a report of 7 and of 500 problems (PRJ-08 §5, PRJ-09 §2). The report is built
// before the loop, from the full report fixture of this package; the output goes to io.Discard, so the timing is the rendering alone.

package html

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// benchReport returns the report fixture with n problems: the fixture findings repeated, each copy on its own function name, so the
// report keeps unique rows and the summary counts match the findings.
func benchReport(b *testing.B, n int) *report.Report {
	b.Helper()
	data, err := os.ReadFile("testdata/report_full.json")
	if err != nil {
		b.Fatal(err)
	}
	var base report.Report
	if err := json.Unmarshal(data, &base); err != nil {
		b.Fatal(err)
	}
	r := base
	r.Findings = make([]report.Finding, 0, n)
	r.Summary.Counts = map[string]int64{}
	for i := range n {
		f := base.Findings[i%len(base.Findings)]
		f.Location.Function = fmt.Sprintf("%s.bench%d", f.Location.Function, i)
		r.Findings = append(r.Findings, f)
		r.Summary.Counts[string(f.Severity)]++
	}
	return &r
}

// BenchmarkRenderHTML renders the page of a report with 7 problems and of one with 500.
func BenchmarkRenderHTML(b *testing.B) {
	for _, n := range []int{7, 500} {
		r := benchReport(b, n)
		b.Run(fmt.Sprintf("problemas=%d", n), func(b *testing.B) {
			opts := Options{Lang: "pt-BR"}
			b.ReportAllocs()
			for b.Loop() {
				if err := Render(io.Discard, r, opts); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
