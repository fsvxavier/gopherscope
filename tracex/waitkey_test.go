// File waitkey_test.go holds the tests of the key that the wait tables use (BE-F5-015): the bytes that appendWaitKey writes are the
// bytes that fmt wrote before, a scratch buffer or a scratch frame of the accumulator is never kept by a table, and the key of a wait
// is the same key for its block and for its wake-up.

package tracex

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"strings"
	"testing"

	exptrace "golang.org/x/exp/trace"
)

// refWaitKey is the key of a wait as it was built before BE-F5-015: the reason, then for each frame a zero byte, the function, a zero
// byte, the file, and the line after a colon, all written with fmt. appendWaitKey must reproduce it byte for byte.
func refWaitKey(reason string, stack []Frame) string {
	var b strings.Builder
	b.WriteString(reason)
	for _, f := range stack {
		b.WriteByte(0)
		b.WriteString(f.Function)
		b.WriteByte(0)
		b.WriteString(f.File)
		fmt.Fprintf(&b, ":%d", f.Line)
	}
	return b.String()
}

// refTransition is a state transition of a recorded trace: its reason and its stack, copied as the accumulator copies them.
type refTransition struct {
	reason string
	frames []Frame
}

// recordedTraces lists the recorded traces of the tests of the wait keys: the Go 1.26 and 1.27 fixtures of tracex that are not damaged
// and the recorded traces of detector/rt for the same versions, as TestSummaryGolden lists them.
func recordedTraces(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, ver := range []string{"go1.26", "go1.27"} {
		out = append(out, filepath.Join("testdata", ver, "hotpath.trace"), filepath.Join("testdata", ver, "mutex-hot.trace"))
		recs, err := filepath.Glob(filepath.Join("..", "detector", "rt", "testdata", "recorded", ver, "*.trace"))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, recs...)
	}
	return out
}

// readTransitions returns the state transitions of the trace at path, each with its reason and its stack copied out with copyFrames.
func readTransitions(t *testing.T, path string) []refTransition {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := exptrace.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("NewReader(%s): %v", path, err)
	}
	var out []refTransition
	for {
		ev, err := tr.ReadEvent()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatalf("ReadEvent(%s): %v", path, err)
		}
		if ev.Kind() == exptrace.EventStateTransition {
			st := ev.StateTransition()
			out = append(out, refTransition{st.Reason, copyFrames(st.Stack)})
		}
	}
}

// TestAppendWaitKeyMatchesReference: for every distinct stack of every recorded trace, and for the lines 0, 1, 9, 10, 65535 and -1 in
// place of each frame's line, appendWaitKey(nil, reason, frames) equals the key that refWaitKey builds. An append to a non-empty prefix
// keeps the prefix and writes the same key after it, so a reused buffer gives the same bytes as a new one.
func TestAppendWaitKeyMatchesReference(t *testing.T) {
	t.Parallel()
	lines := []int{0, 1, 9, 10, 65535, -1}
	for _, path := range recordedTraces(t) {
		seen := map[string]bool{}
		for _, tx := range readTransitions(t, path) {
			if seen[refWaitKey(tx.reason, tx.frames)] {
				continue
			}
			seen[refWaitKey(tx.reason, tx.frames)] = true
			check := func(frames []Frame) {
				want := refWaitKey(tx.reason, frames)
				if got := appendWaitKey(nil, tx.reason, frames); !bytes.Equal(got, []byte(want)) {
					t.Fatalf("%s: appendWaitKey(%q, %d frames) = %q; want %q", path, tx.reason, len(frames), got, want)
				}
				if got := appendWaitKey([]byte("prefix"), tx.reason, frames); string(got) != "prefix"+want {
					t.Fatalf("%s: appendWaitKey after a prefix = %q; want %q", path, got, "prefix"+want)
				}
			}
			check(tx.frames)
			for _, line := range lines {
				mod := slices.Clone(tx.frames)
				for i := range mod {
					mod[i].Line = line
				}
				check(mod)
			}
		}
	}
}
