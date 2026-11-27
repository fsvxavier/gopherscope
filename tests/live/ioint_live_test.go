//go:build live

// File ioint_live_test.go is RFC-0007 §9 T1 to T5 against a real server: Postgres for the database samples and a slow HTTP server
// for the HTTP ones, both in containers started by TestMain (ADR-0022). Each defective sample gives its finding on the marked line, and
// its corrected version gives none in its own code. Run it with make live.

package live

import (
	"context"
	"testing"

	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/internal/testprog/httppool"
	"github.com/fsvxavier/gopherscope/internal/testprog/nplus"
	"github.com/fsvxavier/gopherscope/internal/testprog/slowhttp"
	"github.com/fsvxavier/gopherscope/internal/testprog/sqlpool"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tests/live/pkg/ctr"
	"github.com/fsvxavier/gopherscope/tests/live/pkg/pgdb"
)

// openDB returns a pool to the live Postgres for one test. Its Close waits for the queries still running, which can be pg_sleep(5) of
// the defective run, so the test closes it in the background and does not wait.
func openDB(t *testing.T) *pgdb.DB {
	t.Helper()
	db, err := pgdb.Open(context.Background(), ctr.Environment().PostgresDSN)
	if err != nil {
		t.Fatalf("pgdb.Open: %v", err)
	}
	t.Cleanup(func() { go func() { _ = db.Close() }() })
	return db
}

// sqlSample is the program of sqlpool over the live database, with the query that holds the connection.
func sqlSample(db *pgdb.DB) testprog.Program {
	q := sqlpool.Queries{Hold: "SELECT pg_sleep(5)"}
	return testprog.Program{
		Name:   "sqlpool-live",
		Run:    func(ctx context.Context) { sqlpool.RunDB(ctx, db, q) },
		Fixed:  func(ctx context.Context) { sqlpool.FixedDB(ctx, db, q) },
		Source: "internal/testprog/sqlpool/main.go",
	}
}

// TestSQLPoolLive is T2: 29 goroutines wait in database/sql for the one connection, with pg_sleep(5) holding it, and give
// io.conn_pool_starvation on the query line with confidence high and subtype sql. The corrected pool, with one connection per goroutine,
// gives none in its file. The corrected run goes first, as in internal/iolive.
func TestSQLPoolLive(t *testing.T) {
	ctr.Skip(t)
	fixedFs := inFile(collect(t, sqlSample(openDB(t)), true, goroutineCapture), "internal/testprog/sqlpool/")
	p := sqlSample(openDB(t))
	fs := inFile(collect(t, p, false, goroutineCapture), "internal/testprog/sqlpool/")
	testprog.AssertFinding(t, fs, mark(t, p, "io.conn_pool_starvation"), testprog.WithConfidence(report.ConfidenceHigh))
	for _, f := range fs {
		if f.Code == "io.conn_pool_starvation" && f.Subtype != "sql" {
			t.Errorf("subtype = %q, want sql: %+v", f.Subtype, f)
		}
	}
	testprog.AssertNoFinding(t, fixedFs, "io.conn_pool_starvation")
}

// nplusSample is the program of nplus over the live database: the query by id, and the one query of the corrected version.
func nplusSample(db *pgdb.DB) testprog.Program {
	q := nplus.Queries{ByID: "SELECT name FROM items WHERE id = $1", All: "SELECT id FROM items"}
	return testprog.Program{
		Name:   "nplus-live",
		Run:    func(ctx context.Context) { nplus.RunDB(ctx, db, q) },
		Fixed:  func(ctx context.Context) { nplus.FixedDB(ctx, db, q) },
		Source: "internal/testprog/nplus/main.go",
	}
}

// TestNPlusLive is T4: the query of each item in the loop of listOrders gives io.n_plus_one on the call line, with confidence low. The
// corrected version gives no io.n_plus_one finding anywhere (RFC-0007 §10.1, 2026-11-26, M1).
func TestNPlusLive(t *testing.T) {
	ctr.Skip(t)
	db := openDB(t)
	p := nplusSample(db)
	fs := collect(t, p, false, cpuCapture)
	testprog.AssertFinding(t, fs, mark(t, p, "io.n_plus_one"), testprog.WithConfidence(report.ConfidenceLow))
	testprog.AssertNoFinding(t, collect(t, p, true, cpuCapture), "io.n_plus_one")
}

// slowURL is the URL of the slow server with a delay of d, the form the samples receive.
func slowURL(d string) string { return ctr.Environment().SlowURL + "?delay=" + d }

// TestSlowHTTPLive is T1: 80 goroutines waiting for a 5 s answer give io.slow_external_call on the request line, with confidence low (one
// portrait does not say growth). The corrected version, with 100 ms deadlines, gives none in its closure.
func TestSlowHTTPLive(t *testing.T) {
	ctr.Skip(t)
	url := slowURL("5s")
	p := testprog.Program{
		Name:   "slowhttp-live",
		Run:    func(ctx context.Context) { slowhttp.RunURL(ctx, url) },
		Fixed:  func(ctx context.Context) { slowhttp.FixedURL(ctx, url) },
		Source: "internal/testprog/slowhttp/main.go",
	}
	fs := collect(t, p, false, goroutineCapture)
	testprog.AssertFinding(t, fs, mark(t, p, "io.slow_external_call"), testprog.WithConfidence(report.ConfidenceLow))
	testprog.AssertNoFinding(t, inFunc(collect(t, p, true, goroutineCapture), "slowhttp.fixed"), "io.slow_external_call")
}

// TestHTTPPoolLive is T3: 29 goroutines wait for the one connection of MaxConnsPerHost and give io.conn_pool_starvation on the request
// line with confidence high and subtype http. The corrected version, with a limit of 30, gives none in its closure.
func TestHTTPPoolLive(t *testing.T) {
	ctr.Skip(t)
	url := slowURL("5s")
	p := testprog.Program{
		Name:   "httppool-live",
		Run:    func(ctx context.Context) { httppool.RunURL(ctx, url) },
		Fixed:  func(ctx context.Context) { httppool.FixedURL(ctx, url) },
		Source: "internal/testprog/httppool/main.go",
	}
	fs := collect(t, p, false, goroutineCapture)
	testprog.AssertFinding(t, fs, mark(t, p, "io.conn_pool_starvation"), testprog.WithConfidence(report.ConfidenceHigh))
	for _, f := range fs {
		if f.Code == "io.conn_pool_starvation" && f.Subtype != "http" {
			t.Errorf("subtype = %q, want http: %+v", f.Subtype, f)
		}
	}
	testprog.AssertNoFinding(t, inFunc(collect(t, p, true, goroutineCapture), "httppool.fixed"), "io.conn_pool_starvation")
}
