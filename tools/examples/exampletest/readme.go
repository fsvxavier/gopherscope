// File readme.go reads the verifiable command blocks of an example README and runs them (RFC-0016 §5 R6, §9 T4).

package exampletest

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// RecordEnv is the environment variable that makes RunReadme write output/commands.txt, the real output of each command (RFC-0016 §5 R5).
// make examples-record sets it; a plain go test does not write anything.
const RecordEnv = "GS_EXAMPLE_RECORD"

// marker opens a verifiable block: the line before a ```sh block, with the regex of the output it must print in expect, and the
// optional regex it must not print in reject (RFC-0016 §5 R6, §10.1).
const marker = "<!-- verify "

// attrRE reads the attributes of a marker: name="value".
var attrRE = regexp.MustCompile(`(expect|reject)="([^"]*)"`)

// Command is one verifiable block of a README: the script, the regex its output must match, the optional regex it must not match, and
// the line where the block starts.
type Command struct {
	Line   int
	Script string
	Expect *regexp.Regexp
	Reject *regexp.Regexp
}

// ParseCommands returns the verifiable blocks of readme, in order. A marker that is not followed by a ```sh block, or a regex that does
// not compile, is an error: the README would otherwise verify nothing.
func ParseCommands(readme []byte) ([]Command, error) {
	var out []Command
	var pending, pendingReject *regexp.Regexp
	var pendingLine int
	var inBlock bool
	var script []string
	sc := bufio.NewScanner(bytes.NewReader(readme))
	line := 0
	for sc.Scan() {
		line++
		text := sc.Text()
		switch {
		case inBlock:
			if strings.TrimSpace(text) == "```" {
				out = append(out, Command{Line: pendingLine, Script: strings.Join(script, "\n"), Expect: pending, Reject: pendingReject})
				pending, pendingReject, inBlock, script = nil, nil, false, nil
			} else {
				script = append(script, text)
			}
		case strings.HasPrefix(strings.TrimSpace(text), marker):
			expect, reject, err := markerRegexes(strings.TrimSpace(text))
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", line, err)
			}
			pending, pendingReject, pendingLine = expect, reject, line
		case pending != nil && strings.TrimSpace(text) == "```sh":
			inBlock = true
		case pending != nil && strings.TrimSpace(text) != "":
			return nil, fmt.Errorf("line %d: marker of line %d is not followed by a ```sh block", line, pendingLine)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("exampletest: scan readme: %w", err)
	}
	if inBlock || pending != nil {
		return nil, fmt.Errorf("exampletest: block of line %d is not closed", pendingLine)
	}
	return out, nil
}

// markerRegexes returns the compiled expect and reject attributes of a marker line `<!-- verify expect="..." [reject="..."] -->`.
// expect is required; reject is nil when absent. A regex that does not compile, or a marker without expect, is an error.
func markerRegexes(line string) (*regexp.Regexp, *regexp.Regexp, error) {
	if !strings.HasSuffix(line, "-->") {
		return nil, nil, fmt.Errorf("marker %q without the closing -->", line)
	}
	var expect, reject *regexp.Regexp
	for _, m := range attrRE.FindAllStringSubmatch(line, -1) {
		re, err := regexp.Compile(m[2])
		if err != nil {
			return nil, nil, fmt.Errorf("%s regex %q: %w", m[1], m[2], err)
		}
		if m[1] == "expect" {
			expect = re
		} else {
			reject = re
		}
	}
	if expect == nil {
		return nil, nil, fmt.Errorf("marker %q without expect", line)
	}
	return expect, reject, nil
}

// RunReadme runs the verifiable blocks of the README of the example in the current directory (go test runs there). It builds the example
// once, only when a block runs it, replaces ./<name> in each block by the binary, runs the block with sh -e in the example directory, and
// fails when a block exits with an error or its output does not match the regex. With RecordEnv set, it also writes output/commands.txt with the real output.
func RunReadme(t *testing.T) {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("RunReadme: %v", err)
	}
	name := filepath.Base(dir)
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		t.Fatalf("RunReadme: %v", err)
	}
	cmds, err := ParseCommands(readme)
	if err != nil {
		t.Fatalf("RunReadme: %v", err)
	}
	if len(cmds) == 0 {
		t.Fatalf("RunReadme: README without verifiable blocks")
	}
	bin := filepath.Join(t.TempDir(), name)
	// The build is skipped when no block runs the binary: a README that only reads output/ does not pay for linking the example.
	if slices.ContainsFunc(cmds, func(c Command) bool { return strings.Contains(c.Script, "./"+name) }) {
		if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
			t.Fatalf("RunReadme: go build: %v\n%s", err, out)
		}
	}
	var rec bytes.Buffer
	for _, c := range cmds {
		script := strings.ReplaceAll(c.Script, "./"+name, bin)
		cmd := exec.Command("sh", "-e", "-c", script)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("README line %d: %q exited with error: %v\n%s", c.Line, c.Script, err, out)
		}
		if !c.Expect.Match(out) {
			t.Fatalf("README line %d: output of %q does not match %q:\n%s", c.Line, c.Script, c.Expect, out)
		}
		if c.Reject != nil && c.Reject.Match(out) {
			t.Fatalf("README line %d: output of %q matches the forbidden %q:\n%s", c.Line, c.Script, c.Reject, out)
		}
		fmt.Fprintf(&rec, "$ %s\n%s\n", c.Script, out)
	}
	CheckRecorded(t, dir)
	if os.Getenv(RecordEnv) != "" {
		if err := os.MkdirAll(filepath.Join(dir, "output"), 0o755); err != nil {
			t.Fatalf("RunReadme: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, "output", "commands.txt"), rec.Bytes(), 0o644); err != nil {
			t.Fatalf("RunReadme: %v", err)
		}
	}
}
