//go:build integration

// File io_integration_test.go runs io.slow_external_call on slowhttp and io.conn_pool_starvation on httppool (RFC-0007 §9 T1 and T3;
// PRJ-08 §3, third layer): the defective version gives the finding on its marked line, the corrected one gives none in its own closure.
// Run it with -tags=integration.

package iolive

import (
	"testing"

	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/report"
)

// TestSlowHTTPLive is T1: 80 goroutines waiting for a 5 s answer give io.slow_external_call on the client.Do line, with confidence
// low (one portrait does not say growth, RFC-0007 §5 R1, 2026-11-26) and the subtype http; the corrected version, with 100 ms deadlines,
// gives none in its closure.
func TestSlowHTTPLive(t *testing.T) {
	fs := Run(t, "slowhttp", false)
	testprog.AssertFinding(t, fs, Mark(t, "slowhttp", "io.slow_external_call"), testprog.WithConfidence(report.ConfidenceLow))
	testprog.AssertNoFinding(t, InFunc(Run(t, "slowhttp", true), "slowhttp.fixed"), "io.slow_external_call")
}

// TestHTTPPoolLive is T3: 29 goroutines waiting for the one connection of MaxConnsPerHost give io.conn_pool_starvation on the client.Do
// line, with confidence high; the corrected version, with a limit of 30, gives none in its closure.
func TestHTTPPoolLive(t *testing.T) {
	fs := Run(t, "httppool", false)
	testprog.AssertFinding(t, fs, Mark(t, "httppool", "io.conn_pool_starvation"), testprog.WithConfidence(report.ConfidenceHigh))
	testprog.AssertNoFinding(t, InFunc(Run(t, "httppool", true), "httppool.fixed"), "io.conn_pool_starvation")
}

// TestSQLPoolLive is T2: 29 goroutines waiting in database/sql for the one connection give io.conn_pool_starvation on the query line,
// with confidence high and the subtype sql; the corrected pool, with one connection per goroutine, gives no such finding in its file.
func TestSQLPoolLive(t *testing.T) {
	// The corrected run goes first: the goroutines of the defective one wait 5 s in the pool of their own database, and would stay in the
	// dump of a later run of the same file.
	fixedFs := InFile(Run(t, "sqlpool", true), "internal/testprog/sqlpool/")
	fs := InFile(Run(t, "sqlpool", false), "internal/testprog/sqlpool/")
	testprog.AssertFinding(t, fs, Mark(t, "sqlpool", "io.conn_pool_starvation"), testprog.WithConfidence(report.ConfidenceHigh))
	for _, f := range InFile(fs, "internal/testprog/sqlpool/") {
		if f.Code == "io.conn_pool_starvation" && f.Subtype != "sql" {
			t.Errorf("subtype = %q, want sql: %+v", f.Subtype, f)
		}
	}
	testprog.AssertNoFinding(t, fixedFs, "io.conn_pool_starvation")
}

// TestNPlusLive is T4: the query of each item in the loop of listOrders gives io.n_plus_one on the call line, with confidence low; the
// corrected version, one query per round in fixed, gives no io.n_plus_one finding in fixed. The rule accuses the first caller above the
// entry point (RFC-0007 §10.1, M1), and the harness is that caller for fixed, so the check of the corrected version is by function, as
// InFunc does; the open question is recorded in RFC-0007 §10.1.
func TestNPlusLive(t *testing.T) {
	fs := RunWith(t, "nplus", false, cpuCapture)
	testprog.AssertFinding(t, fs, Mark(t, "nplus", "io.n_plus_one"), testprog.WithConfidence(report.ConfidenceLow))
	testprog.AssertNoFinding(t, InFunc(RunWith(t, "nplus", true, cpuCapture), "nplus.fixed"), "io.n_plus_one")
}
