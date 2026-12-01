// File readme_test.go checks the three READMEs of examples/dashboards (English, Portuguese and Spanish): they have the same sections and
// the same code blocks, byte for byte; the verifiable commands are the ones the live test runs (RFC-0017 T13 and T14); and the first
// section warns that the stack is for local use only (RFC-0017 §7).

package dashboards

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// readmeDir is the folder of the READMEs, relative to this package: go test runs in tools/dashboards.
const readmeDir = "../../examples/dashboards"

// readmeVariants are the three READMEs, with the words that the warning of local use carries in each language (RFC-0017 §7).
var readmeVariants = []struct {
	file    string
	warning string
}{
	{"README.md", "Local use only"},
	{"README.pt-BR.md", "Uso somente local"},
	{"README.es-ES.md", "Solo uso local"},
}

// liveCommands are the verifiable commands of the READMEs, which are the ones the live test runs (RFC-0017 T13 and T14). They are copied
// from branch feat/BE-F5-008, not merged yet: tests/live/dashboards/cmd/up/main.go:65 and :84 run bin/examples/otel and
// bin/examples/otel-demo with -otlp, and tests/live/dashboards/feed/feed.go:38 sets OTLPEndpoint to 127.0.0.1:4318. After the merge of
// BE-F5-008, read the list from that source instead of copying it.
var liveCommands = []string{
	"bin/examples/otel -otlp 127.0.0.1:4318",
	"bin/examples/otel-demo -otlp 127.0.0.1:4318",
}

// readREADME returns the content of one README and fails the test when it cannot be read.
func readREADME(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(readmeDir, file))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// sectionCount counts the level-2 headings ("## ") of a README.
func sectionCount(text string) int {
	n := 0
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, "## ") {
			n++
		}
	}
	return n
}

// firstSection returns the text from the first level-2 heading up to the second one, or to the end when there is only one.
func firstSection(text string) string {
	lines := strings.Split(text, "\n")
	start := -1
	for i, l := range lines {
		if !strings.HasPrefix(l, "## ") {
			continue
		}
		if start < 0 {
			start = i
			continue
		}
		return strings.Join(lines[start:i], "\n")
	}
	if start < 0 {
		return ""
	}
	return strings.Join(lines[start:], "\n")
}

// fencedBlocks returns each fenced code block of text in order, fences included, so that one differing byte is a difference.
func fencedBlocks(text string) []string {
	var out, cur []string
	open := false
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			cur = append(cur, l)
			if open {
				out = append(out, strings.Join(cur, "\n"))
				cur = nil
			}
			open = !open
			continue
		}
		if open {
			cur = append(cur, l)
		}
	}
	return out
}

// TestReadmeParity checks that the three READMEs have the same number of sections and the same code blocks, byte for byte and in the
// same order, so that a command differs in no language (RFC-0017 §5 R4).
func TestReadmeParity(t *testing.T) {
	base := readREADME(t, readmeVariants[0].file)
	wantSections := sectionCount(base)
	wantBlocks := fencedBlocks(base)
	for _, v := range readmeVariants {
		t.Run(v.file, func(t *testing.T) {
			text := readREADME(t, v.file)
			if got := sectionCount(text); got != wantSections {
				t.Errorf("%d sections, want %d as in README.md", got, wantSections)
			}
			got := fencedBlocks(text)
			if len(got) != len(wantBlocks) {
				t.Fatalf("%d code blocks, want %d as in README.md", len(got), len(wantBlocks))
			}
			for i := range got {
				if got[i] != wantBlocks[i] {
					t.Errorf("code block %d differs from README.md:\n%s\n--- README.md:\n%s", i+1, got[i], wantBlocks[i])
				}
			}
		})
	}
}

// TestReadmeCommandsMatchLive checks both ways that the verifiable blocks (marked with `<!-- verify ... -->`, read by
// exampletest.ParseCommands) are the commands of the live test: every marked command is in liveCommands, and every command of
// liveCommands is marked in each README (RFC-0017 T13 and T14).
func TestReadmeCommandsMatchLive(t *testing.T) {
	for _, v := range readmeVariants {
		t.Run(v.file, func(t *testing.T) {
			cmds, err := exampletest.ParseCommands([]byte(readREADME(t, v.file)))
			if err != nil {
				t.Fatal(err)
			}
			marked := map[string]bool{}
			for _, c := range cmds {
				script := strings.TrimSpace(c.Script)
				if !slices.Contains(liveCommands, script) {
					t.Errorf("line %d: %q is not a command of the live test", c.Line, script)
				}
				marked[script] = true
			}
			for _, want := range liveCommands {
				if !marked[want] {
					t.Errorf("no verifiable block runs %q", want)
				}
			}
		})
	}
}

// TestReadmeLocalWarning checks that the first section of each README warns that the stack is for local use only: the ports are bound
// to 127.0.0.1 and there is no credential (RFC-0017 §7).
func TestReadmeLocalWarning(t *testing.T) {
	for _, v := range readmeVariants {
		t.Run(v.file, func(t *testing.T) {
			if !strings.Contains(firstSection(readREADME(t, v.file)), v.warning) {
				t.Errorf("the first section lacks the warning %q", v.warning)
			}
		})
	}
}
