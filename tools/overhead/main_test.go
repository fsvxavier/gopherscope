// File main_test.go is the smoke test of tools/overhead (BE-F4-005 Passo 1): a short measurement of every profile must give one row per
// profile, each with its baseline and its session, in the JSON the tool writes.

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestOverheadSmoke runs the nine profiles for half a second each, against one baseline, and checks the JSON of the result.
func TestOverheadSmoke(t *testing.T) {
	res, err := measure(config{duration: 500 * time.Millisecond, rate: 100, workers: 4, run: "smoke", phases: profileKinds()})
	if err != nil {
		t.Fatalf("measure: %v", err)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rows []struct {
			Phase       string          `json:"phase"`
			Baseline    json.RawMessage `json:"baseline"`
			WithSession struct {
				Sessions int `json:"sessions"`
			} `json:"with_session"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Rows) != 9 {
		t.Fatalf("rows = %d, want one per profile (9)", len(doc.Rows))
	}
	for _, r := range doc.Rows {
		if len(r.Baseline) == 0 || r.WithSession.Sessions == 0 {
			t.Errorf("row %s: baseline missing or no session ran", r.Phase)
		}
	}
}

// TestInterleavedOrder: with the interleaved order each phase is preceded by its own baseline (base, trace, base, trace, ..., base); without
// it one baseline precedes all the phases. Both end with a baseline, the one the drift of the round is read against.
func TestInterleavedOrder(t *testing.T) {
	phases := []string{"uso-cpu", "uso-trace"}
	if got, want := segmentOrder(phases, true), []string{"base", "uso-cpu", "base", "uso-trace", "base"}; !slices.Equal(got, want) {
		t.Errorf("interleaved = %v, want %v", got, want)
	}
	if got, want := segmentOrder(phases, false), []string{"base", "uso-cpu", "uso-trace", "base"}; !slices.Equal(got, want) {
		t.Errorf("batch = %v, want %v", got, want)
	}
}

// TestDriftRejected: a round whose baseline p99 moves from 1.60 ms at the start to 1.80 ms at the end (12.5%) is marked discarded in the JSON.
func TestDriftRejected(t *testing.T) {
	res := result{BaselineStart: measurement{P99ms: 1.60}, BaselineEnd: measurement{P99ms: 1.80}}
	markDrift(&res)
	if !res.Discarded {
		t.Fatalf("Discarded = false, drift %.1f%%; want a round above 5%% to be discarded", res.DriftP99Pct)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"discarded":true`) {
		t.Errorf("JSON lacks discarded:true: %s", b)
	}
}

// TestDriftAccepted: 1.60 ms at the start and 1.64 ms at the end (2.5%) is an accepted round.
func TestDriftAccepted(t *testing.T) {
	res := result{BaselineStart: measurement{P99ms: 1.60}, BaselineEnd: measurement{P99ms: 1.64}}
	markDrift(&res)
	if res.Discarded {
		t.Errorf("Discarded = true, drift %.1f%%; want an accepted round", res.DriftP99Pct)
	}
	if d := res.DriftP99Pct - 2.5; d > 1e-9 || d < -1e-9 {
		t.Errorf("DriftP99Pct = %.6f, want 2.5", res.DriftP99Pct)
	}
}

// TestMergeSkipsDiscarded: a discarded round does not enter the median. The accepted round carries p99 2.0 ms and the discarded one 9.0 ms;
// the merged p99 must be 2.0 ms, and a merge of discarded rounds alone must fail.
func TestMergeSkipsDiscarded(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, res result) string {
		b, err := json.Marshal(res)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	round := func(run string, p99 float64, discarded bool) result {
		return result{Run: run, Discarded: discarded, Rows: []row{{Phase: "uso-trace", Kind: "uso",
			WithSession: measurement{P99ms: p99}}}}
	}
	ok := write("ok.json", round("ok", 2.0, false))
	bad := write("bad.json", round("bad", 9.0, true))
	out, err := merge([]string{ok, bad})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if got := out.Rows[0].WithSession.P99ms; got != 2.0 {
		t.Errorf("merged p99 = %v, want 2.0 (the discarded round must not count)", got)
	}
	if _, err := merge([]string{bad}); err == nil {
		t.Errorf("merge of discarded rounds only: want an error, got none")
	}
}
