// File helpers_test.go holds the synthetic fixtures of the I/O rules: goroutine dumps written by hand in the debug=2 form, CPU
// profiles built with analysistest, and the loader that gives them the analysis of a warm process (RFC-0007 §9; PRJ-08 §3, first layer).

package ioint

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// testModule is the main module of the synthetic programs. Its frames are user code; the rest is the standard library.
const testModule = "example.com/shop"

// blk is a block of identical goroutines in a synthetic dump: n goroutines in state, each waiting minutes minutes (0 writes no
// minutes), with the frames of stack, leaf first.
type blk struct {
	n       int
	state   string
	minutes int
	stack   string
}

// frame is one frame of a stack in the debug=2 form: the function, then the file and line.
func frame(fn, file string, line int) string {
	return fmt.Sprintf("%s(0x1)\n\t%s:%d +0x1\n", fn, file, line)
}

// userFrame is a frame of the main module, in function fn at line.
func userFrame(fn string, line int) string {
	return frame(testModule+"/"+fn, "/src/"+testModule+"/"+fn+".go", line)
}

// The frames of the standard library that the rules name (RFC-0007 §3).
var (
	netWait    = frame("internal/poll.runtime_pollWait", "/usr/local/go/src/internal/poll/fd_poll_runtime.go", 305)
	httpClient = frame("net/http.(*persistConn).roundTrip", "/usr/local/go/src/net/http/transport.go", 1600)
	httpServe  = frame("net/http.(*conn).serve", "/usr/local/go/src/net/http/server.go", 1900)
	httpQueue  = frame("net/http.(*Transport).queueForIdleConn", "/usr/local/go/src/net/http/transport.go", 1100)
	sqlQuery   = frame("database/sql.(*DB).QueryContext", "/usr/local/go/src/database/sql/sql.go", 1700)
	sqlConn    = frame("database/sql.(*DB).conn", "/usr/local/go/src/database/sql/sql.go", 1300)
)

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

// dumpBundle is the bundle of a dump: an empty goroutine profile with the dump as its text, as the collector gives it.
func dumpBundle(t *testing.T, text []byte) *analysis.Bundle {
	t.Helper()
	in := analysistest.Profile("goroutine", report.KindGoroutine, "goroutine", "count")
	in.Text = text
	return load(t, in)
}

// load builds the bundle of inputs as a process that has run for an hour, so no warm-up applies.
func load(t *testing.T, ins ...analysis.Input) *analysis.Bundle {
	t.Helper()
	b, err := analysis.Load(ins, analysis.Meta{Uptime: time.Hour, GoVersion: "go1.27.4"}, analysis.Options{MainModule: testModule})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return b
}

// run applies rule to b with the defaults and fails the test on an error.
func run(t *testing.T, rule detector.Detector, b *analysis.Bundle) []report.Finding {
	t.Helper()
	fs, err := rule.Detect(context.Background(), b, detector.DefaultThresholds())
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	return fs
}

// evidence returns the evidence of f named by metric, and fails the test when there is none.
func evidence(t *testing.T, f report.Finding, metric string) report.Evidence {
	t.Helper()
	for _, e := range f.Evidence {
		if e.Metric == metric {
			return e
		}
	}
	t.Fatalf("no evidence %q in %+v", metric, f.Evidence)
	return report.Evidence{}
}

// TestRuleIdentity checks the code and the declared reads of each rule (RFC-0007 §5): the three codes and the profiles that they need.
func TestRuleIdentity(t *testing.T) {
	cases := []struct {
		rule interface {
			Code() string
			Needs() []report.Kind
		}
		code string
		kind report.Kind
	}{
		{extCall{}, "io.slow_external_call", report.KindGoroutine},
		{connPool{}, "io.conn_pool_starvation", report.KindGoroutine},
		{nPlus{}, "io.n_plus_one", report.KindCPU},
	}
	for _, c := range cases {
		if c.rule.Code() != c.code || len(c.rule.Needs()) != 1 || c.rule.Needs()[0] != c.kind {
			t.Errorf("%s: code %q needs %v, want %q and %s", c.code, c.rule.Code(), c.rule.Needs(), c.code, c.kind)
		}
	}
}

// growthSample is the goroutine profile of fetch with n goroutines: the stack of the frames of extcall_test.go, with the same locations
// as the dump, so that the delta and the dump meet at one site.
func growthSample(n int64) analysistest.Sample {
	return analysistest.Sample{Stack: []analysistest.Frame{
		{Function: "internal/poll.runtime_pollWait", File: "/usr/local/go/src/internal/poll/fd_poll_runtime.go", Line: 305},
		{Function: "net/http.(*persistConn).roundTrip", File: "/usr/local/go/src/net/http/transport.go", Line: 1600},
		{Function: testModule + "/cl.Fetch", File: "/src/" + testModule + "/cl.Fetch.go", Line: 12},
	}, Value: n}
}
