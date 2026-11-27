// File driver.go holds the in-memory driver of pkg/sqltest: the connector, the connection, the statement and the rows. Each query waits
// for Options.Latency, honoring its context, and then spins for Options.Work. Nothing leaves the process.

package sqltest

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"time"
)

// errNoTx is the error of a transaction: the driver does not implement them, and says so instead of committing nothing.
var errNoTx = errors.New("sqltest: transactions are not supported")

// Options is the cost of each query of the driver. Latency is how long a query waits, as a database that answers slowly does; the wait
// does not use the CPU and ends early when the query's context ends. Work is how long a query spins on the CPU, as a driver that works
// on each row does; its frames are in the CPU profile below the database/sql frames. Both are zero by default. Open rejects a negative one.
type Options struct {
	Latency time.Duration
	Work    time.Duration
}

// DB is the database handle of the driver, an alias of *sql.DB's type: a sample names it without importing database/sql (ADR-0017 §11).
type DB = sql.DB

// Open returns a *sql.DB over the in-memory driver with the cost of opts. It returns an error when Latency or Work is negative, and it
// starts no goroutine: the pool of database/sql opens its connections as queries need them, and each connection is in memory.
func Open(opts Options) (*sql.DB, error) {
	if opts.Latency < 0 || opts.Work < 0 {
		return nil, fmt.Errorf("sqltest: negative cost: latency %s, work %s", opts.Latency, opts.Work)
	}
	return sql.OpenDB(connector{opts: opts}), nil
}

// connector gives database/sql its connections (driver.Connector).
type connector struct{ opts Options }

// Connect returns a new connection with the cost of the connector.
func (c connector) Connect(context.Context) (driver.Conn, error) { return &conn{opts: c.opts}, nil }

// Driver returns the driver of the connector. Open by name is not supported: the connector is the only way in.
func (c connector) Driver() driver.Driver { return driverT{} }

// driverT is the driver of the connector, which refuses Open by name.
type driverT struct{}

// Open refuses a data source name: the connections come from Options through the connector.
func (driverT) Open(string) (driver.Conn, error) {
	return nil, errors.New("sqltest: open with Open(Options), not by name")
}

// conn is one connection of the in-memory driver.
type conn struct{ opts Options }

// Prepare returns a statement of the connection for query.
func (c *conn) Prepare(query string) (driver.Stmt, error) { return &stmt{conn: c, query: query}, nil }

// Close releases nothing: the connection holds no resource.
func (c *conn) Close() error { return nil }

// Begin refuses a transaction (errNoTx).
func (c *conn) Begin() (driver.Tx, error) { return nil, errNoTx }

// QueryContext runs a query with the cost of the connection, honoring ctx.
func (c *conn) QueryContext(ctx context.Context, _ string, _ []driver.NamedValue) (driver.Rows, error) {
	return c.query(ctx)
}

// query waits for the latency, spins for the work and returns the one-row result.
func (c *conn) query(ctx context.Context) (driver.Rows, error) {
	if err := c.opts.wait(ctx); err != nil {
		return nil, err
	}
	spin(c.opts.Work)
	return &rows{}, nil
}

// wait blocks for the latency of the options, or until ctx ends, and returns the context's error in that case.
func (o Options) wait(ctx context.Context) error {
	if o.Latency == 0 {
		return nil
	}
	timer := time.NewTimer(o.Latency)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// spin keeps the CPU busy for d. The loop reads the clock, so the compiler cannot remove it.
func spin(d time.Duration) {
	start := time.Now()
	for time.Since(start) < d {
	}
}

// stmt is a prepared statement of the in-memory driver.
type stmt struct {
	conn  *conn
	query string
}

// Close releases nothing: a statement holds no resource.
func (s *stmt) Close() error { return nil }

// NumInput returns -1: the driver does not check the number of arguments.
func (s *stmt) NumInput() int { return -1 }

// Exec runs the statement with no effect and reports no rows affected.
func (s *stmt) Exec([]driver.Value) (driver.Result, error) { return driver.RowsAffected(0), nil }

// Query runs the statement with a background context, for drivers that do not use QueryContext.
func (s *stmt) Query([]driver.Value) (driver.Rows, error) { return s.conn.query(context.Background()) }

// QueryContext runs the statement with the cost of its connection, honoring ctx.
func (s *stmt) QueryContext(ctx context.Context, _ []driver.NamedValue) (driver.Rows, error) {
	return s.conn.query(ctx)
}

// rows is the one-row result of every query: a single column "value" holding 1.
type rows struct{ sent bool }

// Columns returns the single column of the result.
func (r *rows) Columns() []string { return []string{"value"} }

// Close releases nothing: the result holds no resource.
func (r *rows) Close() error { return nil }

// Next gives the one row, then io.EOF.
func (r *rows) Next(dest []driver.Value) error {
	if r.sent {
		return io.EOF
	}
	r.sent = true
	dest[0] = int64(1)
	return nil
}
