// File stuck_test.go checks the conc.deadlock rule on synthetic goroutine dumps (RFC-0006 §5 R3, §9 T4; PRJ-08 §3, first layer). Each
// case states its goroutines by hand, as blocks of identical goroutines in the debug=2 form.

package conc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// blk is a block of identical goroutines in a synthetic dump: n goroutines in state, each waiting minutes minutes (0 writes no
// minutes, as the runtime does before a GC has scanned the goroutine), with the frames of stack, leaf first.
type blk struct {
	n       int
	state   string
	minutes int
	stack   string
}

// appAt is a frame of the application, in function fn of package q, at line, in the debug=2 form.
func appAt(fn string, line int) string {
	return fmt.Sprintf("%s/q.%s(0x1)\n\t/src/%s/q/q.go:%d +0x1\n", testModule, fn, testModule, line)
}

// runtimeStack is a stack that only the runtime has: the goroutine belongs to no application code.
const runtimeStack = "runtime.gopark(0x1)\n\t/usr/local/go/src/runtime/proc.go:400 +0x1\n"

// ownStack is a stack with a frame of the gopherscope library, which R3 does not count (RFC-0006 §5 R3).
const ownStack = "github.com/fsvxavier/gopherscope/analysis.run(0x1)\n\t/src/github.com/fsvxavier/gopherscope/analysis/a.go:9 +0x1\n"

// dumpText writes the blocks as a goroutine dump: one header and one stack per goroutine, numbered in order.
func dumpText(blocks ...blk) []byte {
	var b strings.Builder
	id := 1
	for _, k := range blocks {
		st := k.state
		if k.minutes > 0 {
			st = fmt.Sprintf("%s, %d minutes", k.state, k.minutes)
		}
		for i := 0; i < k.n; i++ {
			fmt.Fprintf(&b, "goroutine %d [%s]:\n%s\n", id, st, k.stack)
			id++
		}
	}
	return []byte(b.String())
}

// dumpBundle is the bundle of a dump: a goroutine profile with no samples and the dump as its text, as the collector gives it.
func dumpBundle(t *testing.T, text []byte) *analysis.Bundle {
	t.Helper()
	in := gor(0)
	in.Text = text
	return load(t, in)
}

// stuckDetect runs the rule on the dump text with the defaults and fails the test on an error.
func stuckDetect(t *testing.T, text []byte) []report.Finding {
	t.Helper()
	fs, err := stuck.Detect(context.Background(), dumpBundle(t, text), detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	return fs
}

// parseDump reads the dump text of a block list, for the tests that call stuckGroups directly.
func parseDump(t *testing.T, text []byte) *analysis.GoroutineDump {
	t.Helper()
	d, err := analysis.ParseGoroutineDump(text)
	if err != nil {
		t.Fatalf("ParseGoroutineDump: %v", err)
	}
	return d
}

// TestStuckFires is R3: 60 of 100 application goroutines wait for a mutex for 2 minutes, a fraction of 0,60 above 0,50, so the rule
// fires with high severity and medium confidence.
func TestStuckFires(t *testing.T) {
	fs := stuckDetect(t, dumpText(
		blk{60, "sync.Mutex.Lock", 2, appAt("lock", 12)},
		blk{40, "running", 0, appAt("work", 30)},
	))
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1: %+v", len(fs), fs)
	}
	f := fs[0]
	if f.Code != "conc.deadlock" || f.Severity != report.SeverityHigh || f.Confidence != report.ConfidenceMedium {
		t.Errorf("code, severity, confidence = %s, %s, %s; want conc.deadlock, high, medium", f.Code, f.Severity, f.Confidence)
	}
	if got := evidence(t, f, "stuck_fraction").Value; got != 0.6 {
		t.Errorf("stuck_fraction = %v, want 0.6", got)
	}
}

// TestStuckCritical is the limit of the severity: a fraction above 0,90 is critical.
func TestStuckCritical(t *testing.T) {
	fs := stuckDetect(t, dumpText(
		blk{95, "sync.Mutex.Lock", 2, appAt("lock", 12)},
		blk{5, "running", 0, appAt("work", 30)},
	))
	if len(fs) != 1 || fs[0].Severity != report.SeverityCritical {
		t.Fatalf("got %+v, want one critical finding", fs)
	}
}

// TestStuckNotFires: a stuck state with no known wait does not count, and a stuck fraction of 0,40 is below the limit.
func TestStuckNotFires(t *testing.T) {
	if fs := stuckDetect(t, dumpText(
		blk{60, "sync.Mutex.Lock", 0, appAt("lock", 12)},
		blk{40, "running", 0, appAt("work", 30)},
	)); len(fs) != 0 {
		t.Errorf("unknown waits gave %+v, want none", fs)
	}
	if fs := stuckDetect(t, dumpText(
		blk{40, "sync.Mutex.Lock", 2, appAt("lock", 12)},
		blk{60, "running", 0, appAt("work", 30)},
	)); len(fs) != 0 {
		t.Errorf("fraction 0,40 gave %+v, want none", fs)
	}
}

