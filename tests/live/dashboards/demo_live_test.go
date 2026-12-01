//go:build live

// File demo_live_test.go runs the two commands that send telemetry to the stack: T13, the command of the README of examples/otel
// (bin/examples/otel -otlp 127.0.0.1:4318), and T14, examples/otel-demo with the same flag, which must show the 22 codes in the panels
// with real data (RFC-0017 §9 T13 and T14). The binaries are the ones make examples builds, so no go run compiles in the timeout.

package dashboards

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// runDemo runs the binary bin with -otlp to the collector and fails the test when it does not exit 0. Its output is kept for the message.
func runDemo(t *testing.T, bin string) {
	t.Helper()
	abs, err := filepath.Abs(bin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(abs); err != nil {
		t.Fatalf("falta o binário %s: rode make examples antes de make live: %v", bin, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, abs, "-otlp", otlpEndpoint).CombinedOutput()
	if err != nil {
		t.Fatalf("%s -otlp %s: %v\n%s", bin, otlpEndpoint, err, tail(out))
	}
}

// tail returns the last lines of out, for the message of a failed command.
func tail(out []byte) string {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) > 20 {
		lines = lines[len(lines)-20:]
	}
	return strings.Join(lines, "\n")
}

// TestReadmeCommands checks T13: the command that the README of examples/otel gives to send telemetry exits 0 against the stack.
func TestReadmeCommands(t *testing.T) {
	skipWithoutStack(t)
	runDemo(t, "../../../bin/examples/otel")
}

// TestDemoRealData checks T14: examples/otel-demo exits 0 against the stack, every one of the 22 codes has a value above zero in M2
// with the service.name of the example (job otel-demo), and each code has its M3 evidence, with the threshold when its pair has one.
func TestDemoRealData(t *testing.T) {
	skipWithoutStack(t)
	runDemo(t, "../../../bin/examples/otel-demo")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var missingM2, missingM3, missingTh []string
	codes := report.Codes()
	for _, code := range codes {
		err := poll(ctx, func() (bool, error) {
			s, err := client.PromQuery(ctx, fmt.Sprintf(`sum by (gopherscope_finding_code) (gopherscope_findings_total{job="otel-demo",gopherscope_finding_code=%q})`, code))
			return err == nil && len(s) > 0 && s[0].Value > 0, err
		})
		if err != nil {
			missingM2 = append(missingM2, code)
		}
	}
	for _, code := range codes {
		threshold := false
		for _, e := range pairsOf(code) {
			threshold = threshold || e.threshold
		}
		roles, err := client.PromQuery(ctx, fmt.Sprintf(`count by (gopherscope_evidence_role) ({__name__=~"gopherscope_finding_evidence_.+",job="otel-demo",gopherscope_finding_code=%q})`, code))
		if err != nil {
			t.Fatalf("T14 M3 %s: %v", code, err)
		}
		has := map[string]bool{}
		for _, r := range roles {
			has[r.Labels["gopherscope_evidence_role"]] = r.Value > 0
		}
		if !has["value"] {
			missingM3 = append(missingM3, code)
		}
		if threshold && !has["threshold"] {
			missingTh = append(missingTh, code)
		}
	}
	if len(missingM2)+len(missingM3)+len(missingTh) > 0 {
		t.Errorf("T14: sem M2 > 0: %v; sem M3 value: %v; sem M3 threshold nos pares com limiar: %v", missingM2, missingM3, missingTh)
	}
}
