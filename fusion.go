// File fusion.go holds the overlap rule of the pipeline, applied after the detectors and before the text is localized: when an
// io.* finding and conc.goroutine_leak sit on the same location, the io.* finding is the more specific cause and the leak is dropped
// (RFC-0003 §5 R9; finding B1 of the PR #29, BE-F1-015 decision 4).

package gopherscope

import (
	"strings"

	"github.com/fsvxavier/gopherscope/report"
)

// fuse returns fs without the conc.goroutine_leak findings whose location also has an io.* finding. The order of the rest is kept.
// Example: a goroutine growth at main.call:10 that is both io.slow_external_call and conc.goroutine_leak keeps only the first one.
func fuse(fs []report.Finding) []report.Finding {
	io := make(map[report.Location]bool)
	for _, f := range fs {
		if strings.HasPrefix(f.Code, "io.") {
			io[f.Location] = true
		}
	}
	out := make([]report.Finding, 0, len(fs))
	for _, f := range fs {
		if f.Code == "conc.goroutine_leak" && io[f.Location] {
			continue
		}
		out = append(out, f)
	}
	return out
}
