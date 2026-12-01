//go:build live

// File panels_live_test.go checks T11 of RFC-0017 §9: every target of every panel of the six dashboards returns through POST /api/ds/query
// of Grafana at least one frame with a row, and the panels M2, O1, O3 and O5 return a value above zero. It reads the dashboards from
// examples/dashboards, so the test runs the JSON that is provisioned, not a copy.

package dashboards

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// dashboardFiles lists the dashboards of examples/dashboards, sorted.
func dashboardFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("../../../examples/dashboards/dashboards/*.json")
	if err != nil || len(files) != 6 {
		t.Fatalf("T11: os seis dashboards de examples/dashboards não foram achados: %v (%d)", err, len(files))
	}
	sort.Strings(files)
	return files
}

// TestEveryPanelHasData checks T11 for every target of every panel. It collects all the failures before it fails, so one run names every
// empty panel.
func TestEveryPanelHasData(t *testing.T) {
	skipWithoutStack(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var fails []string
	for _, f := range dashboardFiles(t) {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var d map[string]any
		if err := json.Unmarshal(raw, &d); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		uid, _ := d["uid"].(string)
		for _, tg := range targets(d) {
			title, _ := tg["_title"].(string)
			delete(tg, "_title")
			body, _ := json.Marshal(map[string]any{"queries": []any{tg}, "from": "now-10m", "to": "now"})
			status, resp, err := client.GrafanaQuery(ctx, body)
			if err != nil || status != 200 {
				fails = append(fails, fmt.Sprintf("%s %q refId %v: status %d, erro %v", uid, title, tg["refId"], status, err))
				continue
			}
			res, err := parseFrames(resp, fmt.Sprint(tg["refId"]))
			if err != nil {
				fails = append(fails, fmt.Sprintf("%s %q refId %v: %v", uid, title, tg["refId"], err))
				continue
			}
			if res.rows == 0 {
				fails = append(fails, fmt.Sprintf("%s %q refId %v: sem linha", uid, title, tg["refId"]))
				continue
			}
			if needsValue(title) && (!res.hasMax || res.max <= 0) {
				fails = append(fails, fmt.Sprintf("%s %q refId %v: valor %v, pede > 0", uid, title, tg["refId"], res.max))
			}
		}
	}
	if len(fails) > 0 {
		t.Errorf("T11: %d alvo(s) sem dado:\n  %s", len(fails), strings.Join(fails, "\n  "))
	}
}
