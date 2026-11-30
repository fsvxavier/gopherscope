// File main.go is rbcheck, the check of the diagnosis guides of Arch/Runbooks/Backend (BE-F2-008, RFC-0015 §4.1, §9). It
// confirms that the guides and the codes of the catalog match one to one, and that the code blocks of the guides are valid:
// a block that is a program (it has a package clause) is compiled with go build, and a snippet is parsed with go/format.
// It is a development tool: the go toolchain it calls is not on the execution path of the library (ADR-0003 does not apply).

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"go/scanner"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// slugExceptions maps a code to its guide name when the name is not the slug rule (PRJ-04 §3, Runbook column). It mirrors
// runbookNames in report/catalog.go; the test TestSlugMatchesReport keeps both in step.
var slugExceptions = map[string]string{"io.conn_pool_starvation": "io-conn-pool"}

// slugReplacer turns a code into the identifier of its guide: cpu.hot_path becomes cpu-hot-path.
var slugReplacer = strings.NewReplacer(".", "-", "_", "-")

// slug returns the guide identifier of code.
func slug(code string) string {
	if name, ok := slugExceptions[code]; ok {
		return name
	}
	return slugReplacer.Replace(code)
}

// block is one fenced go block of a guide. Line is the line of the opening fence; Program is true when the block has a
// package clause and is compiled, and false when it is a snippet and only parsed.
type block struct {
	File    string
	Line    int
	Src     string
	Program bool
}

// skipMarker, on the line above a fence, leaves the block out of the check.
const skipMarker = "<!-- rbcheck:skip -->"

// extract returns the go blocks of a guide named file. Other fences (bash, text) are not go blocks and are not returned.
func extract(file string, src []byte) []block {
	var out []block
	lines := strings.Split(string(src), "\n")
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != "```go" {
			continue
		}
		skip := i > 0 && strings.TrimSpace(lines[i-1]) == skipMarker
		start := i
		var body []string
		for i++; i < len(lines) && strings.TrimSpace(lines[i]) != "```"; i++ {
			body = append(body, lines[i])
		}
		if skip {
			continue
		}
		text := strings.Join(body, "\n")
		out = append(out, block{File: file, Line: start + 1, Src: text, Program: hasPackage(body)})
	}
	return out
}

// hasPackage reports whether the first non-blank line of a block is a package clause.
func hasPackage(body []string) bool {
	for _, l := range body {
		if strings.TrimSpace(l) == "" {
			continue
		}
		return strings.HasPrefix(strings.TrimSpace(l), "package ")
	}
	return false
}

// checkBlock compiles a program block or parses a snippet. A problem is returned as "<guia>:<linha>: <mensagem>", with the line
// of the guide, not of the block.
func checkBlock(b block) error {
	if !b.Program {
		_, err := format.Source([]byte(b.Src))
		if err == nil {
			return nil
		}
		var list scanner.ErrorList
		if errors.As(err, &list) && len(list) > 0 {
			return fmt.Errorf("%s:%d: %s", b.File, b.Line+list[0].Pos.Line, list[0].Msg)
		}
		return fmt.Errorf("%s:%d: %v", b.File, b.Line, err)
	}
	return compile(b)
}

// compileLine matches the position of the compiler output of a block written as main.go.
var compileLine = regexp.MustCompile(`main\.go:(\d+):\d+: (.*)`)

