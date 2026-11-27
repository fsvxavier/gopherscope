// File main.go holds the n-plus-one sample. The defective version lists the items with one query per item, made by a loop in listOrders
// through the data-access function getItem; the corrected version makes one query for all the rows. Each query spends its work on the
// CPU in the driver, so the CPU profile concentrates the database samples in the caller.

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

// getItem is the data-access entry point: one query for one item.
func getItem(ctx context.Context, db *sqltest.DB, id int) error {
	rows, err := db.QueryContext(ctx, "SELECT value FROM items WHERE id = ?", id)
	if err != nil {
		return err
	}
	return rows.Close()
}

// listOrders is the defective caller: it calls getItem once for each item, in a loop.
func listOrders(ctx context.Context, db *sqltest.DB) error {
	for id := 0; id < items; id++ {
		if err := getItem(ctx, db, id); err != nil { // gopherscope:expect io.n_plus_one
			return err
		}
	}
	return nil
}

// run is the defective version: it lists the orders again and again until ctx ends.
func run(ctx context.Context) {
	db := open()
	for ctx.Err() == nil {
		_ = listOrders(ctx, db)
	}
}

// fixed is the corrected version: the same list, in one query per round, made by fixed itself, which is the entry point of the query.
func fixed(ctx context.Context) {
	db := open()
	for ctx.Err() == nil {
		if rows, err := db.QueryContext(ctx, "SELECT value FROM items"); err == nil {
			_ = rows.Close()
		}
	}
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "nplus",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/nplus/main.go",
	})
}
