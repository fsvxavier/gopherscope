// File feed_test.go checks the feed without Docker: the findings cover the 22 codes of report.Codes, each with its evidence, and the
// exemplar of cpu.hot_path carries the trace id it is given; the table of evidence only names codes of the catalog.

package feed

import (
	"context"
	"testing"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/report"
)

// TestFindingsCoverCatalogCodes checks that findings returns one finding per catalog code, each with at least one evidence.
func TestFindingsCoverCatalogCodes(t *testing.T) {
	fs, err := findings("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 22 {
		t.Fatalf("findings = %d; want 22", len(fs))
	}
	for _, f := range fs {
		if len(f.Evidence) == 0 {
			t.Errorf("finding %s has no evidence", f.Code)
		}
	}
}

// TestCPUHotPathExemplar checks that cpu.hot_path takes the trace id of GET /x as its exemplar, with the label the observer reads.
func TestCPUHotPathExemplar(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	fs, err := findings(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fs {
		if f.Code != "cpu.hot_path" {
			if len(f.Exemplars) != 0 {
				t.Errorf("%s has exemplars; only cpu.hot_path carries one", f.Code)
			}
			continue
		}
		if len(f.Exemplars) != 1 || f.Exemplars[0].Label != "trace_id" || f.Exemplars[0].Value != id {
			t.Errorf("cpu.hot_path exemplars = %+v; want one trace_id %s", f.Exemplars, id)
		}
		return
	}
	t.Fatal("cpu.hot_path not in findings")
}

// TestEvidenceCodesAreCatalogCodes checks that every code of the evidence table is a code of the catalog, so the table cannot drift.
func TestEvidenceCodesAreCatalogCodes(t *testing.T) {
	catalog := map[string]bool{}
	for _, c := range report.Codes() {
		catalog[c] = true
	}
	for _, e := range evidenceList {
		if !catalog[e.Code] {
			t.Errorf("evidence code %s is not in report.Codes", e.Code)
		}
	}
}

// TestRoundSendsEveryKind checks what one round of the continuous feed sends: three sessions (done, skipped step, failed), one session end
// per session with its state, and the three refusals of RFC-0014 §4.1, each reason once.
func TestRoundSendsEveryKind(t *testing.T) {
	var events []gopherscope.Event
	round(context.Background(), func(e gopherscope.Event) { events = append(events, e) }, 7, nil)
	starts, skipped := 0, 0
	ends := map[report.State]int{}
	reasons := map[string]int{}
	for _, e := range events {
		switch e.Kind {
		case gopherscope.EventSessionStart:
			starts++
		case gopherscope.EventSessionEnd:
			ends[e.Report.Session.State]++
		case gopherscope.EventStepEnd:
			if e.Step.Skipped != "" {
				skipped++
			}
		case gopherscope.EventDenied:
			reasons[e.Reason]++
		}
	}
	if starts != 3 || ends[report.StateDone] != 2 || ends[report.StateFailed] != 1 || skipped != 1 {
		t.Errorf("starts %d, ends %v, skipped %d; want 3, 2 done and 1 failed, 1", starts, ends, skipped)
	}
	if len(reasons) != 3 || reasons["unauthorized"] != 1 || reasons["rate_limited"] != 1 || reasons["busy"] != 1 {
		t.Errorf("refusals %v; want each of the three reasons once", reasons)
	}
}
