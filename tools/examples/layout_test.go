// File layout_test.go checks the layout of every example of examples/ (RFC-0016 §3, §5 R1, R2, R8, §9 T1 and T2). It is the only place
// that checks the layout, so a new example is checked by the folder it sits in and not by a list.

package examples

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// nameRE is the rule of RFC-0016 §5 R1 for the name of an example folder.
var nameRE = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

// readmeSections returns the headings of RFC-0016 §5 R2 for the example name, in order (RFC-0016 §10.1, ADR-0024 item 5): after
// "## What it shows" come "## Integrate in 3 steps", only in the integration examples, and "## Read the report", in all of them.
// The examples without integration are the problem-* folders, and the success and offline examples healthy and analyze-offline.
func readmeSections(name string) []string {
	sections := []string{"## What it shows"}
	if integrationExample(name) {
		sections = append(sections, "## Integrate in 3 steps")
	}
	return append(sections, "## Read the report", "## Run", "## Expected output", "## Regenerate")
}

// integrationExample reports whether the example shows an integration (ADR-0024 item 5): every example except the problem-* folders
// and the two that do not integrate a service (healthy, analyze-offline).
func integrationExample(name string) bool {
	return !strings.HasPrefix(name, "problem-") && name != "healthy" && name != "analyze-offline"
}

// examplesDirs returns the folders of examples/, relative to this package, and fails the test when there is none.
func examplesDirs(t *testing.T) []string {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join("..", "..", "examples", "*", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) == 0 {
		t.Fatal("no example module under examples/")
	}
	for i := range dirs {
		dirs[i] = filepath.Dir(dirs[i])
	}
	return dirs
}

// problemCodes maps each code of the report catalog to the folder name its example takes: "." and "_" become "-" (RFC-0016 §5 R1).
func problemCodes() map[string]bool {
	out := make(map[string]bool)
	for _, c := range report.Codes() {
		out["problem-"+strings.NewReplacer(".", "-", "_", "-").Replace(c)] = true
	}
	return out
}

// TestExampleLayout (T1) checks, for every example: the name, the required files, the module path, the replace for the root, the go
// directive that matches the root, and, for a problem-* folder, that the name matches a code of the catalog and output-fixed/ exists.
func TestExampleLayout(t *testing.T) {
	root := mustRead(t, filepath.Join("..", "..", "go.mod"))
	rootGo := directive(t, root, "go")
	codes := problemCodes()
	for _, dir := range examplesDirs(t) {
		name := filepath.Base(dir)
		t.Run(name, func(t *testing.T) {
			if !nameRE.MatchString(name) {
				t.Fatalf("name %q does not match ^[a-z][a-z0-9]*(-[a-z0-9]+)*$ (R1)", name)
			}
			isProblem := strings.HasPrefix(name, "problem-")
			if isProblem && !codes[name] {
				t.Fatalf("problem folder %q matches no code of the catalog (R1)", name)
			}
			required := []string{"go.mod", "main.go", "README.md", "example_test.go", filepath.Join("output", "report.json"), filepath.Join("output", "commands.txt")}
			if isProblem {
				required = append(required, filepath.Join("output-fixed", "report.json"))
			}
			for _, f := range required {
				if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
					t.Errorf("missing %s (RFC-0016 §3): %v", f, err)
				}
			}
			mod := mustRead(t, filepath.Join(dir, "go.mod"))
			if got := directive(t, mod, "module"); got != "example.com/gopherscope-examples/"+name {
				t.Errorf("module = %q, want example.com/gopherscope-examples/%s (I4)", got, name)
			}
			if !bytes.Contains(mod, []byte("replace github.com/fsvxavier/gopherscope => ../..")) {
				t.Error("go.mod without the replace for the root (RFC-0016 §3)")
			}
			if got := directive(t, mod, "go"); got != rootGo {
				t.Errorf("go directive = %q, root has %q", got, rootGo)
			}
		})
	}
}

// TestReadmeSections (T2) checks that the README of every example has the title and the sections of R2 and ADR-0024 item 5, in this
// order: "## Integrate in 3 steps" only where integrationExample says so, and "## Read the report" everywhere.
func TestReadmeSections(t *testing.T) {
	for _, dir := range examplesDirs(t) {
		name := filepath.Base(dir)
		t.Run(name, func(t *testing.T) {
			lines := strings.Split(string(mustRead(t, filepath.Join(dir, "README.md"))), "\n")
			if len(lines) == 0 || lines[0] != "# "+name {
				t.Fatalf("first line = %q, want %q", first(lines), "# "+name)
			}
			at := 0
			for _, want := range readmeSections(name) {
				found := -1
				for i := at; i < len(lines); i++ {
					if lines[i] == want {
						found = i
						break
					}
				}
				if found < 0 {
					t.Fatalf("section %q missing or out of order (R2)", want)
				}
				at = found + 1
			}
		})
	}
}

// adr0021Codes are the 19 codes of ADR-0021 item 2 that have a detector in F1 (the three trace codes come in F3). Each one needs a
// problem-* folder (RFC-0016 §9 T1, from BE-F1-018).
var adr0021Codes = []string{
	"cpu.hot_path", "cpu.serialization", "cpu.regex_compile", "cpu.gc_pressure", "cpu.logging", "cpu.busy_loop",
	"mem.leak", "mem.alloc_churn", "mem.read_all", "mem.heap_escape", "mem.string_concat",
	"conc.goroutine_leak", "conc.deadlock", "conc.mutex_contention", "conc.channel_block", "conc.thread_creation",
	"io.slow_external_call", "io.conn_pool_starvation", "io.n_plus_one",
}

// TestAllProblemCodes (T1, RFC-0016 §9) checks that each of the 19 codes of ADR-0021 item 2 has its problem-* example folder under
// examples/, and that the folder names are the codes with "." and "_" changed to "-" (R1).
func TestAllProblemCodes(t *testing.T) {
	if len(adr0021Codes) != 19 {
		t.Fatalf("list has %d codes, ADR-0021 item 2 has 19", len(adr0021Codes))
	}
	for _, c := range adr0021Codes {
		name := "problem-" + strings.NewReplacer(".", "-", "_", "-").Replace(c)
		t.Run(name, func(t *testing.T) {
			if _, err := os.Stat(filepath.Join("..", "..", "examples", name, "go.mod")); err != nil {
				t.Fatalf("no example folder for %s (ADR-0021 item 2): %v", c, err)
			}
		})
	}
}

// mustRead returns the content of path or fails the test.
func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// directive returns the argument of the first line of gomod that starts with key and a space.
func directive(t *testing.T, gomod []byte, key string) string {
	t.Helper()
	for _, line := range strings.Split(string(gomod), "\n") {
		if rest, ok := strings.CutPrefix(line, key+" "); ok {
			return strings.TrimSpace(rest)
		}
	}
	t.Fatalf("go.mod without %s directive", key)
	return ""
}

// first returns the first element of lines, or "" when there is none.
func first(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return lines[0]
}
