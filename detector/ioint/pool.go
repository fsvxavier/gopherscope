// File pool.go holds the io.conn_pool_starvation rule (RFC-0007 §5 R2, ADR-0013): goroutines waiting for a connection of the database/sql
// pool or of the HTTP transport. Waiting there means that no connection was free, which is why its confidence is high.

package ioint

import (
	"context"
	"math"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// thPoolWaiters is the threshold name of io.conn_pool_starvation (RFC-0007 §5 R2). Its default is declared in init.
const thPoolWaiters = "io.pool_min_waiters"

// valueDelayBlock is the name of the delay value of the block profile, which the reinforcement of R2 reads.
const valueDelayBlock = "delay"

// init declares the threshold of R2 and registers the rule.
func init() {
	detector.DeclareThreshold(thPoolWaiters, 10, "count", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.Register(connPool{})
}

// connPool is the io.conn_pool_starvation rule. It is stateless: the thresholds come with each call.
type connPool struct{}

// Code returns "io.conn_pool_starvation", the problem code of PRJ-04 §3.4 P-IO-02.
func (connPool) Code() string { return "io.conn_pool_starvation" }

// Needs lists the goroutine profile, whose dump the rule reads. The block profile, when there is a delta, only reinforces it.
func (connPool) Needs() []report.Kind { return []report.Kind{report.KindGoroutine} }

// Detect applies R2 to the goroutine dump of b. A group waiting in database/sql.(*DB).conn gives subtype sql, and one waiting in
// the HTTP transport (getConn or queueForIdleConn) gives subtype http. The finding fires when the group has more than
// pool_min_waiters goroutines, and its confidence is high by construction. The location is the user frame that asks the pool for a
// connection. When the block profile has a delta with delay in the same symbols, its time is added as the block_delay evidence.
// Example: 12 goroutines waiting in database/sql.(*DB).conn give a finding with confidence high, above 10; 10 give none.
// The suggestion names SetMaxOpenConns, SetMaxIdleConns, MaxConnsPerHost and MaxIdleConnsPerHost, and asks to check for leaked
// connections (rows.Close, resp.Body.Close), as RFC-0007 §5 R2 requires.
func (connPool) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	d, ok := b.Dump()
	if !ok {
		return nil, detector.NotEvaluable("goroutine dump not collected")
	}
	gv := b.Meta().GoVersion
	sqlPool := matcher(catSQLPool, gv)
	httpPool := matcher(catHTTPPool, gv)
	minWaiters := t.Get(thPoolWaiters)

	var out []report.Finding
	for _, g := range d.Groups() {
		s := analysis.StackSample{Stack: g.Stack}
		var subtype, catalog string
		switch {
		case sqlPool(s):
			subtype, catalog = "sql", catSQLPool
		case httpPool(s):
			subtype, catalog = "http", catHTTPPool
		default:
			continue
		}
		if float64(g.Count) <= minWaiters {
			continue
		}
		// The pool frames are stdlib frames, so the stack always has a site (siteOf is ok).
		loc, att, _ := siteOf(g.Stack)
		ev := []report.Evidence{{Metric: "waiting_goroutines", Value: float64(g.Count), Unit: "count", Threshold: minWaiters,
			Note: "waiting for a connection: no connection was free"}}
		if ns, ok := blockDelay(b, catalog, gv); ok {
			ev = append(ev, report.Evidence{Metric: "block_delay", Value: float64(ns), Unit: "nanoseconds", Note: "delay in the block profile at the same pool"})
		}
		out = append(out, report.Finding{
			Code:        "io.conn_pool_starvation",
			Subtype:     subtype,
			Severity:    report.SeverityMedium,
			Confidence:  report.ConfidenceHigh,
			Location:    loc,
			Attribution: att,
			Profile:     string(report.KindGoroutine),
			Evidence:    ev,
			Runbook:     "io-conn-pool",
		})
	}
	return out, nil
}

// blockDelay returns the delay that the block profile's delta charges to the catalog, in nanoseconds, and false when there is no delta
// or no sample of the catalog in it. It is the reinforcement of R2: the same symbols that wait in the dump wait in the block profile.
func blockDelay(b *analysis.Bundle, catalog, goVersion string) (int64, bool) {
	v, ok := b.Delta(report.KindBlock)
	if !ok {
		return 0, false
	}
	idx := -1
	for i, vt := range v.Values() {
		if vt.Name == valueDelayBlock {
			idx = i
		}
	}
	if idx < 0 {
		return 0, false
	}
	var sum int64
	for _, s := range v.Match(matcher(catalog, goVersion)) {
		sum += s.Values[idx]
	}
	return sum, sum > 0
}
