// File demo_io.go holds the I/O loads of the demonstration (RFC-0017 §5 R9): one function per code, copied from the problem-io-* examples
// (RFC-0016 §3, ADR-0021 item 5). The database is the in-process driver of pkg/sqltest and the server is httptest, as in those examples. The
// defect stays in package main (ADR-0021 item 4). Each load runs until its context ends and releases what it kept before it returns.

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"

	"github.com/fsvxavier/gopherscope/pkg/sqltest"
)

// demoItems is the number of rows that demoListOrders visits, one query each; demoQueryWork is the CPU time that each query spends in the
// driver (problem-io-n-plus-one).
const (
	demoItems     = 50
	demoQueryWork = time.Millisecond
)

// demoGetItem makes one query for one item.
func demoGetItem(ctx context.Context, db *sqltest.DB, id int) error {
	rows, err := db.QueryContext(ctx, "SELECT value FROM items WHERE id = ?", id)
	if err != nil {
		return err
	}
	return rows.Close()
}

// demoListOrders calls demoGetItem once for each item, in a loop: the defect of n+1 queries. The call is the line the report points to.
func demoListOrders(ctx context.Context, db *sqltest.DB) error {
	for id := 0; id < demoItems; id++ {
		if err := demoGetItem(ctx, db, id); err != nil { // gopherscope:expect io.n_plus_one
			return err
		}
	}
	return nil
}

// demoNPlusOne lists the items with one query each, over and over, until ctx ends, and closes its database when it ends.
func demoNPlusOne(ctx context.Context, done func()) {
	defer done()
	db, err := sqltest.Open(sqltest.Options{Work: demoQueryWork})
	if err != nil {
		return
	}
	defer func() { _ = db.Close() }()
	for ctx.Err() == nil {
		if err := demoListOrders(ctx, db); err != nil {
			return
		}
	}
}

// demoPooledRequests is how many goroutines send through the transport of demoConnPool; the transport keeps one connection (problem-io-conn-pool-starvation).
const demoPooledRequests = 30

// demoServer returns a server that answers only when release is closed, or when the client has given up.
func demoServer(release <-chan struct{}) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
}

// demoFetchPooled sends one request through tr and waits for its response. The round trip is the line the report points to.
func demoFetchPooled(tr *http.Transport, url string) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		return
	}
	resp, err := tr.RoundTrip(req) // gopherscope:expect io.conn_pool_starvation
	if err == nil {
		_ = resp.Body.Close()
	}
}

// demoConnPool sends demoPooledRequests requests through a transport that keeps one connection to the server, so all but one of them wait in
// the transport. They stay in flight until ctx ends; then the server answers them and closes (problem-io-conn-pool-starvation).
func demoConnPool(ctx context.Context, done func()) {
	defer done()
	release := make(chan struct{})
	srv := demoServer(release)
	tr := &http.Transport{MaxConnsPerHost: 1}
	var wg sync.WaitGroup
	for range demoPooledRequests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			demoFetchPooled(tr, srv.URL)
		}()
	}
	<-ctx.Done()
	close(release)
	wg.Wait()
	tr.CloseIdleConnections()
	srv.Close()
}

// demoSlowRequests is how many goroutines call the server of demoSlowCall; the library's extcall_min_goroutines is 50 (RFC-0007 §5 R1).
const demoSlowRequests = 80

// demoFetchSlow sends one request with no deadline, which waits for the server for as long as it takes (problem-io-slow-external-call).
func demoFetchSlow(tr *http.Transport, url string) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		return
	}
	resp, err := tr.RoundTrip(req) // gopherscope:expect io.slow_external_call
	if err == nil {
		_ = resp.Body.Close()
	}
}

// demoSlowCall sends demoSlowRequests requests with no deadline to a server that answers late. They are in flight until ctx ends; then the
// server answers them and closes, so no goroutine of the load outlives the session.
func demoSlowCall(ctx context.Context, done func()) {
	defer done()
	release := make(chan struct{})
	srv := demoServer(release)
	tr := &http.Transport{}
	var wg sync.WaitGroup
	for range demoSlowRequests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			demoFetchSlow(tr, srv.URL)
		}()
	}
	<-ctx.Done()
	close(release)
	wg.Wait()
	tr.CloseIdleConnections()
	srv.Close()
}
