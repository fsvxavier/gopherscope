// File cli_test.go is the end-to-end check of the CLI against the HTTP route (RFC-0013 §4, BE-F3-011): the CPU profile that a session
// serves on profiles/cpu is analyzed by bin/gopherscope analyze --format json, and the findings must have the same code, function and
// line as the report of that session. The app route gets a steady load while the session runs, so the planted defect shows in the
// profile. It runs only with the e2e tag.

//go:build e2e

package e2e

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// finding is the part of a finding the CLI and the HTTP report must agree on.
type finding struct {
	Code     string `json:"code"`
	Function string `json:"function"`
	Line     int    `json:"line"`
}

// keys returns the code, function and line of each finding, in the order of the report.
func keys(t *testing.T, rep *report.Report) []finding {
	t.Helper()
	out := make([]finding, 0, len(rep.Findings))
	for _, f := range rep.Findings {
		out = append(out, finding{Code: f.Code, Function: f.Location.Function, Line: f.Location.Line})
	}
	return out
}

// TestCLIMatchesHTTP downloads the CPU profile of a session on the net/http example, analyzes it with the CLI and compares the findings
// with the report of the session. It fails when the report has no finding, because then the comparison would prove nothing.
func TestCLIMatchesHTTP(t *testing.T) {
	token := newToken(t)
	base := start(t, "nethttp", token)
	root := base + mount

	// The load runs on the application's route until the session is over; the defect is in that route (examples/nethttp).
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
			}
			if resp, err := client.Get(base + "/slug?name=checkout-v2"); err == nil {
				_ = resp.Body.Close()
			}
		}
	}()
	id := cpuSession(t, root, token)
	close(stop)
	<-done

	_, rep := fetchReport(t, root, id, token)
	if len(rep.Findings) == 0 {
		t.Fatal("the session has no finding: the comparison needs at least one")
	}
	prof := call(t, http.MethodGet, root+"/sessions/"+id+"/profiles/cpu", token, nil)
	if prof.status != http.StatusOK {
		t.Fatalf("GET profiles/cpu: status %d, want 200", prof.status)
	}
	path := filepath.Join(t.TempDir(), "cpu.pprof")
	if err := os.WriteFile(path, prof.body, 0o600); err != nil {
		t.Fatal(err)
	}

	bin := filepath.Join("..", "..", "bin", "gopherscope")
	out, err := exec.Command(bin, "analyze", "--format", "json", path).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			t.Fatalf("gopherscope analyze: %v: %s", err, ee.Stderr)
		}
		t.Fatalf("gopherscope analyze: %v", err)
	}
	cli, err := report.Decode(out)
	if err != nil {
		t.Fatalf("analyze --format json: %v", err)
	}
	want, _ := json.Marshal(keys(t, rep))
	got, _ := json.Marshal(keys(t, cli))
	if string(want) != string(got) {
		t.Fatalf("CLI findings differ from the HTTP report:\nhttp: %s\ncli:  %s", want, got)
	}
}
