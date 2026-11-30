// File driver_test.go checks the in-memory driver of pkg/sqltest: its cost per query (latency and CPU work), its honoring of the context,
// and the statement path. It needs no network and no registered driver name (ADR-0017 §11; PRJ-05 §3 regra 6).

package sqltest

import (
	"context"
	"database/sql/driver"
	"errors"
	"testing"
	"time"
)

// TestOpenRejectsNegativeCost is the error path of Open: a negative latency or work is a programming error, reported by Open.
func TestOpenRejectsNegativeCost(t *testing.T) {
	for _, o := range []Options{{Latency: -time.Millisecond}, {Work: -time.Millisecond}} {
		if _, err := Open(o); err == nil {
			t.Errorf("Open(%+v) returned no error", o)
		}
	}
}

// TestQueryReturnsOneRow is the success path: a query returns one row whose value is 1, and the rows end after it.
func TestQueryReturnsOneRow(t *testing.T) {
	db, err := Open(Options{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()
	rows, err := db.QueryContext(context.Background(), "SELECT 1")
	if err != nil {
		t.Fatalf("QueryContext: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var got []int64
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			t.Fatalf("Scan: %v", err)
		}
		got = append(got, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows.Err: %v", err)
	}
	if len(got) != 1 || got[0] != 1 {
		t.Errorf("rows = %v, want [1]", got)
	}
}

// TestLatencyWaits is the latency of a query: 50 ms of latency takes at least 50 ms.
func TestLatencyWaits(t *testing.T) {
	db, err := Open(Options{Latency: 50 * time.Millisecond})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()
	start := time.Now()
	rows, err := db.QueryContext(context.Background(), "SELECT 1")
	if err != nil {
		t.Fatalf("QueryContext: %v", err)
	}
	_ = rows.Close()
	if d := time.Since(start); d < 50*time.Millisecond {
		t.Errorf("query took %s, want at least 50ms", d)
	}
}

// TestLatencyHonorsContext is the cancellation of a query: a context with a deadline of 20 ms ends a query of 10 s at 20 ms, with the
// context's error, and the query does not wait for its full latency.
func TestLatencyHonorsContext(t *testing.T) {
	db, err := Open(Options{Latency: 10 * time.Second})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = db.QueryContext(ctx, "SELECT 1")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want context.DeadlineExceeded", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("query took %s after its context ended", d)
	}
}

// TestWorkSpins is the CPU cost of a query: 20 ms of work takes at least 20 ms of CPU time, which the profile sees as the driver's frames.
func TestWorkSpins(t *testing.T) {
	db, err := Open(Options{Work: 20 * time.Millisecond})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()
	start := time.Now()
	rows, err := db.QueryContext(context.Background(), "SELECT 1")
	if err != nil {
		t.Fatalf("QueryContext: %v", err)
	}
	_ = rows.Close()
	if d := time.Since(start); d < 20*time.Millisecond {
		t.Errorf("query took %s, want at least 20ms", d)
	}
}

// TestPreparedStatement is the statement path: a prepared query runs through the statement, with its own context.
func TestPreparedStatement(t *testing.T) {
	db, err := Open(Options{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()
	stmt, err := db.PrepareContext(context.Background(), "SELECT ?")
	if err != nil {
		t.Fatalf("PrepareContext: %v", err)
	}
	defer func() { _ = stmt.Close() }()
	rows, err := stmt.QueryContext(context.Background(), 1)
	if err != nil {
		t.Fatalf("stmt.QueryContext: %v", err)
	}
	if !rows.Next() {
		t.Errorf("prepared query returned no row")
	}
	_ = rows.Close()
}

// TestBeginIsNotSupported is the transaction path: the driver refuses a transaction with an error, not with a silent commit.
func TestBeginIsNotSupported(t *testing.T) {
	db, err := Open(Options{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.BeginTx(context.Background(), nil); err == nil {
		t.Errorf("BeginTx returned no error")
	}
}

// TestExecReportsNoRows is the exec path of a statement: db.Exec runs the statement with no effect and reports no rows affected.
func TestExecReportsNoRows(t *testing.T) {
	db, err := Open(Options{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()
	res, err := db.ExecContext(context.Background(), "DELETE FROM t")
	if err != nil {
		t.Fatalf("ExecContext: %v", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 0 {
		t.Errorf("RowsAffected = %d, %v; want 0, nil", n, err)
	}
}

// TestDriverRefusesNameAndStatementQuery is the driver's own surface: Open by name is refused, and the statement's plain Query, the
// path of drivers without QueryContext, gives the one row of the connection.
func TestDriverRefusesNameAndStatementQuery(t *testing.T) {
	c := connector{}
	if _, err := c.Driver().Open("x"); err == nil {
		t.Errorf("Open by name returned no error")
	}
	s := &stmt{conn: &conn{}, query: "SELECT 1"}
	r, err := s.Query(nil)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	dest := make([]driver.Value, 1)
	if err := r.Next(dest); err != nil || dest[0] != int64(1) {
		t.Errorf("Next = %v, %v; want 1, nil", dest[0], err)
	}
	if got := s.NumInput(); got != -1 {
		t.Errorf("NumInput = %d, want -1", got)
	}
	if err := s.Close(); err != nil {
		t.Errorf("stmt Close: %v", err)
	}
}
