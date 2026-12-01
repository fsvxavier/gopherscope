// File panels_test.go checks the pure helpers of the T11 check without Docker: the substitution of $service, the targets of a dashboard,
// the reading of the frames of a Grafana response, and the panels that must return a value above zero.

package dashboards

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestSubstituteService checks that "$service" becomes ".+" in every string of a nested value.
func TestSubstituteService(t *testing.T) {
	var v any
	if err := json.Unmarshal([]byte(`{"expr":"up{job=~\"$service\"}","list":["$service x"]}`), &v); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(substitute(v))
	want := `{"expr":"up{job=~\".+\"}","list":[".+ x"]}`
	if string(got) != want {
		t.Errorf("substitute = %s; want %s", got, want)
	}
}

// TestTargetsSetsDataSourceAndInterval checks that targets resolves the data source of each target to its uid, sets intervalMs to 60 s
// (the window of the rates, see panels_live_test.go), and substitutes $service.
func TestTargetsSetsDataSourceAndInterval(t *testing.T) {
	const dash = `{"panels":[{"title":"M2 x","datasource":{"type":"prometheus","uid":"${DS_PROMETHEUS}"},
		"targets":[{"refId":"A","expr":"up{job=~\"$service\"}","datasource":{"type":"prometheus","uid":"${DS_PROMETHEUS}"}}]},
		{"title":"row","panels":[{"title":"L1","targets":[{"refId":"B","expr":"{service_name=~\"$service\"}","datasource":{"type":"loki","uid":"${DS_LOKI}"}}]}]}]}`
	var d map[string]any
	if err := json.Unmarshal([]byte(dash), &d); err != nil {
		t.Fatal(err)
	}
	ts := targets(d)
	if len(ts) != 2 {
		t.Fatalf("targets = %d; want 2 (the nested panel of the row included)", len(ts))
	}
	first := ts[0]
	ds := first["datasource"].(map[string]any)
	if ds["uid"] != "prometheus" || ds["type"] != "prometheus" {
		t.Errorf("datasource = %v; want prometheus/prometheus", ds)
	}
	if first["intervalMs"] != 60000 {
		t.Errorf("intervalMs = %v; want 60000", first["intervalMs"])
	}
	if first["expr"] != `up{job=~".+"}` {
		t.Errorf("expr = %v; want the $service replaced by .+", first["expr"])
	}
	if ts[1]["datasource"].(map[string]any)["uid"] != "loki" {
		t.Errorf("loki target uid = %v; want loki", ts[1]["datasource"])
	}
}

// TestParseFramesRowsAndMax checks that the rows of the frames and the largest number of a numeric field are read; the time column is not
// a value.
func TestParseFramesRowsAndMax(t *testing.T) {
	raw := []byte(`{"results":{"A":{"frames":[{"schema":{"fields":[{"type":"time"},{"type":"number"}]},
		"data":{"values":[[1,2],[0.5,7]]}}]}}}`)
	res, err := parseFrames(raw, "A")
	if err != nil {
		t.Fatal(err)
	}
	if res.rows != 2 || !res.hasMax || res.max != 7 {
		t.Errorf("parseFrames = %+v; want rows 2, max 7", res)
	}
}

// TestParseFramesEmptyAndError checks that an empty frame has no rows and that a data source error is returned as an error.
func TestParseFramesEmptyAndError(t *testing.T) {
	res, err := parseFrames([]byte(`{"results":{"A":{"frames":[{"schema":{"fields":[]},"data":{"values":[[]]}}]}}}`), "A")
	if err != nil || res.rows != 0 {
		t.Errorf("empty frame: rows %d, err %v; want 0, nil", res.rows, err)
	}
	if _, err := parseFrames([]byte(`{"results":{"A":{"error":"boom"}}}`), "A"); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("error result: err %v; want boom", err)
	}
}

// TestNeedsValue checks which titles must return a value above zero (M2, O1, O3 and O5).
func TestNeedsValue(t *testing.T) {
	for title, want := range map[string]bool{
		"M2 findings": true, "O1 Sessions by state over time": true, "O3 Denied": true, "O5 Findings": true,
		"O4 Session duration": false, "M3 evidence, nanoseconds": false, "L1 log records": false,
	} {
		if got := needsValue(title); got != want {
			t.Errorf("needsValue(%q) = %v; want %v", title, got, want)
		}
	}
}

// TestPollBudget checks that the polls of a test respect what is left of the deadline of the package, with a reserve for the message.
func TestPollBudget(t *testing.T) {
	tests := []struct {
		name      string
		remaining time.Duration
		has       bool
		want      time.Duration
	}{
		{"no deadline", 0, false, 20 * time.Second},
		{"plenty left", 29 * time.Second, true, 20 * time.Second},
		{"ten seconds left", 10 * time.Second, true, 7 * time.Second},
		{"almost out", 2 * time.Second, true, time.Second},
		{"past the deadline", -time.Second, true, time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pollBudget(tt.remaining, tt.has); got != tt.want {
				t.Errorf("pollBudget(%s, %v) = %s; want %s", tt.remaining, tt.has, got, tt.want)
			}
		})
	}
}
