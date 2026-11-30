// File fusion.go holds the overlap rules of the pipeline, applied after the detectors and before the text is localized: when an
// io.* finding and conc.goroutine_leak sit on the same location, the io.* finding is the more specific cause and the leak is dropped
// (RFC-0003 §5 R9; finding B1 of the PR #29, BE-F1-015 decision 4). The same holds for mem.read_all and mem.alloc_churn (RFC-0005
// §10.1, BE-F1-017 review of PR #37): the read of a whole file is the cause of the churn on its line.

package gopherscope

import (
	"strings"

	"github.com/fsvxavier/gopherscope/report"
)

// fuse returns fs without the findings that another, more specific finding on the same location explains: conc.goroutine_leak under an
// io.* finding, and mem.alloc_churn under a mem.read_all finding. The order of the rest is kept.
// Example: a goroutine growth at main.call:10 that is both io.slow_external_call and conc.goroutine_leak keeps only the first one; an
// allocation churn at main.prepare:51 that is both mem.read_all and mem.alloc_churn keeps only the first one.
func fuse(fs []report.Finding) []report.Finding {
	io := make(map[report.Location]bool)
	readAll := make(map[report.Location]bool)
	for _, f := range fs {
		if strings.HasPrefix(f.Code, "io.") {
			io[f.Location] = true
		}
		if f.Code == "mem.read_all" {
			readAll[f.Location] = true
		}
	}
	out := make([]report.Finding, 0, len(fs))
	for _, f := range fs {
		if f.Code == "conc.goroutine_leak" && io[f.Location] {
			continue
		}
		if f.Code == "mem.alloc_churn" && readAll[f.Location] {
			continue
		}
		out = append(out, f)
	}
	return out
}