// compile builds b in a temporary module with no requirements: a block imports only the standard library, as the guides
// promise. go build runs with the toolchain of the environment (rbcheck is a development tool, not the library).
func compile(b block) error {
	dir, err := os.MkdirTemp("", "rbcheck-")
	if err != nil {
		return fmt.Errorf("%s:%d: %w", b.File, b.Line, err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module rbcheck.example/block\n\ngo 1.26.0\n"), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(b.Src+"\n"), 0o644); err != nil {
		return err
	}
	cmd := exec.Command("go", "build", "-o", filepath.Join(dir, "out"), ".")
	cmd.Dir = dir
	cmd.Env = append(slices.Clone(os.Environ()), "GOWORK=off", "GOFLAGS=")
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Run(); err != nil {
		if m := compileLine.FindStringSubmatch(buf.String()); m != nil {
			n, _ := strconv.Atoi(m[1]) // the regexp admits digits only
			return fmt.Errorf("%s:%d: %s", b.File, b.Line+n, m[2])
		}
		return fmt.Errorf("%s:%d: %s", b.File, b.Line, strings.TrimSpace(buf.String()))
	}
	return nil
}

// codesOf returns the codes of the catalog in dir: the keys of pt-BR.json that are not messages and not subtypes (a subtype
// is written code/subtype).
func codesOf(dir string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "pt-BR.json"))
	if err != nil {
		return nil, err
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("pt-BR.json: %w", err)
	}
	var codes []string
	for k := range entries {
		if k != "messages" && !strings.Contains(k, "/") {
			codes = append(codes, k)
		}
	}
	slices.Sort(codes)
	return codes, nil
}

// printer writes the lines of a run. A failed write to the output is not a finding of the check, so it is ignored here, once.
type printer struct{ w io.Writer }

// printf writes one formatted line or part of a line.
func (p printer) printf(format string, args ...any) { _, _ = fmt.Fprintf(p.w, format, args...) }

// println writes the arguments and a line break.
func (p printer) println(args ...any) { _, _ = fmt.Fprintln(p.w, args...) }

// run checks the guides in runbookDir against the codes of catalogDir and writes each problem to out. It returns 0 when
// everything matches, and 1 otherwise (or 2 when the directories cannot be read).
func run(catalogDir, runbookDir string, out io.Writer) int {
	o := printer{out}
	codes, err := codesOf(catalogDir)
	if err != nil {
		o.printf("rbcheck: catálogo: %v\n", err)
		return 2
	}
	entries, err := os.ReadDir(runbookDir)
	if err != nil {
		o.printf("rbcheck: guias: %v\n", err)
		return 2
	}
	guides := map[string]bool{}
	for _, e := range entries {
		if n := e.Name(); strings.HasSuffix(n, ".md") && n != "README.md" {
			guides[n] = true
		}
	}
	problems := 0
	want := map[string]bool{}
	for _, c := range codes {
		name := slug(c) + ".md"
		want[name] = true
		if !guides[name] {
			o.printf("%s: guia ausente\n", c)
			problems++
		}
	}
	var orphans []string
	for name := range guides {
		if !want[name] {
			orphans = append(orphans, name)
		}
	}
	slices.Sort(orphans)
	for _, name := range orphans {
		o.printf("%s: sem código no catálogo\n", name)
		problems++
	}
	blocks := 0
	names := make([]string, 0, len(guides))
	for n := range guides {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, name := range names {
		src, err := os.ReadFile(filepath.Join(runbookDir, name))
		if err != nil {
			o.printf("%s: %v\n", name, err)
			problems++
			continue
		}
		for _, b := range extract(name, src) {
			blocks++
			if err := checkBlock(b); err != nil {
				o.println(err)
				problems++
			}
		}
	}
	if problems > 0 {
		o.printf("rbcheck: %d problema(s)\n", problems)
		return 1
	}
	o.printf("rbcheck: ok: %d códigos, %d guias, %d blocos de código\n", len(codes), len(names), blocks)
	return 0
}

// main runs rbcheck with the catalog and the guides of the repository by default (make rbcheck).
func main() {
	catalog := flag.String("catalog", "report/catalog", "directory of the catalog (pt-BR.json)")
	runbooks := flag.String("runbooks", "Arch/Runbooks/Backend", "directory of the diagnosis guides")
	flag.Parse()
	os.Exit(run(*catalog, *runbooks, os.Stdout))
}
