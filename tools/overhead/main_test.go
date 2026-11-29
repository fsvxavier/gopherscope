// File main_test.go is the smoke test of tools/overhead (BE-F4-005 Passo 1): a short measurement of every profile must give one row per
// profile, each with its baseline and its session, in the JSON the tool writes.

package main

import (
	"encoding/json"
	"testing"
	"time"
)

// TestOverheadSmoke runs the nine profiles for two seconds each, against one baseline, and checks the JSON of the result.
func TestOverheadSmoke(t *testing.T) {
	res, err := measure(config{duration: 2 * time.Second, rate: 100, workers: 4, run: "smoke", phases: profileKinds()})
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
			WithSession json.RawMessage `json:"with_session"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Rows) != 9 {
		t.Fatalf("rows = %d, want one per profile (9)", len(doc.Rows))
	}
	for _, r := range doc.Rows {
		if len(r.Baseline) == 0 || len(r.WithSession) == 0 {
			t.Errorf("row %s: baseline or with_session missing", r.Phase)
		}
	}
}
