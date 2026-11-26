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
// medium and the subtype http; the corrected version, with 100 ms deadlines, gives none in its closure.
func TestSlowHTTPLive(t *testing.T) {
	fs := Run(t, "slowhttp", false)
	testprog.AssertFinding(t, fs, Mark(t, "slowhttp", "io.slow_external_call"), testprog.WithConfidence(report.ConfidenceMedium))
	testprog.AssertNoFinding(t, InFunc(Run(t, "slowhttp", true), "slowhttp.fixed"), "io.slow_external_call")
}

// TestHTTPPoolLive is T3: 29 goroutines waiting for the one connection of MaxConnsPerHost give io.conn_pool_starvation on the client.Do
// line, with confidence high; the corrected version, with a limit of 30, gives none in its closure.
func TestHTTPPoolLive(t *testing.T) {
	fs := Run(t, "httppool", false)
	testprog.AssertFinding(t, fs, Mark(t, "httppool", "io.conn_pool_starvation"), testprog.WithConfidence(report.ConfidenceHigh))
	testprog.AssertNoFinding(t, InFunc(Run(t, "httppool", true), "httppool.fixed"), "io.conn_pool_starvation")
}
