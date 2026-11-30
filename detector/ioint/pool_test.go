// File pool_test.go checks io.conn_pool_starvation (RFC-0007 §5 R2, §9 T2 and T3; PRJ-08 §3, first layer) on synthetic goroutine dumps.

package ioint

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/analysis/analysistest"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// TestPoolFires is R2: 12 goroutines waiting for a connection of database/sql (above pool_min_waiters of 10) give one finding of
// confidence high, subtype sql. Waiting for a connection is not waiting for a response, so the confidence is high by construction.
func TestPoolFires(t *testing.T) {
	stack := sqlConn + sqlQuery + userFrame("repo.Load", 7)
	fs := run(t, connPool{}, dumpBundle(t, dumpText(blk{n: 12, state: "select", stack: stack})))
	if len(fs) != 1 {
		t.Fatalf("findings = %d, want 1: %+v", len(fs), fs)
	}
	if f := fs[0]; f.Code != "io.conn_pool_starvation" || f.Subtype != "sql" || f.Confidence != report.ConfidenceHigh {
		t.Errorf("finding = %s/%s/%s, want io.conn_pool_starvation/sql/high", f.Code, f.Subtype, f.Confidence)
	}
}

// TestPoolNotFires is the threshold of R2: 10 goroutines is not above pool_min_waiters.
func TestPoolNotFires(t *testing.T) {
	stack := sqlConn + sqlQuery + userFrame("repo.Load", 7)
	fs := run(t, connPool{}, dumpBundle(t, dumpText(blk{n: 10, state: "select", stack: stack})))
	if len(fs) != 0 {
		t.Errorf("findings = %+v, want none at the threshold", fs)
	}
}

// TestPoolHTTP is the HTTP side of R2: goroutines waiting in queueForIdleConn give the subtype http.
func TestPoolHTTP(t *testing.T) {
	stack := httpQueue + httpClient + userFrame("cl.Fetch", 12)
	fs := run(t, connPool{}, dumpBundle(t, dumpText(blk{n: 12, state: "select", stack: stack})))
	if len(fs) != 1 || fs[0].Subtype != "http" {
		t.Fatalf("findings = %+v, want one with subtype http", fs)
	}
}

// TestPoolVersusResponse is §3 of RFC-0007: 12 goroutines waiting for a connection and 60 waiting for a response in the same session
// give two findings, one of each code. A connection wait is not read as a slow call, and the reverse.
func TestPoolVersusResponse(t *testing.T) {
	b := dumpBundle(t, dumpText(
		blk{n: 12, state: "select", stack: sqlConn + sqlQuery + userFrame("repo.Load", 7)},
		blk{n: 60, state: "IO wait", stack: netWait + sqlQuery + userFrame("repo.Scan", 9)},
	))
	pool := run(t, connPool{}, b)
	slow := run(t, extCall{}, b)
	if len(pool) != 1 || len(slow) != 1 {
		t.Fatalf("pool = %d, slow = %d findings, want 1 and 1", len(pool), len(slow))
	}
	if pool[0].Location.Function == slow[0].Location.Function {
		t.Errorf("both findings at %s, want the connection and the response apart", pool[0].Location.Function)
	}
}

// TestPoolBlockReinforce is the block delta of R2: a delta of block with delay at the same pool adds the block_delay evidence.
func TestPoolBlockReinforce(t *testing.T) {
	gor := analysistest.Profile("goroutine", report.KindGoroutine, "goroutine", "count")
	gor.Text = dumpText(blk{n: 12, state: "select", stack: sqlConn + sqlQuery + userFrame("repo.Load", 7)})
	block := func(delay int64) analysis.Input {
		return analysistest.Profile("block", report.KindBlock, "delay", "nanoseconds",
			analysistest.Sample{Stack: []analysistest.Frame{{Function: "runtime.selectgo", File: "/usr/local/go/src/runtime/select.go", Line: 1}, {Function: "database/sql.(*DB).conn", File: "/usr/local/go/src/database/sql/sql.go", Line: 1300}}, Value: delay})
	}
	t0 := time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)
	first := block(0)
	first.TakenAt = t0
	second := block(3e9)
	second.TakenAt = t0.Add(2 * time.Second)
	fs := run(t, connPool{}, load(t, gor, first, second))
	if len(fs) != 1 {
		t.Fatalf("findings = %+v, want 1", fs)
	}
	if e := evidence(t, fs[0], "block_delay"); e.Value != 3e9 {
		t.Errorf("block_delay = %v, want 3e9", e.Value)
	}
}

// TestPoolNoDump is the state without goroutine dump: the rule is not evaluable (RFC-0007 §6).
func TestPoolNoDump(t *testing.T) {
	_, err := connPool{}.Detect(context.Background(), load(t), detector.DefaultThresholds())
	if !errors.Is(err, detector.ErrNotEvaluable) {
		t.Errorf("err = %v, want ErrNotEvaluable", err)
	}
}

// TestPoolBlockWithoutDelay is the state of a block delta with no delay value: the reinforcement is not said, and the finding stands.
func TestPoolBlockWithoutDelay(t *testing.T) {
	gor := analysistest.Profile("goroutine", report.KindGoroutine, "goroutine", "count")
	gor.Text = dumpText(blk{n: 12, state: "select", stack: sqlConn + sqlQuery + userFrame("repo.Load", 7)})
	t0 := time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)
	block := func(at time.Time) analysis.Input {
		in := analysistest.Profile("block", report.KindBlock, "other", "count",
			analysistest.Sample{Stack: []analysistest.Frame{{Function: "database/sql.(*DB).conn", File: "/usr/local/go/src/database/sql/sql.go", Line: 1300}}, Value: 1})
		in.TakenAt = at
		return in
	}
	fs := run(t, connPool{}, load(t, gor, block(t0), block(t0.Add(2*time.Second))))
	if len(fs) != 1 {
		t.Fatalf("findings = %+v, want 1", fs)
	}
	for _, e := range fs[0].Evidence {
		if e.Metric == "block_delay" {
			t.Errorf("block_delay without a delay value: %+v", e)
		}
	}
}

// TestBlockDelayIndex is the position of the delay value of a block profile: it is found by name, at index 0 too, and a profile
// without a delay value or with a zero delay gives no delay.
func TestBlockDelayIndex(t *testing.T) {
	sql := []analysistest.Frame{{Function: "database/sql.(*DB).conn", File: "/usr/local/go/src/database/sql/sql.go", Line: 1300}}
	t0 := time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		types []analysistest.ValueType
		vals  []int64
		want  int64
		ok    bool
	}{
		{"delay at index 0", []analysistest.ValueType{{Name: valueDelayBlock, Unit: "nanoseconds"}}, []int64{500}, 500, true},
		{"no delay value", []analysistest.ValueType{{Name: "contentions", Unit: "count"}}, []int64{7}, 0, false},
		{"zero delay", []analysistest.ValueType{{Name: valueDelayBlock, Unit: "nanoseconds"}}, []int64{0}, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			first := analysistest.Multi("block", report.KindBlock, c.types, analysistest.Values{Stack: sql, Values: make([]int64, len(c.types))})
			first.TakenAt = t0
			second := analysistest.Multi("block", report.KindBlock, c.types, analysistest.Values{Stack: sql, Values: c.vals})
			second.TakenAt = t0.Add(2 * time.Second)
			b := load(t, first, second)
			got, ok := blockDelay(b, catSQL, b.Meta().GoVersion)
			if got != c.want || ok != c.ok {
				t.Errorf("blockDelay = (%d, %v), want (%d, %v)", got, ok, c.want, c.ok)
			}
		})
	}
}
