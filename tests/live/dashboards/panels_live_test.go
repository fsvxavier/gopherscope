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

// dsUID maps the type of a data source to the uid the provisioning gives it (RFC-0017 R1, §3).
var dsUID = map[string]string{"prometheus": "prometheus", "loki": "loki", "tempo": "tempo"}

// positivePrefixes are the titles of the panels whose value must be above zero (T11): M2 in each area dashboard, and O1, O3 and O5 in the
// overview.
var positivePrefixes = []string{"M2 ", "O1 ", "O3 ", "O5 "}

// result is what one target returned: its frames, the rows of the frames, and the largest value of a numeric field.
type result struct {
	rows   int
	max    float64
	hasMax bool
}

// substitute replaces "$service" by ".+" in every string of v, recursively. ".+" is the All value of the variable (RFC-0017 §10.1,
// 2026-12-01: Loki refuses {service_name=~".*"}); with it every series of the feed matches.
func substitute(v any) any {
	switch x := v.(type) {
	case string:
		return strings.ReplaceAll(x, "$service", ".+")
	case []any:
		for i := range x {
			x[i] = substitute(x[i])
		}
		return x
	case map[string]any:
		for k := range x {
			x[k] = substitute(x[k])
		}
		return x
	}
	return v
}

// targets returns the targets of a dashboard with its panels (rows included), each with its data source resolved and its variables set.
func targets(d map[string]any) []map[string]any {
	var out []map[string]any
	var walk func(panels []any)
	walk = func(panels []any) {
		for _, p := range panels {
			panel, ok := p.(map[string]any)
			if !ok {
				continue
			}
			if nested, ok := panel["panels"].([]any); ok {
				walk(nested)
			}
			ts, _ := panel["targets"].([]any)
			for _, tv := range ts {
				tg, ok := tv.(map[string]any)
				if !ok {
					continue
				}
				ds, _ := tg["datasource"].(map[string]any)
				if ds == nil {
					ds, _ = panel["datasource"].(map[string]any)
				}
				typ, _ := ds["type"].(string)
				tg["datasource"] = map[string]any{"type": typ, "uid": dsUID[typ]}
				tg["intervalMs"] = 15000
				tg["maxDataPoints"] = 200
				if _, ok := tg["refId"]; !ok {
					tg["refId"] = "A"
				}
				// The title travels with the target so the test can name the panel of a failure.
				tg["_title"] = panel["title"]
				out = append(out, substitute(tg).(map[string]any))
			}
		}
	}
	if ps, ok := d["panels"].([]any); ok {
		walk(ps)
	}
	return out
}

// parseFrames reads the frames of a Grafana query response for refID: the rows of each frame, and the largest value of its numeric fields.
func parseFrames(raw []byte, refID string) (result, error) {
	var out struct {
		Results map[string]struct {
			Error  string `json:"error"`
			Frames []struct {
				Schema struct {
					Fields []struct {
						Type string `json:"type"`
					} `json:"fields"`
				} `json:"schema"`
				Data struct {
					Values [][]json.RawMessage `json:"values"`
				} `json:"data"`
			} `json:"frames"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return result{}, err
	}
	r, ok := out.Results[refID]
	if !ok {
		return result{}, fmt.Errorf("sem resultado para %s", refID)
	}
	if r.Error != "" {
		return result{}, fmt.Errorf("%s", r.Error)
	}
	var res result
	for _, f := range r.Frames {
		if len(f.Data.Values) > 0 && len(f.Data.Values[0]) > 0 {
			res.rows += len(f.Data.Values[0])
		}
		for i, col := range f.Data.Values {
			if i >= len(f.Schema.Fields) || f.Schema.Fields[i].Type != "number" {
				continue
			}
			for _, raw := range col {
				var v float64
				if json.Unmarshal(raw, &v) == nil {
					if !res.hasMax || v > res.max {
						res.max, res.hasMax = v, true
					}
				}
			}
		}
	}
	return res, nil
}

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
			body, _ := json.Marshal(map[string]any{"queries": []any{tg}, "from": "now-1h", "to": "now"})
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

// needsValue reports whether a panel with title must return a value above zero.
func needsValue(title string) bool {
	for _, p := range positivePrefixes {
		if strings.HasPrefix(title, p) {
			return true
		}
	}
	return false
}
