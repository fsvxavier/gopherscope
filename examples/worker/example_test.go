// File example_test.go holds the invariants of the worker example (RFC-0016 §5 R3 and R4, ADR-0024 item 2) and runs the commands of its README.

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestReportInvariants runs the scenario of main and checks that the report is valid (R4 a) and that the defect is found in compileRule
// on its line of main.go (R4 b).
func TestReportInvariants(t *testing.T) {
	r, err := scenario(false)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	got := exampletest.Decode(t, data)
	if !exampletest.HasFinding(got, "cpu.regex_compile", "compileRule", "main.go") {
		t.Fatalf("cpu.regex_compile in compileRule not found; findings = %d", len(got.Findings))
	}
}

// TestFixedClean runs the scenario on the corrected check (-fixed): the report has no finding in main.go, whatever its code (PRJ-08 §3).
func TestFixedClean(t *testing.T) {
	r, err := scenario(true)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	got := exampletest.Decode(t, data)
	for _, f := range got.Findings {
		if strings.HasSuffix(f.Location.File, "main.go") {
			t.Errorf("-fixed gives %s in %s", f.Code, exampletest.Where(f))
		}
	}
}

// TestForbiddenWithoutToken checks R3 and ADR-0011 on the diagnostic port: with a token, a request without it gets 403, and a request
// with it gets 200.
func TestForbiddenWithoutToken(t *testing.T) {
	h, s, err := newDiag("s3cret")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	srv := httptest.NewServer(h)
	defer srv.Close()
	for header, want := range map[string]int{"": http.StatusForbidden, "Bearer s3cret": http.StatusOK} {
		req, err := http.NewRequest(http.MethodGet, srv.URL+mount+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("Authorization %q: status %d, want %d (%s)", header, resp.StatusCode, want, strings.TrimSpace(string(body)))
		}
	}
}

// TestReportFile checks -report (ADR-0024 item 2): the file it writes is a valid report (R4 a), and the log has one line per problem.
func TestReportFile(t *testing.T) {
	r, err := scenario(false)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "report.json")
	var buf bytes.Buffer
	if err := writeReport(file, r, slog.New(slog.NewTextHandler(&buf, nil))); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	exampletest.Decode(t, data)
	if got, want := strings.Count(buf.String(), "msg=problem"), len(r.Findings); got != want {
		t.Fatalf("log has %d problem lines, the report has %d findings", got, want)
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}

// TestAuthorizerLoopbackWithoutToken checks the branch without a token: only 127.0.0.1 passes (RFC-0016 §5 R3, ADR-0011; PR #62
// review B1).
func TestAuthorizerLoopbackWithoutToken(t *testing.T) {
	auth := authorizer("")
	for addr, ok := range map[string]bool{"127.0.0.1:5000": true, "10.0.0.5:5000": false, "[::1]:5000": false, "bad": false} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = addr
		if err := auth(r); (err == nil) != ok {
			t.Errorf("authorizer(\"\") with RemoteAddr %q: err = %v, want pass = %v", addr, err, ok)
		}
	}
}
