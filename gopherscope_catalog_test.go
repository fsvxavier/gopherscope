// File gopherscope_catalog_test.go checks that every problem the detectors can emit has a humanized text in both catalog
// languages (RFC-0015 §9 T3, BE-F2-008). It lives in the package itself, like example_test.go (ADR-0017 §9).

package gopherscope

import (
	"testing"

	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// TestEveryEmittedCodeHasText walks detector.Default(): each code has a template in pt-BR and en-US, and a finding of that
// code with a measurement renders in both. The unit of a code is its own (DER-01 §1 item 3) and this test does not know it,
// so a code passes when one of the four units renders; report's golden tests (T1) check each code with its real unit.
func TestEveryEmittedCodeHasText(t *testing.T) {
	ds := detector.Default()
	if len(ds) == 0 {
		t.Fatal("detector.Default() is empty")
	}
	units := []string{"ratio", "nanoseconds", "bytes", "count"}
	for _, d := range ds {
		code := d.Code()
		for _, lang := range []string{"pt-BR", "en-US"} {
			if _, ok := report.Lookup(lang, code); !ok {
				t.Errorf("%s: no text in %s", code, lang)
			}
			rendered := false
			var last error
			for _, u := range units {
				f := report.Finding{
					Code: code, Severity: report.SeverityHigh, Confidence: report.ConfidenceMedium,
					Attribution: report.AttributionUser,
					Evidence:    []report.Evidence{{Metric: "primary", Value: 0.5, Unit: u, Threshold: 0.1, WindowNS: 30000000000}},
				}
				if _, err := report.RenderText(f, lang); err != nil {
					last = err
					continue
				}
				rendered = true
				break
			}
			if !rendered {
				t.Errorf("%s in %s: no unit renders: %v", code, lang, last)
			}
		}
	}
}
