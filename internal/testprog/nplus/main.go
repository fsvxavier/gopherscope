// File main.go holds the n-plus-one sample. The defective version lists the items with one query per item, made by a loop in listOrders
// through the data-access function getItem. The corrected version makes one query per round and then works on the rows in its own code,
// so the CPU of the database is a small share of the profile. Each query spends its work on the CPU in the driver, so the CPU profile
// concentrates the database samples in the caller of the defective version.

package nplus

import (
	"context"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/pkg/sqltest"
)

// items is the number of rows of the list; the loop makes one query for each.
const items = 50

// work is the CPU time of each query in the driver: enough for the database samples to be a large share of the profile.
const work = time.Millisecond

// open returns the database of the sample; the sample uses only its *sqltest.DB.
func open() *sqltest.DB {
	db, err := sqltest.Open(sqltest.Options{Work: work})
	if err != nil {
		panic("nplus: " + err.Error())
	}
	return db
}

// Queries are the statements of the sample. ByID is the query of one item, with its id as the one argument. All is the one query of the
// corrected version. In process the driver ignores the text; against Postgres they are the statements of the live tests.
type Queries struct {
	ByID string
	All  string
}

// getItem is the data-access entry point: one query for one item.
func getItem(ctx context.Context, db *sqltest.DB, q Queries, id int) error {
	rows, err := db.QueryContext(ctx, q.ByID, id)
	if err != nil {
		return err
	}
	return rows.Close()
}

// listOrders is the defective caller: it calls getItem once for each item, in a loop.
func listOrders(ctx context.Context, db *sqltest.DB, q Queries) error {
	for id := 0; id < items; id++ {
		if err := getItem(ctx, db, q, id); err != nil { // gopherscope:expect io.n_plus_one
			return err
		}
	}
	return nil
}

// run is the defective version in process: it lists the orders again and again until ctx ends.
func run(ctx context.Context) {
	RunDB(ctx, open(), Queries{ByID: "SELECT value FROM items WHERE id = ?", All: "SELECT value FROM items"})
}

// RunDB is the defective version over db: it lists the orders again and again until ctx ends, one query per item. The live tests give
// it a real Postgres (ADR-0022 item 10).
func RunDB(ctx context.Context, db *sqltest.DB, q Queries) {
	for ctx.Err() == nil {
		_ = listOrders(ctx, db, q)
	}
}

// passes is how many times the service works over the rows of a round: enough CPU in its own code for the driver's share to stay small.
const passes = 10000

// table is the data the service works on in each round: the rows of the one query are read into it, and it is summed passes times.
var table = func() []int64 {
	out := make([]int64, 4096)
	for i := range out {
		out[i] = int64(i)
	}
	return out
}()

// sink is the result of the service's work: each round starts from it, so the compiler cannot drop the work.
var sink int64

// fixed is the corrected version in process: one query per round, then the service works on the rows in its own code.
func fixed(ctx context.Context) {
	FixedDB(ctx, open(), Queries{ByID: "SELECT value FROM items WHERE id = ?", All: "SELECT value FROM items"})
}

// FixedDB is the corrected version over db: one query per round, made by FixedDB itself, then the service works on the rows in its own
// code. It returns when ctx ends.
func FixedDB(ctx context.Context, db *sqltest.DB, q Queries) {
	for ctx.Err() == nil {
		_ = loadValues(ctx, db, q)
		sink = process(sink)
	}
}

// loadValues makes the one query of a round and reads its rows; the rows are the one value that the driver returns.
func loadValues(ctx context.Context, db *sqltest.DB, q Queries) int64 {
	rows, err := db.QueryContext(ctx, q.All)
	if err != nil {
		return 0
	}
	defer func() { _ = rows.Close() }()
	var v int64
	for rows.Next() {
		_ = rows.Scan(&v)
	}
	return v
}

// process is the service's own work on the table: a sum of squares, repeated passes times, which is CPU in the user code. It starts from
// seed, the result of the round before.
func process(seed int64) int64 {
	sum := seed
	for pass := 0; pass < passes; pass++ {
		for _, v := range table {
			sum += v*v + int64(pass)
		}
	}
	return sum
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "nplus",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/nplus/main.go",
	})
}
