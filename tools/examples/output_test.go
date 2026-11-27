// File output_test.go checks that no recorded folder of an example (output/ and output-fixed/, RFC-0016 §5 R5, ADR-0024) names the
// machine that recorded it. The page of each report is checked in the test of its example (exampletest.CheckRecorded).

package examples

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
	for _, name := range []string{"output", "output-fixed"} {
		dirs, err := filepath.Glob(filepath.Join("..", "..", "examples", "*", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range dirs {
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
}
