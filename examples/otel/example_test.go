// File example_test.go holds the invariants of the OpenTelemetry example (RFC-0016 §5 R4): the planted loop is found on its line, and the
// telemetry of the session reaches the exporters. It runs the commands of its README too (R6).

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestOTLPMode runs the scenario with the endpoint of a local server (RFC-0017 §5 R8): the server gets one POST with a body for each
// signal, and the standard output gets nothing, because the OTLP exporters replace the standard ones.
func TestOTLPMode(t *testing.T) {
	var mu sync.Mutex
	got := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		if r.Method == http.MethodPost && len(body) > 0 {
			got[r.URL.Path]++
		}
		mu.Unlock()
	}))
	defer srv.Close()
	var out bytes.Buffer
	if _, err := runScenario("en-US", strings.TrimPrefix(srv.URL, "http://"), &out); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, p := range []string{"/v1/traces", "/v1/metrics", "/v1/logs"} {
		if got[p] == 0 {
			t.Errorf("POST %s with a body not received; got %v", p, got)
		}
	}
	if out.Len() != 0 {
		t.Errorf("the standard output got %d bytes in OTLP mode", out.Len())
	}
}

// TestReportInvariants runs the scenario and checks that the report is valid, that the planted loop is found on its line, and that the
// session span was exported.
func TestReportInvariants(t *testing.T) {
	var out bytes.Buffer
	r, err := scenario("en-US", &out)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	got := exampletest.Decode(t, data)
	if !exampletest.HasFinding(got, "cpu.busy_loop", "spin", "main.go") {
		t.Fatalf("cpu.busy_loop in spin not found; findings = %d", len(got.Findings))
	}
	if !strings.Contains(out.String(), "gopherscope.session") {
		t.Fatal("the session span was not exported")
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
