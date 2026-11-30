// File recorded_test.go runs the I/O rules on the recorded goroutine dumps of the sample programs slowhttp and httppool (RFC-0007 §9 T1,
// T3; PRJ-08 §3, second layer): the symbol names of each Go version the module supports must give the same finding on the marked line
// (PRJ-12 §2 V9). The files are written by make record.

package ioint

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/internal/testprog"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/httppool"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/nplus"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/slowhttp"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/sqlpool"
	"github.com/fsvxavier/gopherscope/report"
)

// recordedVersions are the go1.X forms of the Go versions whose recordings are kept (AGENTS.md §6).
var recordedVersions = []string{"go1.26", "go1.27"}

// readDump returns the recorded goroutine dump of prog for ver, from testdata (make record writes it beside the profile).
func readDump(t *testing.T, prog, ver string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", fmt.Sprintf("%s.goroutine.%s.dump.txt", prog, ver)))
	if err != nil {
		t.Fatalf("read recorded dump: %v (rode make record)", err)
	}
	return data
}

// recordedBundle loads the recorded goroutine profile and dump of prog for ver, as a warm process of that Go version.
func recordedBundle(t *testing.T, prog, ver string) *analysis.Bundle {
	t.Helper()
	in := testprog.LoadRecorded(t, prog, report.KindGoroutine, ver)
	in.Text = readDump(t, prog, ver)
	// The samples live in this repository, so it is the main module of the recording (the files carry the -trimpath module paths).
	b, err := analysis.Load([]analysis.Input{in}, analysis.Meta{Uptime: 3600e9, GoVersion: ver},
		analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return b
}

// marker returns the single marker of prog in its source file (testprog.Expectations), which is the line of the call.
func marker(t *testing.T, prog string) testprog.Expect {
	t.Helper()
	p, ok := testprog.Get(prog)
	if !ok {
		t.Fatalf("cobaia não registrado: %s", prog)
	}
	exps, err := testprog.Expectations(p.Source)
	if err != nil || len(exps) != 1 {
		t.Fatalf("%s: markers = %+v, err = %v; want one", p.Source, exps, err)
	}
	return exps[0]
}

// TestRecordedBothVersions is T1 and T3 on the recorded dumps: for each Go version, slowhttp gives io.slow_external_call and httppool
// gives io.conn_pool_starvation on the marked line, with the confidence of their rules. slowhttp is recorded as one portrait, which does
// not say growth, so its count is low confidence (RFC-0007 §5 R1, 2026-11-26).
func TestRecordedBothVersions(t *testing.T) {
	for _, ver := range recordedVersions {
		t.Run(ver, func(t *testing.T) {
			slow := run(t, extCall{}, recordedBundle(t, "slowhttp", ver))
			testprog.AssertFinding(t, slow, marker(t, "slowhttp"), testprog.WithConfidence(report.ConfidenceLow))
			pool := run(t, connPool{}, recordedBundle(t, "httppool", ver))
			testprog.AssertFinding(t, pool, marker(t, "httppool"), testprog.WithConfidence(report.ConfidenceHigh))
		})
	}
}

// recordedCPU loads the recorded CPU profile of prog for ver, as a warm process of that Go version (RFC-0007 §9 T4).
func recordedCPU(t *testing.T, prog, ver string) *analysis.Bundle {
	t.Helper()
	in := testprog.LoadRecorded(t, prog, report.KindCPU, ver)
	b, err := analysis.Load([]analysis.Input{in}, analysis.Meta{Uptime: 3600e9, GoVersion: ver},
		analysis.Options{MainModule: "github.com/fsvxavier/gopherscope"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return b
}

// TestRecordedSQLPool is T2 on the recorded dump: for each Go version, sqlpool gives io.conn_pool_starvation with the subtype sql on the
// marked query line, with confidence high.
func TestRecordedSQLPool(t *testing.T) {
	for _, ver := range recordedVersions {
		t.Run(ver, func(t *testing.T) {
			fs := run(t, connPool{}, recordedBundle(t, "sqlpool", ver))
			testprog.AssertFinding(t, fs, marker(t, "sqlpool"), testprog.WithConfidence(report.ConfidenceHigh))
			for _, f := range fs {
				if f.Code == "io.conn_pool_starvation" && f.Subtype != "sql" {
					t.Errorf("%s: subtype %q, want sql", ver, f.Subtype)
				}
			}
		})
	}
}

// TestRecordedNPlus is T4 on the recorded CPU profile: for each Go version, nplus gives io.n_plus_one on the marked call line with
// confidence low.
func TestRecordedNPlus(t *testing.T) {
	for _, ver := range recordedVersions {
		t.Run(ver, func(t *testing.T) {
			fs := run(t, nPlus{}, recordedCPU(t, "nplus", ver))
			testprog.AssertFinding(t, fs, marker(t, "nplus"), testprog.WithConfidence(report.ConfidenceLow))
			// Only the first caller above the entry point is accused: the loop in listOrders, and not run or the harness above it (M1).
			if len(fs) != 1 {
				t.Errorf("%s: findings = %d, want exactly one on the loop: %+v", ver, len(fs), fs)
			}
		})
	}
}

// TestRecordedNPlusFixed is the negative proof on the recorded CPU profile (RFC-0007 §10.1, 2026-11-26, M1): the corrected nplus, one
// query per round and its work in its own code, gives no io.n_plus_one finding anywhere, for each Go version.
func TestRecordedNPlusFixed(t *testing.T) {
	for _, ver := range recordedVersions {
		t.Run(ver, func(t *testing.T) {
			fs := run(t, nPlus{}, recordedCPU(t, "nplus.fixed", ver))
			testprog.AssertNoFinding(t, fs, "io.n_plus_one")
		})
	}
}
