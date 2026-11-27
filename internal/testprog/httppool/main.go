// File main.go holds the http-pool sample: the defective version shares one connection per host among 30 goroutines, so 29 of them
// wait for a connection in the transport. The corrected version lets each goroutine have its own connection.

package httppool

import (
	"context"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// goroutines is the number of concurrent requests: above io.pool_min_waiters (10).
const goroutines = 30

// answer is how long the server takes to respond, so that the waiters stay in the pool for the whole window.
const answer = 5 * time.Second

// server returns a server that answers after answer. It is not closed, for the reason of slowhttp.
func server() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(answer):
		case <-r.Context().Done():
		}
	}))
}

// run is the defective version: the transport keeps at most one connection to the host, and each goroutine waits for it. The
// client is srv.Client() with its transport replaced, so no http.Client literal is needed (see goleakhttp, r6).
func run(ctx context.Context) {
	srv := server()
	client := srv.Client()
	client.Transport = &http.Transport{MaxConnsPerHost: 1}
	for i := 0; i < goroutines; i++ {
		go func() {
			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
			if err != nil {
				return
			}
			resp, err := client.Do(req) // gopherscope:expect io.conn_pool_starvation
			if err == nil {
				_ = resp.Body.Close()
			}
		}()
	}
	<-ctx.Done()
}

// fixed is the corrected version: the limit is raised to one connection per goroutine, so no goroutine waits for a connection.
func fixed(ctx context.Context) {
	srv := server()
	client := srv.Client()
	client.Transport = &http.Transport{MaxConnsPerHost: goroutines}
	for i := 0; i < goroutines; i++ {
		go func() {
			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
			if err != nil {
				return
			}
			if resp, err := client.Do(req); err == nil {
				_ = resp.Body.Close()
			}
		}()
	}
	<-ctx.Done()
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "httppool",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/httppool/main.go",
	})
}