// TestStuckExact is the limit of R3: a fraction of exactly 0,50 does not fire, and a single group of exactly 100 does not fire while
// one of 101 does, even with a low fraction (stuck_group_count).
func TestStuckExact(t *testing.T) {
	if fs := stuckDetect(t, dumpText(
		blk{50, "sync.Mutex.Lock", 2, appAt("lock", 12)},
		blk{50, "running", 0, appAt("work", 30)},
	)); len(fs) != 0 {
		t.Errorf("fraction 0,50 gave %+v, want none", fs)
	}
	if fs := stuckDetect(t, dumpText(
		blk{100, "sync.Mutex.Lock", 2, appAt("lock", 12)},
		blk{1000, "running", 0, appAt("work", 30)},
	)); len(fs) != 0 {
		t.Errorf("group of 100 gave %+v, want none", fs)
	}
	if fs := stuckDetect(t, dumpText(
		blk{101, "sync.Mutex.Lock", 2, appAt("lock", 12)},
		blk{1000, "running", 0, appAt("work", 30)},
	)); len(fs) != 1 {
		t.Errorf("group of 101 gave %+v, want one finding", fs)
	}
}

// TestGCFlagsIgnored: once the GC has looked at a goroutine, the runtime adds a flag to its state (leaked, scan). The flag says nothing about
// the wait, so a leaked mutex wait counts as a mutex wait.
func TestGCFlagsIgnored(t *testing.T) {
	fs := stuckDetect(t, dumpText(
		blk{60, "sync.Mutex.Lock (leaked)", 2, appAt("lock", 12)},
		blk{40, "running", 0, appAt("work", 30)},
	))
	if len(fs) != 1 {
		t.Fatalf("leaked waits gave %+v, want one finding", fs)
	}
	if got := waitState("sync.Mutex.Lock (scan) (leaked)"); got != "sync.Mutex.Lock" {
		t.Errorf("waitState = %q, want sync.Mutex.Lock", got)
	}
}

// TestGCFlagsOneGroup: goroutines on one stack that the GC has flagged and ones it has not are one group, so that the count against
// stuck_group_count is not split by the flag (RFC-0006 §10.1, BE-F1-012).
func TestGCFlagsOneGroup(t *testing.T) {
	d := parseDump(t, dumpText(
		blk{60, "sync.Mutex.Lock (leaked)", 2, appAt("lock", 12)},
		blk{50, "sync.Mutex.Lock", 2, appAt("lock", 12)},
	))
	groups, _ := stuckGroups(d, 1)
	if len(groups) != 1 || groups[0].Count != 110 || groups[0].State != "sync.Mutex.Lock" {
		t.Errorf("groups = %+v, want one group of 110 in sync.Mutex.Lock", groups)
	}
}

// TestIdleServer: workers parked on a receive with no known wait are an idle server, not a stuck one (RFC-0006 §5 R3).
func TestIdleServer(t *testing.T) {
	if fs := stuckDetect(t, dumpText(
		blk{80, "chan receive", 0, appAt("loop", 8)},
		blk{20, "running", 0, appAt("work", 30)},
	)); len(fs) != 0 {
		t.Errorf("idle server gave %+v, want none", fs)
	}
}

// TestIOWaitExcluded: a goroutine in the network poller is excluded from R3, even with a long wait.
func TestIOWaitExcluded(t *testing.T) {
	if fs := stuckDetect(t, dumpText(
		blk{90, "IO wait", 5, appAt("read", 14)},
		blk{10, "running", 0, appAt("work", 30)},
	)); len(fs) != 0 {
		t.Errorf("IO wait gave %+v, want none", fs)
	}
}

// TestDenominator: the goroutines of the runtime and of the gopherscope library are left out of the count of the fraction.
func TestDenominator(t *testing.T) {
	d := parseDump(t, dumpText(
		blk{50, "sync.Mutex.Lock", 2, appAt("lock", 12)},
		blk{100, "sync.Mutex.Lock", 2, runtimeStack},
		blk{100, "chan receive", 0, ownStack},
	))
	_, f := stuckGroups(d, 1)
	if f != 1 {
		t.Errorf("fraction = %v, want 1 (50 of 50 application goroutines)", f)
	}
}

// TestOldestFirst: the highlighted group is the one that waits longest, not the largest one. Both groups are listed, and the oldest has
// the note "waiting longest".
func TestOldestFirst(t *testing.T) {
	fs := stuckDetect(t, dumpText(
		blk{50, "sync.Mutex.Lock", 2, appAt("a", 12)},
		blk{10, "sync.Mutex.Lock", 9, appAt("b", 20)},
	))
	if len(fs) != 1 {
		t.Fatalf("got %d findings, want 1: %+v", len(fs), fs)
	}
	if got := fs[0].Location.Function; got != testModule+"/q.b" {
		t.Errorf("location = %s, want the oldest group %s/q.b", got, testModule)
	}
	var listed, longest int
	for _, e := range fs[0].Evidence {
		if e.Metric == "stuck_goroutines" {
			listed++
		}
		if strings.HasPrefix(e.Note, "waiting longest") {
			longest++
		}
	}
	if listed != 2 || longest != 1 {
		t.Errorf("listed %d groups with %d waiting-longest notes, want 2 and 1: %+v", listed, longest, fs[0].Evidence)
	}
}

// TestStuckGroupsEmpty: a dump with no application goroutine gives no fraction and no group.
func TestStuckGroupsEmpty(t *testing.T) {
	groups, f := stuckGroups(parseDump(t, dumpText(blk{5, "sync.Mutex.Lock", 2, runtimeStack})), 1)
	if len(groups) != 0 || f != 0 {
		t.Errorf("got %d groups and fraction %v, want none and 0", len(groups), f)
	}
}

// TestStuckNoDump: without a goroutine dump the rule is not evaluable, so Run lists it with the reason (RFC-0006 §6).
func TestStuckNoDump(t *testing.T) {
	_, err := stuck.Detect(context.Background(), load(t, gor(0)), detector.DefaultThresholds())
	if !errors.Is(err, detector.ErrNotEvaluable) {
		t.Fatalf("err = %v, want one wrapping ErrNotEvaluable", err)
	}
}
