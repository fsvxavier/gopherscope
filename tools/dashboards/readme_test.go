// File readme_test.go checks the three READMEs of examples/dashboards (English, Portuguese and Spanish): they have the same sections and
// the same code blocks, byte for byte; the verifiable commands are the ones the live test runs (RFC-0017 T13 and T14), read from the
// repository; the first section warns that the stack is for local use only (RFC-0017 §7); and the ports named in Limits are the ones
// that compose.yaml publishes on 127.0.0.1.

package dashboards

import (
	"os"
	"path/filepath"
	"regexp"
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

// Patterns that read the live test's sources: the binaries that cmd/up runs, the endpoint that feed sends to, and the target of the Makefile.
var (
	liveBinRE    = regexp.MustCompile(`"\.\./\.\./bin/examples/([a-z-]+)"`)
	liveEndpRE   = regexp.MustCompile(`(?m)^const OTLPEndpoint = "([^"]+)"`)
	liveTargetRE = regexp.MustCompile(`(?m)^live-dashboards:`)
)

// liveSource holds the commands of the live test, read from the repository: commands are the ones a README may mark as verifiable,
// and required are the ones every README must mark.
type liveSource struct {
	commands []string
	required []string
}

// readText returns the content of one file of the repository, relative to this package, and fails the test when it cannot be read.
func readText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// readLiveSource derives the live commands from tests/live/dashboards/cmd/up/main.go (the binaries), feed/feed.go (the endpoint) and the
// Makefile (the live-dashboards target). Each source must yield its match, or the test fails; an empty match would pass vacuously.
func readLiveSource(t *testing.T) liveSource {
	t.Helper()
	up := readText(t, "../../tests/live/dashboards/cmd/up/main.go")
	feed := readText(t, "../../tests/live/dashboards/feed/feed.go")
	mk := readText(t, "../../Makefile")
	ep := liveEndpRE.FindStringSubmatch(feed)
	if ep == nil {
		t.Fatal("feed/feed.go: const OTLPEndpoint not found")
	}
	if !liveTargetRE.MatchString(mk) {
		t.Fatal("Makefile: target live-dashboards not found")
	}
	bins := liveBinRE.FindAllStringSubmatch(up, -1)
	if len(bins) == 0 {
		t.Fatal("cmd/up/main.go: no bin/examples binary found")
	}
	src := liveSource{commands: []string{"make live-dashboards"}}
	for _, m := range bins {
		src.commands = append(src.commands, "bin/examples/"+m[1]+" -otlp "+ep[1])
	}
	// The demonstration is the command a user runs (RFC-0017 T14; BE-F5-005 entry of §10.1 maps examples/otel -demo to otel-demo).
	src.required = []string{"make live-dashboards", "bin/examples/otel-demo -otlp " + ep[1]}
	for _, want := range src.required {
		if !slices.Contains(src.commands, want) {
			t.Fatalf("the live test does not run %q", want)
		}
	}
	return src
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
	t.Parallel()
	base := readText(t, filepath.Join(readmeDir, readmeVariants[0].file))
	wantSections := sectionCount(base)
	wantBlocks := fencedBlocks(base)
	for _, v := range readmeVariants {
		t.Run(v.file, func(t *testing.T) {
			t.Parallel()
			text := readText(t, filepath.Join(readmeDir, v.file))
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
// exampletest.ParseCommands) are the commands of the live test, read from its sources: every marked command is one the live test runs,
// and every required command is marked in each README (RFC-0017 T13 and T14).
func TestReadmeCommandsMatchLive(t *testing.T) {
	t.Parallel()
	src := readLiveSource(t)
	for _, v := range readmeVariants {
		t.Run(v.file, func(t *testing.T) {
			t.Parallel()
			cmds, err := exampletest.ParseCommands([]byte(readText(t, filepath.Join(readmeDir, v.file))))
			if err != nil {
				t.Fatal(err)
			}
			marked := map[string]bool{}
			for _, c := range cmds {
				script := strings.TrimSpace(c.Script)
				if !slices.Contains(src.commands, script) {
					t.Errorf("line %d: %q is not a command of the live test", c.Line, script)
				}
				marked[script] = true
			}
			for _, want := range src.required {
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
	t.Parallel()
	for _, v := range readmeVariants {
		t.Run(v.file, func(t *testing.T) {
			t.Parallel()
			if !strings.Contains(firstSection(readText(t, filepath.Join(readmeDir, v.file))), v.warning) {
				t.Errorf("the first section lacks the warning %q", v.warning)
			}
		})
	}
}

// loopbackPortRE matches the host port of a port that compose.yaml publishes on 127.0.0.1.
var loopbackPortRE = regexp.MustCompile(`"127\.0\.0\.1:(\d+):\d+`)

// fourDigitRE matches a four-digit port number in a sentence of a README.
var fourDigitRE = regexp.MustCompile(`\b\d{4}\b`)

// limitsPorts returns the port numbers named in the first bullet of the last section of a README, which is Limits in all three.
func limitsPorts(text string) []string {
	last := text[strings.LastIndex(text, "\n## ")+1:]
	for _, l := range strings.Split(last, "\n") {
		if strings.HasPrefix(l, "- ") {
			return fourDigitRE.FindAllString(l, -1)
		}
	}
	return nil
}

// TestReadmePortsMatchCompose checks that the fixed ports named in the Limits section of each README are the host ports that
// compose.yaml publishes, so that a port changed in one file and not in the other fails the test.
func TestReadmePortsMatchCompose(t *testing.T) {
	t.Parallel()
	var want []string
	for _, m := range loopbackPortRE.FindAllStringSubmatch(readText(t, composeFile), -1) {
		want = append(want, m[1])
	}
	if len(want) == 0 {
		t.Fatal("compose.yaml: no port published on 127.0.0.1")
	}
	slices.Sort(want)
	for _, v := range readmeVariants {
		t.Run(v.file, func(t *testing.T) {
			t.Parallel()
			got := limitsPorts(readText(t, filepath.Join(readmeDir, v.file)))
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("ports %v in Limits, want %v as published in compose.yaml", got, want)
			}
		})
	}
}
