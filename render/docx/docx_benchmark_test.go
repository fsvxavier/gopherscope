// File docx_benchmark_test.go measures the DOCX export of a report of 7 and of 500 problems (PRJ-08 §5, PRJ-09 §2). The report is built
// before the loop from the full report fixture of render/html; the output goes to io.Discard.

package docx

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// benchReport returns the report fixture with n problems, the fixture findings repeated on their own function names.
func benchReport(b *testing.B, n int) *report.Report {
	b.Helper()
	data, err := os.ReadFile("../html/testdata/report_full.json")
	if err != nil {
		b.Fatal(err)
	}
	var base report.Report
	if err := json.Unmarshal(data, &base); err != nil {
		b.Fatal(err)
	}
	r := base
	r.Findings = make([]report.Finding, 0, n)
	for i := range n {
		f := base.Findings[i%len(base.Findings)]
		f.Location.Function = fmt.Sprintf("%s.bench%d", f.Location.Function, i)
		r.Findings = append(r.Findings, f)
	}
	return &r
}

// BenchmarkExportDOCX exports a report with 7 problems and one with 500.
func BenchmarkExportDOCX(b *testing.B) {
	exp := New()
	for _, n := range []int{7, 500} {
		r := benchReport(b, n)
		b.Run(fmt.Sprintf("problemas=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := exp.Export(context.Background(), io.Discard, r, report.ExportOptions{Lang: "pt-BR"}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
