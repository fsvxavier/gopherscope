// File readme_test.go checks the README parser of exampletest: the verifiable blocks are read, and a malformed marker is an error.

package exampletest

import (
	"strings"
	"testing"
)

// TestParseCommandsReadsBlocks proves that each marker and its ```sh block become one Command with its line and regex.
func TestParseCommandsReadsBlocks(t *testing.T) {
	src := "# x\n\n<!-- verify expect=\"cpu\\.hot_path\" -->\n```sh\n./x\n```\n"
	cmds, err := ParseCommands([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) != 1 || cmds[0].Script != "./x" || cmds[0].Line != 3 || !cmds[0].Expect.MatchString("cpu.hot_path") {
		t.Fatalf("ParseCommands = %+v", cmds)
	}
}

// TestParseCommandsRejectsBrokenInput covers the failures: a marker without its block, a block not closed, a bad regex, and a marker
// without its closing text.
func TestParseCommandsRejectsBrokenInput(t *testing.T) {
	cases := map[string]string{
		"no block":    "<!-- verify expect=\"x\" -->\ntext\n",
		"not closed":  "<!-- verify expect=\"x\" -->\n```sh\n./x\n",
		"bad regex":   "<!-- verify expect=\"(\" -->\n```sh\n./x\n```\n",
		"no close":    "<!-- verify expect=\"x\"\n```sh\n./x\n```\n",
		"marker last": "<!-- verify expect=\"x\" -->\n",
	}
	for name, src := range cases {
		if _, err := ParseCommands([]byte(src)); err == nil {
			t.Errorf("%s: ParseCommands accepted %q", name, src)
		}
	}
}

// TestParseCommandsEmpty proves that a README with no marker gives no commands and no error.
func TestParseCommandsEmpty(t *testing.T) {
	cmds, err := ParseCommands([]byte(strings.Repeat("text\n", 3)))
	if err != nil || len(cmds) != 0 {
		t.Fatalf("got %v, %v", cmds, err)
	}
}

// TestParseCommandsReadsReject proves that a reject attribute becomes the Reject regex of its block, and that a marker with a reject but
// no expect is an error (RFC-0016 §10.1).
func TestParseCommandsReadsReject(t *testing.T) {
	src := "<!-- verify expect=\"(?s).*\" reject=\"mem\\.read_all\" -->\n```sh\n./x -fixed\n```\n"
	cmds, err := ParseCommands([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) != 1 || cmds[0].Reject == nil || !cmds[0].Reject.MatchString("mem.read_all") || cmds[0].Reject.MatchString("ok") {
		t.Fatalf("ParseCommands = %+v", cmds)
	}
	if _, err := ParseCommands([]byte("<!-- verify reject=\"x\" -->\n```sh\n./x\n```\n")); err == nil {
		t.Fatal("ParseCommands accepted a marker without expect")
	}
}
