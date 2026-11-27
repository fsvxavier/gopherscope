// File main_test.go checks rbcheck (BE-F2-008, RFC-0015 §9): the guide of every code, the code of every guide, the code blocks
// of the guides and the compilation of the blocks that are programs. The scenarios write their own catalog and guides in
// temporary directories; testdata/blocks.md holds the fixture of the block reader.

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// writeFile creates dir/name with content.
func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// catalogWith returns a catalog directory whose pt-BR.json has the given codes, plus the messages block that the real file has.
func catalogWith(t *testing.T, codes ...string) string {
	t.Helper()
	dir := t.TempDir()
	var b strings.Builder
	b.WriteString("{")
	for _, c := range codes {
		b.WriteString(`"` + c + `":{"title":"x"},`)
	}
	b.WriteString(`"messages":{"warmup":"x"}}`)
	writeFile(t, dir, "pt-BR.json", b.String())
	writeFile(t, dir, "evidence.json", "{}")
	return dir
}

// TestMissingRunbook: a code without its guide is reported by name and the run fails.
func TestMissingRunbook(t *testing.T) {
	cat := catalogWith(t, "cpu.hot_path")
	var out bytes.Buffer
	if code := run(cat, t.TempDir(), &out); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(out.String(), "cpu.hot_path: guia ausente") {
		t.Errorf("output %q does not name the missing guide", out.String())
	}
}

// TestOrphanRunbook: a guide without a code is reported; README.md is not a guide and is ignored.
func TestOrphanRunbook(t *testing.T) {
	cat := catalogWith(t, "cpu.hot_path")
	rb := t.TempDir()
	writeFile(t, rb, "cpu-hot-path.md", "# ok\n")
	writeFile(t, rb, "xpto.md", "# orfao\n")
	writeFile(t, rb, "README.md", "# indice, sem codigo\n")
	var out bytes.Buffer
	if code := run(cat, rb, &out); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(out.String(), "xpto.md: sem código no catálogo") {
		t.Errorf("output %q does not name the orphan guide", out.String())
	}
	if strings.Contains(out.String(), "README") {
		t.Errorf("README.md was checked as a guide: %q", out.String())
	}
}

// TestExtractBlocks: the two go blocks are read with their source line, the bash block is not.
func TestExtractBlocks(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("testdata", "blocks.md"))
	if err != nil {
		t.Fatal(err)
	}
	bs := extract("blocks.md", src)
	if len(bs) != 2 {
		t.Fatalf("extracted %d blocks, want 2", len(bs))
	}
	if bs[0].Line != 5 || !bs[0].Program {
		t.Errorf("first block: line %d program %v, want line 5 program true", bs[0].Line, bs[0].Program)
	}
	if bs[1].Line != 13 || bs[1].Program {
		t.Errorf("second block: line %d program %v, want line 13 program false", bs[1].Line, bs[1].Program)
	}
}

// TestCompileOK: a program block that compiles passes.
func TestCompileOK(t *testing.T) {
	if err := checkBlock(block{File: "g.md", Line: 1, Src: "package main\n\nfunc main() {}\n", Program: true}); err != nil {
		t.Fatalf("valid program rejected: %v", err)
	}
}

// TestCompileFail: a program block with a type error fails with the guide, the line and the compiler message.
func TestCompileFail(t *testing.T) {
	b := block{File: "g.md", Line: 10, Src: "package main\n\nfunc main() {\n\tvar x int = \"a\"\n\t_ = x\n}\n", Program: true}
	err := checkBlock(b)
	if err == nil {
		t.Fatal("type error accepted")
	}
	if !regexp.MustCompile(`^g\.md:1[0-9]: .*cannot use`).MatchString(err.Error()) {
		t.Errorf("message %q does not carry guide, line and compiler error", err)
	}
}

// TestSnippetSyntax: a snippet with a syntax error fails; a valid snippet passes (gofmt -e analysis, no compilation).
func TestSnippetSyntax(t *testing.T) {
	if err := checkBlock(block{File: "g.md", Line: 3, Src: "x := (\n", Program: false}); err == nil {
		t.Error("snippet with a syntax error accepted")
	}
	if err := checkBlock(block{File: "g.md", Line: 3, Src: "x := 1\n", Program: false}); err != nil {
		t.Errorf("valid snippet rejected: %v", err)
	}
}

// TestSkipMarker: a block under <!-- rbcheck:skip --> is not checked, even when it has a syntax error.
func TestSkipMarker(t *testing.T) {
	cat := catalogWith(t, "cpu.hot_path")
	rb := t.TempDir()
	writeFile(t, rb, "cpu-hot-path.md", "# guia\n\n<!-- rbcheck:skip -->\n```go\nx := (\n```\n")
	var out bytes.Buffer
	if code := run(cat, rb, &out); code != 0 {
		t.Fatalf("exit %d, want 0; output %q", code, out.String())
	}
}

// TestRealRunbooks runs rbcheck over the real catalog and the 22 guides: the repository must pass.
func TestRealRunbooks(t *testing.T) {
	var out bytes.Buffer
	if code := run("../../report/catalog", "../../Arch/Runbooks/Backend", &out); code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out.String())
	}
}

// TestSlugMatchesReport: the guide name of each code is the one report writes in Finding.Runbook (DER-02 §3), so the two
// rules cannot drift apart. Each code is rendered with the first unit that renders, as in the root package test.
func TestSlugMatchesReport(t *testing.T) {
	for _, code := range report.Codes() {
		var got string
		for _, u := range []string{"ratio", "nanoseconds", "bytes", "count"} {
			f := report.Finding{Code: code, Severity: report.SeverityHigh, Confidence: report.ConfidenceMedium,
				Attribution: report.AttributionUser,
				Evidence:    []report.Evidence{{Metric: "primary", Value: 0.5, Unit: u, Threshold: 0.1, WindowNS: 30000000000}}}
			if txt, err := report.RenderText(f, "pt-BR"); err == nil {
				got = txt.Runbook
				break
			}
		}
		if want := slug(code); got != want {
			t.Errorf("%s: report says guide %q, rbcheck says %q", code, got, want)
		}
	}
}

// TestRunInputErrors: a catalog or a guide directory that cannot be read, or a catalog that is not JSON, exits with 2.
func TestRunInputErrors(t *testing.T) {
	bad := t.TempDir()
	writeFile(t, bad, "pt-BR.json", "{ não é json")
	cases := map[string][2]string{
		"no catalog":   {t.TempDir(), t.TempDir()},
		"bad json":     {bad, t.TempDir()},
		"no guide dir": {catalogWith(t, "cpu.hot_path"), filepath.Join(t.TempDir(), "absent")},
	}
	for name, c := range cases {
		var out bytes.Buffer
		if code := run(c[0], c[1], &out); code != 2 {
			t.Errorf("%s: exit %d, want 2; output %q", name, code, out.String())
		}
	}
}

// TestCompileUnknownImport: a block that imports a package outside the standard library fails, with its guide and line.
func TestCompileUnknownImport(t *testing.T) {
	b := block{File: "g.md", Line: 4, Src: "package main\n\nimport \"example.invalid/nope\"\n\nfunc main() { nope.F() }\n", Program: true}
	if err := checkBlock(b); err == nil || !strings.HasPrefix(err.Error(), "g.md:") {
		t.Errorf("unknown import: error %v, want a g.md:<line> message", err)
	}
}
