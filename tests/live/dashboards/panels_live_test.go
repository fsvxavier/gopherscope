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

	"github.com/fsvxavier/gopherscope/tests/live/pkg/stack"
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

// check is one target of one panel: where it is, and the target as Grafana takes it.
type check struct {
	uid, title string
	target     map[string]any
}

// run queries the target once and returns the reason it fails T11, or "" when it passes.
func (c check) run(ctx context.Context) string {
	body, _ := json.Marshal(map[string]any{"queries": []any{c.target}, "from": "now-10m", "to": "now"})
	status, resp, err := client.GrafanaQuery(ctx, body)
	where := fmt.Sprintf("%s %q refId %v", c.uid, c.title, c.target["refId"])
	if err != nil || status != 200 {
		return fmt.Sprintf("%s: status %d, erro %v", where, status, err)
	}
	res, err := parseFrames(resp, fmt.Sprint(c.target["refId"]))
	if err != nil {
		return fmt.Sprintf("%s: %v", where, err)
	}
	if res.rows == 0 {
		return where + ": sem linha"
	}
	if needsValue(c.title) && (!res.hasMax || res.max <= 0) {
		return fmt.Sprintf("%s: valor %v, pede > 0", where, res.max)
	}
	return ""
}

// TestEveryPanelHasData checks T11 for every target of every panel. The feed keeps sending while the tests run, so a target that is empty
// now can have data a second later: the failing targets are queried again until all pass or the deadline ends (20 s, under the 30 s of the
// package). The failures that remain at the deadline are all named, so one run shows every empty panel.
func TestEveryPanelHasData(t *testing.T) {
	skipWithoutStack(t)
	ctx, cancel := pollCtx(t)
	defer cancel()
	var pending []check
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
			pending = append(pending, check{uid: uid, title: title, target: tg})
		}
	}
	total := len(pending)
	var fails, firstPass []string
	first, tries := true, 0
	// The poll never returns an error: a failing target is a reason to try again, and the deadline ends the loop. A pass that the deadline
	// cuts short is dropped, so the failures reported are the reasons of the last complete pass, not "context deadline exceeded" (review B2).
	_ = stack.Poll(ctx, func() (bool, error) {
		var still []check
		var cur []string
		for _, c := range pending {
			if reason := c.run(ctx); reason != "" {
				still = append(still, c)
				cur = append(cur, reason)
			}
		}
		if ctx.Err() != nil {
			return true, nil
		}
		tries++
		pending, fails = still, cur
		if first {
			firstPass, first = append([]string(nil), fails...), false
		}
		return len(pending) == 0, nil
	})
	if len(fails) == 0 && len(pending) > 0 {
		fails = append(fails, fmt.Sprintf("%d alvo(s) sem resposta antes do prazo, nenhuma passada completa", len(pending)))
	}
	if len(fails) == 0 && len(firstPass) > 0 {
		t.Logf("T11: %d alvo(s) sem dado na primeira consulta, com dado depois de %d tentativa(s):\n  %s", len(firstPass), tries, strings.Join(firstPass, "\n  "))
	}
	if len(fails) > 0 {
		t.Errorf("T11: %d de %d alvo(s) sem dado depois de %d passada(s):\n  %s", len(fails), total, tries, strings.Join(fails, "\n  "))
	}
}
