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
	"strconv"
	"strings"
	"testing"
	"time"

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

// distinctTransitions returns the state transitions of the trace at path whose reason and stack are new, in order of appearance: one per
// distinct stack, with its reason and its stack copied out with copyFrames. The repeated transitions are dropped while the trace is
// read, so their stacks are never copied.
func distinctTransitions(t *testing.T, path string) []refTransition {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := exptrace.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("NewReader(%s): %v", path, err)
	}
	seen := map[string]bool{}
	var out []refTransition
	var scratch []Frame
	var key []byte
	for {
		ev, err := tr.ReadEvent()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatalf("ReadEvent(%s): %v", path, err)
		}
		if ev.Kind() != exptrace.EventStateTransition {
			continue
		}
		st := ev.StateTransition()
		scratch = fillFrames(scratch[:0], st.Stack)
		key = appendDedupKey(key[:0], st.Reason, scratch)
		if seen[string(key)] {
			continue
		}
		seen[string(key)] = true
		out = append(out, refTransition{st.Reason, slices.Clone(scratch)})
	}
}

// appendDedupKey appends to dst an encoding of the reason and the frames of a transition that is injective: each text is written with
// its length, and each line ends with a semicolon, so two different stacks never share a key. It only decides which repeated stacks
// distinctTransitions skips; the bytes that are checked are the ones refWaitKey builds, and fmt is not needed on the hot path.
func appendDedupKey(dst []byte, reason string, frames []Frame) []byte {
	dst = appendLenText(dst, reason)
	for _, f := range frames {
		dst = appendLenText(dst, f.Function)
		dst = appendLenText(dst, f.File)
		dst = strconv.AppendInt(dst, int64(f.Line), 10)
		dst = append(dst, ';')
	}
	return dst
}

// appendLenText appends s preceded by its length and a colon.
func appendLenText(dst []byte, s string) []byte {
	dst = strconv.AppendInt(dst, int64(len(s)), 10)
	dst = append(dst, ':')
	return append(dst, s...)
}

// TestAppendDedupKeyInjective: stacks that differ only where a separator could hide the difference (the length of a text, where the
// function ends and the file begins, the digits of a line) never share a dedup key, so distinctTransitions never skips a stack that
// TestAppendWaitKeyMatchesReference should check.
func TestAppendDedupKeyInjective(t *testing.T) {
	t.Parallel()
	type tc struct {
		reason string
		frames []Frame
	}
	cases := []tc{
		{"", nil},
		{"a", nil},
		{"a", []Frame{{"", "", 0}}},
		{"a", []Frame{{"b", "", 0}}},
		{"a", []Frame{{"", "b", 0}}},
		{"ab", nil},
		{"a", []Frame{{"b", "c", 1}}},
		{"a", []Frame{{"b", "c", 11}}},
		{"a", []Frame{{"b", "c", 1}, {"", "", 1}}},
		{"a", []Frame{{"b", "c1;", 1}}},
		{"a", []Frame{{"b", "c", 1}, {"b", "c", 1}}},
		{"a", []Frame{{"b2:c", "", 1}}},
		{"a", []Frame{{"b", "2:c", 1}}},
		{"a", []Frame{{"b", "c", -1}}},
		{"a", []Frame{{"b", "c", 1}, {"d", "e", 2}}},
		{"a", []Frame{{"b", "c", 12}, {"d", "e", 2}}},
	}
	seen := map[string]int{}
	for i, c := range cases {
		k := string(appendDedupKey(nil, c.reason, c.frames))
		if j, ok := seen[k]; ok {
			t.Errorf("cases %d and %d share the dedup key %q", j, i, k)
		}
		seen[k] = i
	}
}

// TestAppendWaitKeyMatchesReference: for every distinct stack of every recorded trace, and for the lines 0, 1, 9, 10, 65535 and -1 in
// place of each frame's line, appendWaitKey(nil, reason, frames) equals the key that refWaitKey builds. An append to a non-empty prefix
// keeps the prefix and writes the same key after it, so a reused buffer gives the same bytes as a new one.
func TestAppendWaitKeyMatchesReference(t *testing.T) {
	t.Parallel()
	lines := []int{0, 1, 9, 10, 65535, -1}
	// One subtest per trace: the traces are read and checked in parallel, and each one keeps its own failures.
	for _, path := range recordedTraces(t) {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			for _, tx := range distinctTransitions(t, path) {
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
		})
	}
}

