// File output_test.go checks the recorded folders of every example (RFC-0016 §5 R5, ADR-0024): each report.json of output/ and output-fixed/
// has a report.html that the page of its own report reproduces byte for byte, and no file of those folders names the machine that
// recorded it.

package examples

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"

	// The examples link the whole library, and the page lists the thresholds declared in the binary (render/html, thresholdRows). This
	// test links the same packages, so it renders the page the examples render.
	_ "github.com/fsvxavier/gopherscope"
)

// outputDirs returns the output/ and output-fixed/ folders of every example, relative to this package.
func outputDirs(t *testing.T) []string {
	t.Helper()
	var dirs []string
	for _, name := range []string{"output", "output-fixed"} {
		m, err := filepath.Glob(filepath.Join("..", "..", "examples", "*", name))
		if err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, m...)
	}
	if len(dirs) == 0 {
		t.Fatal("no output folder found under examples/")
	}
	return dirs
}

// TestReportHTMLMatchesJSON fails when an output folder has no report.html, or when its report.html is not the page of its report.json.
func TestReportHTMLMatchesJSON(t *testing.T) {
	for _, dir := range outputDirs(t) {
		raw, err := os.ReadFile(filepath.Join(dir, "report.json"))
		if err != nil {
			t.Errorf("%s: %v", dir, err)
			continue
		}
		page, err := os.ReadFile(filepath.Join(dir, "report.html"))
		if err != nil {
			t.Errorf("%s: report.html missing: %v", dir, err)
			continue
		}
		r, err := report.Decode(raw)
		if err != nil {
			t.Errorf("%s: %v", dir, err)
			continue
		}
		want, err := exampletest.RenderHTML(r)
		if err != nil {
			t.Errorf("%s: %v", dir, err)
			continue
		}
		if !bytes.Equal(page, want) {
			t.Errorf("%s: report.html differs from the page of report.json; record it again with make examples-record", dir)
		}
	}
}

// TestOutputNamesNoMachine fails when a file of an output folder contains the host name of the machine that recorded it (ADR-0011,
// RFC-0016 §7). The examples of servers used to write it into the Instance of the page.
func TestOutputNamesNoMachine(t *testing.T) {
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	if host == "" {
		t.Skip("the machine has no host name")
	}
	for _, dir := range outputDirs(t) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(strings.ToLower(string(data)), strings.ToLower(host)) {
				t.Errorf("%s names the host of the machine that recorded it", filepath.Join(dir, e.Name()))
			}
		}
	}
}
