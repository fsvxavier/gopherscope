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

// TestDriftEdges: a baseline p99 of 0 ms at the start has no defined fraction (+Inf, discarded) unless the end is also 0; a drift of exactly
// driftLimit is accepted, because only a drift above it discards the round.
func TestDriftEdges(t *testing.T) {
	zero := measurement{}
	if got := driftPct(zero, zero); got != 0 {
		t.Errorf("driftPct(0, 0) = %v, want 0", got)
	}
	res := result{BaselineEnd: measurement{P99ms: 1.0}}
	markDrift(&res)
	if !res.Discarded {
		t.Errorf("start 0 ms and end 1 ms: Discarded = false, want true")
	}
	res = result{BaselineStart: measurement{P99ms: 2.0}, BaselineEnd: measurement{P99ms: 2.0 * (1 + driftLimit/100)}}
	res.DriftP99Pct = driftPct(res.BaselineStart, res.BaselineEnd)
	if res.DriftP99Pct > driftLimit+1e-9 {
		t.Errorf("drift at the limit = %v, want <= %v", res.DriftP99Pct, driftLimit)
	}
}

// TestCPUPerSessionMS: the CPU per session is the CPU above the baseline scaled to the phase wall time, per session; it is negative when the
// phase ran cooler than its baseline, which is the noise of the method (docs/overhead.md section 7.4), and 0 without sessions.
func TestCPUPerSessionMS(t *testing.T) {
	base := measurement{CPUSec: 10, WallS: 100}
	if got := cpuPerSessionMS(base, measurement{CPUSec: 9, WallS: 100, Sessions: 2}); got != -500 {
		t.Errorf("cooler phase = %v ms, want -500", got)
	}
	if got := cpuPerSessionMS(base, measurement{CPUSec: 10.4, WallS: 100, Sessions: 2}); got < 199.9 || got > 200.1 {
		t.Errorf("warmer phase = %v ms, want 200", got)
	}
	if got := cpuPerSessionMS(base, measurement{CPUSec: 12, WallS: 100}); got != 0 {
		t.Errorf("no sessions = %v, want 0", got)
	}
	if got := medianFloat([]float64{4, -2, 1, 3}); got != 2 {
		t.Errorf("medianFloat even = %v, want 2", got)
	}
}

// TestMeasureInterleaved: measure with the interleaved order and -profile fills the first and the last baseline (the ends of the drift), sets
// the drift consistently with them, records the samples of every segment, and writes the CPU and block profile of each of the five segments.
func TestMeasureInterleaved(t *testing.T) {
	dir := t.TempDir()
	phases := profileKinds()[:2]
	res, err := measure(config{duration: 500 * time.Millisecond, rate: 100, workers: 4, run: "inter", phases: phases, interleave: true,
		profile: filepath.Join(dir, "p")})
	if err != nil {
		t.Fatalf("measure: %v", err)
	}
	if len(res.Rows) != 2 || !res.Interleave {
		t.Fatalf("rows = %d interleave = %v, want 2 and true", len(res.Rows), res.Interleave)
	}
	if res.BaselineStart.Requests == 0 || res.BaselineEnd.Requests == 0 {
		t.Errorf("requests at the ends = %d and %d, want both recorded", res.BaselineStart.Requests, res.BaselineEnd.Requests)
	}
	if want := driftPct(res.BaselineStart, res.BaselineEnd); res.DriftP99Pct != want || res.Discarded != (want > driftLimit) {
		t.Errorf("drift %v discarded %v, want %v and %v", res.DriftP99Pct, res.Discarded, want, want > driftLimit)
	}
	files, err := filepath.Glob(filepath.Join(dir, "p-*.pprof"))
	if err != nil || len(files) != 10 {
		t.Errorf("profiles = %d (%v), want 10 (cpu and block of 5 segments)", len(files), err)
	}
}
