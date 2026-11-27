// File main.go holds the problem-io-n-plus-one example (ADR-0021 item 2, RFC-0016 §3, ADR-0021 item 5): a list that makes one query per item
// in a loop, against an in-process database of pkg/sqltest, where each query spends its time on the CPU. The corrected version makes one
// query and works on the rows in its own code, and runs with -fixed.

// Command problem-io-n-plus-one lists items with one query each, runs one CPU session of the library on the loop and prints the findings.
// With -fixed it runs the corrected version. With -record it writes report.json into the directory given, as RFC-0016 §5 R5 asks.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/pkg/sqltest"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// items is the number of rows of the list; the loop makes one query for each. work is the CPU time that each query spends in the driver.
const (
	items = 50
	work  = time.Millisecond
)

// passes is how many times the service works over the rows of a round: enough CPU in its own code for the driver's share to stay small.
const passes = 10000

// table is the data the service works on: the rows of one query are read into it, and it is summed passes times.
var table = func() []int64 {
	out := make([]int64, 4096)
	for i := range out {
		out[i] = int64(i)
	}
	return out
}()

// sink is the result of the service's work: each round starts from it, so the compiler cannot drop the work.
var sink int64

// open returns the database of the example: an in-process driver of pkg/sqltest, which spends work on the CPU in each query and uses no
// network.
func open() *sqltest.DB {
	db, err := sqltest.Open(sqltest.Options{Work: work})
	if err != nil {
		panic("problem-io-n-plus-one: " + err.Error())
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

// listOrders is the defect: it calls getItem once for each item, in a loop. The call is the line the report points to.
func listOrders(ctx context.Context, db *sqltest.DB) error {
	for id := 0; id < items; id++ {
		if err := getItem(ctx, db, id); err != nil {
			return err
		}
	}
	return nil
}

// loadAll makes the one query of the corrected version and reads its rows; the driver returns the one value.
func loadAll(ctx context.Context, db *sqltest.DB) int64 {
	rows, err := db.QueryContext(ctx, "SELECT value FROM items")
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

// process is the service's own work on the table: a sum of squares, repeated passes times, which is CPU in the program's code. It starts
// from seed, the result of the round before.
func process(seed int64) int64 {
	sum := seed
	for pass := 0; pass < passes; pass++ {
		for _, v := range table {
			sum += v*v + int64(pass)
		}
	}
	return sum
}

// scenario runs one session of two seconds on the loop of the defect or on the corrected rounds, and returns its report. The worker stops
// when the window ends and is waited for, so the test and the program end with none of it left. The test of the example calls it too, so
// the test and the program run the same code.
func scenario(fixed bool, lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang))
	if err != nil {
		return nil, err
	}
	db := open()
	defer func() { _ = db.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			if fixed {
				_ = loadAll(ctx, db)
				sink = process(sink)
			} else {
				_ = listOrders(ctx, db)
			}
		}
	}()
	r, err := s.Run(context.Background(), collector.Recipe{Name: "problem-io-n-plus-one", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
	cancel()
	<-done
	return r, err
}

func main() {
	fixed := flag.Bool("fixed", false, "run the corrected version")
	record := flag.String("record", "", "write report.json into this directory and exit")
	lang := flag.String("lang", "en-US", "language of the text: en-US or pt-BR")
	flag.Parse()
	r, err := scenario(*fixed, *lang)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *record != "" {
		if err := exampletest.Record(*record, r); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	for _, f := range r.Findings {
		fmt.Printf("%s %s\n", f.Code, exampletest.Where(f))
	}
}
