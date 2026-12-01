//go:build live

// File demo_live_test.go checks in the backends the two commands that send telemetry to the stack: T13, the command of the README of
// examples/otel (job unknown_service:otel, since it sets no service.name), and T14, examples/otel-demo (job otel-demo), where each of the 22
// codes has a value above zero in M2 and each has its M3 evidence, with the threshold when its pair has one (RFC-0017 §9 T13 and T14). The
// commands run in cmd/up, before the tests, so the tests only read the backends.

package dashboards

import (
	"context"
	"fmt"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tests/live/dashboards/feed"
	"github.com/fsvxavier/gopherscope/tests/live/pkg/stack"
)

// TestReadmeCommands checks T13: the command of the README of examples/otel sent its sessions to the stack. Its exit code is checked by
// cmd/up, which fails the run when the command does not exit 0.
func TestReadmeCommands(t *testing.T) {
	skipWithoutStack(t)
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	err := stack.Poll(ctx, func() (bool, error) {
		s, err := client.PromQuery(ctx, `sum(gopherscope_sessions_total{job="unknown_service:otel"})`)
		return err == nil && len(s) > 0 && s[0].Value > 0, err
	})
	if err != nil {
		t.Fatalf("T13: o comando do README não enviou sessões ao Prometheus: %v", err)
	}
}

// TestDemoRealData checks T14: every one of the 22 codes has a value above zero in M2 for job otel-demo, each has M3 evidence with a value,
// and the codes whose pairs have a threshold have the threshold series (RFC-0014 R14 regra 5).
func TestDemoRealData(t *testing.T) {
	skipWithoutStack(t)
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	var missingM2, missingM3, missingTh []string
	// The demo was sent by cmd/up before the tests, but the backends can still be ingesting it: the whole check is repeated until it passes
	// or the deadline ends, and the lists of the last pass are what the failure names.
	err := stack.Poll(ctx, func() (bool, error) {
		missingM2, missingM3, missingTh = nil, nil, nil
		for _, code := range report.Codes() {
			s, err := client.PromQuery(ctx, fmt.Sprintf(`sum by (gopherscope_finding_code) (gopherscope_findings_total{job="otel-demo",gopherscope_finding_code=%q})`, code))
			if err != nil || len(s) == 0 || s[0].Value <= 0 {
				missingM2 = append(missingM2, code)
			}
		}
		for _, code := range report.Codes() {
			roles, err := client.PromQuery(ctx, fmt.Sprintf(`count by (gopherscope_evidence_role) ({__name__=~"gopherscope_finding_evidence_.+",job="otel-demo",gopherscope_finding_code=%q})`, code))
			if err != nil {
				return false, fmt.Errorf("T14 M3 %s: %w", code, err)
			}
			has := map[string]bool{}
			for _, r := range roles {
				has[r.Labels["gopherscope_evidence_role"]] = r.Value > 0
			}
			if !has["value"] {
				missingM3 = append(missingM3, code)
			}
			threshold := false
			for _, e := range feed.PairsOf(code) {
				threshold = threshold || e.Threshold
			}
			if threshold && !has["threshold"] {
				missingTh = append(missingTh, code)
			}
		}
		return len(missingM2)+len(missingM3)+len(missingTh) == 0, nil
	})
	if err != nil && len(missingM2)+len(missingM3)+len(missingTh) == 0 {
		t.Fatalf("T14: %v", err)
	}
	if len(missingM2)+len(missingM3)+len(missingTh) > 0 {
		t.Errorf("T14: sem M2 > 0: %v; sem M3 value: %v; sem M3 threshold nos pares com limiar: %v", missingM2, missingM3, missingTh)
	}
}
