// File main.go holds the sql-pool sample: the defective version keeps one open connection for 30 goroutines, so 29 of them wait in
// database/sql for a connection while the one in use answers slowly. The corrected version opens one connection per goroutine.

package sqlpool

import (
	"context"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/pkg/sqltest"
)

// goroutines is the number of concurrent queries: above io.pool_min_waiters (10).
const goroutines = 30

// latency is how long each query takes in the database: longer than the window of a collection, so the waiters stay in the pool.
const latency = 5 * time.Second

// open returns the database of the sample with the latency above; the sample uses only its *sqltest.DB, not the database/sql package.
func open() *sqltest.DB {
	db, err := sqltest.Open(sqltest.Options{Latency: latency})
	if err != nil {
		panic("sqlpool: " + err.Error())
	}
	return db
}

// Queries are the statements of the sample. Hold is the statement that keeps a connection busy: in process the driver answers it after its
// latency, and against Postgres it is pg_sleep(5), the same delay.
type Queries struct {
	Hold string
}

// run is the defective version in process: the pool keeps one connection, and each goroutine queries through it.
func run(ctx context.Context) {
	RunDB(ctx, open(), Queries{Hold: "SELECT 1"})
}

// fixed is the corrected version in process: the pool has one connection per goroutine, so no goroutine waits for one.
func fixed(ctx context.Context) {
	FixedDB(ctx, open(), Queries{Hold: "SELECT 1"})
}

// RunDB is the defective version over db: the pool keeps one connection, and each goroutine queries through it. It returns when ctx ends.
// The live tests of tests/live give it a real Postgres (ADR-0022 item 10).
func RunDB(ctx context.Context, db *sqltest.DB, q Queries) {
	db.SetMaxOpenConns(1)
	query(db, q.Hold)
	<-ctx.Done()
}

// FixedDB is the corrected version over db: the pool has one connection per goroutine. It returns when ctx ends.
func FixedDB(ctx context.Context, db *sqltest.DB, q Queries) {
	db.SetMaxOpenConns(goroutines)
	query(db, q.Hold)
	<-ctx.Done()
}

// query starts the goroutines that query the database. They use no context of the window: the dump is taken after the window ends, and
// a query tied to the window would have ended by then (the requests of slowhttp and httppool for the same reason).
func query(db *sqltest.DB, hold string) {
	for i := 0; i < goroutines; i++ {
		go func() {
			rows, err := db.QueryContext(context.Background(), hold) // gopherscope:expect io.conn_pool_starvation
			if err == nil {
				_ = rows.Close()
			}
		}()
	}
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "sqlpool",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/sqlpool/main.go",
	})
}
