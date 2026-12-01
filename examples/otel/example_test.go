// File example_test.go holds the invariants of the OpenTelemetry example (RFC-0016 §5 R4): the planted loop is found on its line, and the
// telemetry of the session reaches the exporters. It runs the commands of its README too (R6).

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestOTLPMode runs the scenario with the endpoint of a local server (RFC-0017 §5 R8): the server gets one POST with a body for each
// signal, and the standard output gets nothing, because the OTLP exporters replace the standard ones.
func TestOTLPMode(t *testing.T) {
	// The test checks that the signals arrive, not the findings, so the session is shortened (the package budget is under 20 s with -race).
	oldWindow := scenarioWindow
	scenarioWindow = 300 * time.Millisecond
	t.Cleanup(func() { scenarioWindow = oldWindow })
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

// otlpDeadline is the longest the scenario may take with an endpoint that does not answer: the session of two seconds plus the exports,
// each bounded by exportTimeout. A hang or the default retry of one minute of the exporters goes far beyond it.
const otlpDeadline = 10 * time.Second

// TestOTLPUnreachable runs the scenario against an endpoint that refuses the connection and against one that accepts it and never answers.
// In both the scenario ends before otlpDeadline and returns its report together with the export error, so that main prints the findings
// and then fails. The session and the shutdown wait are shortened here; the example itself runs two seconds and waits five.
func TestOTLPUnreachable(t *testing.T) {
	oldWindow, oldShutdown := scenarioWindow, shutdownTimeout
	scenarioWindow, shutdownTimeout = 300*time.Millisecond, time.Second
	t.Cleanup(func() { scenarioWindow, shutdownTimeout = oldWindow, oldShutdown })
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedAddr := closed.Addr().String()
	_ = closed.Close()

	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = silent.Close() }()
	var conns []net.Conn
	var mu sync.Mutex
	defer func() {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	}()
	go func() {
		for {
			c, err := silent.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
		}
	}()

	for name, addr := range map[string]string{"refused": closedAddr, "silent": silent.Addr().String()} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			r, err := runScenario("en-US", addr, io.Discard)
			elapsed := time.Since(start)
			t.Logf("%s: %v, err=%v", name, elapsed, err)
			if elapsed > otlpDeadline {
				t.Errorf("took %v, more than %v", elapsed, otlpDeadline)
			}
			if r == nil {
				t.Fatal("the report must come back with the export error, so that the findings are printed")
			}
			if err == nil {
				t.Error("an endpoint that does not answer must return the export error")
			}
		})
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

// TestDemoFlag checks that -demo does not combine with -record: the demonstration writes telemetry, and -record writes none (RFC-0017 §5 R9,
// item 4).
func TestDemoFlag(t *testing.T) {
	if err := checkFlags(true, "output"); err == nil {
		t.Fatal("-demo with -record was accepted")
	}
	if err := checkFlags(true, ""); err != nil {
		t.Fatal(err)
	}
	if err := checkFlags(false, "output"); err != nil {
		t.Fatal(err)
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
