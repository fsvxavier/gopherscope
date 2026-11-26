// File goroutine_leak_subtype_test.go checks the catalog entries by subtype of conc.goroutine_leak (RFC-0006 §5 R1, R2; RFC-0015
// §10.1, 2026-11-26): the runtime path (conc.goroutine_leak/runtime) and the single-portrait path (conc.goroutine_leak/single) render
// their own text, and the golden files hold it in both languages and the three confidences.

package report

import (
	"os"
	"path/filepath"
	"testing"
)

// goroutineLeakFinding is a conc.goroutine_leak finding of the given subtype: "runtime" from the goroutineleak profile, with the count
// of leaked goroutines as its evidence, or "single" from one goroutine portrait, with the count of parked goroutines.
func goroutineLeakFinding(subtype string, conf Confidence) Finding {
	metric, value := "leaked_goroutines", 30.0
	if subtype == "single" {
		metric, value = "goroutines", 1001.0
	}
	return Finding{
		Code:        "conc.goroutine_leak",
		Subtype:     subtype,
		Severity:    SeverityMedium,
		Confidence:  conf,
		Attribution: AttributionUser,
		Location:    Location{Function: "orders.(*Service).Watch", Package: "orders", File: "orders/service.go", Line: 88},
		Evidence:    []Evidence{{Metric: metric, Value: value, Unit: "count", Threshold: 100}},
	}
}

// TestGoroutineLeakSubtypeGolden compares the full text of the runtime and single subtypes with testdata/text/subtypes in both
// languages and the three confidences. Run with -update to rewrite the files, and review them by hand before committing.
func TestGoroutineLeakSubtypeGolden(t *testing.T) {
	dir := filepath.Join("testdata", "text", "subtypes")
	if *update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, subtype := range []string{"runtime", "single"} {
		for _, lang := range langs {
			for _, conf := range []Confidence{ConfidenceHigh, ConfidenceMedium, ConfidenceLow} {
				tx, err := RenderText(goroutineLeakFinding(subtype, conf), lang)
				if err != nil {
					t.Fatalf("%s %s %s: %v", subtype, lang, conf, err)
				}
				text := tx.Title + "\n" + tx.Why + "\n" + tx.Fix + "\n" + tx.Runbook + "\n"
				path := filepath.Join(dir, "conc.goroutine_leak."+subtype+"."+lang+"."+string(conf)+".golden")
				if *update {
					if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
					continue
				}
				want, err := os.ReadFile(path)
				if err != nil {
					t.Errorf("read golden %s: %v", path, err)
					continue
				}
				if string(want) != text {
					t.Errorf("%s differs from the golden file:\ngot:\n%s\nwant:\n%s", path, text, want)
				}
			}
		}
	}
}