// TestScratchNoAliasing: the blocks and the wake-up of goroutines with different stacks go through the same accumulator. The Wait.Stack
// and the key of a block that is still open, the stack and the key of a goroutine that is runnable, and the entry in waits are the same
// after every later insertion as they were when they were taken: a table never keeps the scratch frames or the scratch buffer, so the
// next event cannot change them.
func TestScratchNoAliasing(t *testing.T) {
	t.Parallel()
	const reason = "sync.Mutex.Lock"
	var a accumulator
	feed(&a, []gEvt{
		{1, exptrace.GoRunning, exptrace.GoWaiting, 0, reason, []string{"main.a", "main.b"}},
		{2, exptrace.GoNotExist, exptrace.GoRunnable, 0, "", []string{"main.z", "main.y"}},
		{2, exptrace.GoRunnable, exptrace.GoRunning, 5, "", nil},
	})
	firstStack := slices.Clone(a.open[1].w.Stack)
	firstKey := refWaitKey(reason, firstStack)
	if a.open[1].w.key != firstKey {
		t.Fatalf("open key %q; want %q", a.open[1].w.key, firstKey)
	}
	// Second insertion while goroutine 1 is still blocked.
	feed(&a, []gEvt{{2, exptrace.GoRunning, exptrace.GoWaiting, 6, "chan receive", []string{"main.c"}}})
	if got := a.open[1].w; !slices.Equal(got.Stack, firstStack) || got.key != firstKey {
		t.Errorf("open wait changed after a second insertion: stack %v key %q; want %v key %q", got.Stack, got.key, firstStack, firstKey)
	}
	// Goroutine 1 wakes up: its ready stack is the block's, and its key is the block's key.
	feed(&a, []gEvt{{1, exptrace.GoWaiting, exptrace.GoRunnable, 10, "", nil}})
	ready := a.runnableFrom[1]
	if !slices.Equal(ready.stack, firstStack) || ready.key != firstKey {
		t.Fatalf("ready stack %v key %q; want the block's stack %v key %q", ready.stack, ready.key, firstStack, firstKey)
	}
	// Third insertion, with stacks of their own, after the ready stack was taken.
	feed(&a, []gEvt{
		{3, exptrace.GoRunning, exptrace.GoWaiting, 20, "net poll", []string{"main.x", "main.y", "main.w"}},
		{4, exptrace.GoRunning, exptrace.GoWaiting, 21, "select", []string{"main.v"}},
	})
	if got := a.runnableFrom[1]; !slices.Equal(got.stack, firstStack) || got.key != firstKey {
		t.Errorf("ready stack changed: stack %v key %q; want %v key %q", got.stack, got.key, firstStack, firstKey)
	}
	if got := a.waits[firstKey]; got == nil || !slices.Equal(got.Stack, firstStack) || got.Count != 1 {
		t.Errorf("waits[%q] = %+v; want the first wait with stack %v and one block", firstKey, got, firstStack)
	}
}

// TestReadyKeyReused: one block, its wake-up and the run after it add to the runnable table in the entry that the same reason and stack
// have always had (the key of refWaitKey), and a runnable wait with no stack counts only in RunnableWait.
func TestReadyKeyReused(t *testing.T) {
	t.Parallel()
	const reason = "sync.Mutex.Lock"
	stack := []Frame{{Function: "main.a", File: "f.go", Line: 1}, {Function: "main.b", File: "f.go", Line: 2}}
	key := refWaitKey(reason, stack)
	var a accumulator
	feed(&a, []gEvt{
		{1, exptrace.GoRunning, exptrace.GoWaiting, 0, reason, []string{"main.a", "main.b"}},
		{1, exptrace.GoWaiting, exptrace.GoRunnable, exptrace.Time(10 * time.Millisecond), "", nil},
		{1, exptrace.GoRunnable, exptrace.GoRunning, exptrace.Time(15 * time.Millisecond), "", nil},
		{1, exptrace.GoRunning, exptrace.GoWaiting, exptrace.Time(20 * time.Millisecond), reason, []string{"main.a", "main.b"}},
		{1, exptrace.GoWaiting, exptrace.GoRunnable, exptrace.Time(30 * time.Millisecond), "", nil},
		{1, exptrace.GoRunnable, exptrace.GoRunning, exptrace.Time(33 * time.Millisecond), "", nil},
		{2, exptrace.GoNotExist, exptrace.GoRunnable, exptrace.Time(40 * time.Millisecond), "", nil},
		{2, exptrace.GoRunnable, exptrace.GoRunning, exptrace.Time(41 * time.Millisecond), "", nil},
	})
	if len(a.runWaits) != 1 {
		t.Fatalf("len(runWaits) = %d; want 1 entry for the one reason and stack", len(a.runWaits))
	}
	w, ok := a.runWaits[key]
	if !ok {
		t.Fatalf("runWaits has no entry for the key %q of refWaitKey", key)
	}
	if w.Total != 8*time.Millisecond || w.Count != 2 || w.Reason != reason {
		t.Errorf("runWaits entry = {%q, %v, %d}; want {%q, 8ms, 2}", w.Reason, w.Total, w.Count, reason)
	}
	if a.waits[key] == nil || a.waits[key].Total != 20*time.Millisecond || a.waits[key].Count != 2 {
		t.Errorf("waits entry = %+v; want Total 20ms and Count 2 under the same key", a.waits[key])
	}
	if s := a.summary(); s.RunnableWait.N != 3 {
		t.Errorf("RunnableWait.N = %d; want 3, the two waits with a stack and the one without", s.RunnableWait.N)
	}
	if len(a.runWaits) != 1 {
		t.Errorf("len(runWaits) = %d after the wait with no stack; want 1", len(a.runWaits))
	}
}
