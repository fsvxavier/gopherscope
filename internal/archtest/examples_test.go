// File examples_test.go proves the rules that apply to examples/ (RFC-0016 I5 and R8): an example may import an infrastructure driver,
// because it represents the code of the user, and no module outside examples/ may replace a path into examples/.

package archtest

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestExamplesMayImportInfrastructure proves that r6 does not apply under examples/: a driver imported by an example is not a violation.
func TestExamplesMayImportInfrastructure(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module github.com/fsvxavier/gopherscope\n\ngo 1.26\n")
	writeFile(t, filepath.Join(dir, "doc.go"), "// File doc.go is the root package of the temporary repository.\n\npackage gopherscope\n")
	writeFile(t, filepath.Join(dir, "examples", "x", "go.mod"), "module example.com/gopherscope-examples/x\n\ngo 1.26\n")
	writeFile(t, filepath.Join(dir, "examples", "x", "main.go"), "// File main.go is a user-side example that imports a driver (RFC-0016 I5).\n\npackage main\n\nimport _ \"github.com/redis/go-redis/v9\"\n\nfunc main() {}\n")

	for _, line := range checkRules(t, dir) {
		if strings.HasPrefix(line, "r6:") {
			t.Errorf("r6 disparou em examples/: %s", line)
		}
	}
}

// TestRootReplaceIntoExamplesFails proves r7 (RFC-0016 R8): a root go.mod that replaces a path into examples/ is a violation.
func TestRootReplaceIntoExamplesFails(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module github.com/fsvxavier/gopherscope\n\ngo 1.26\n\nreplace example.com/x => ./examples/x\n")
	writeFile(t, filepath.Join(dir, "doc.go"), "// File doc.go is the root package of the temporary repository.\n\npackage gopherscope\n")

	found := false
	for _, line := range checkRules(t, dir) {
		if strings.HasPrefix(line, "r7:") {
			found = true
		}
	}
	if !found {
		t.Fatal("r7 não disparou para replace em examples/ na raiz")
	}
}
