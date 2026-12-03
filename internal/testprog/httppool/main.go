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

// run is the defective version in process: it calls its own server through a transport with one connection per host.
func run(ctx context.Context) {
	RunURL(ctx, server().URL)
}

// fixed is the corrected version in process: it calls its own server through a transport with one connection per goroutine.
func fixed(ctx context.Context) {
	FixedURL(ctx, server().URL)
}

// RunURL is the defective version against url: the transport keeps at most one connection to the host, and each goroutine waits for
// it. It returns when ctx ends. The requests go through the transport's RoundTrip, for the reason of slowhttp.RunURL.
func RunURL(ctx context.Context, url string) {
	tr := &http.Transport{MaxConnsPerHost: 1}
	for i := 0; i < goroutines; i++ {
		go func() {
			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
			if err != nil {
				return
			}
			resp, err := tr.RoundTrip(req) // gopherscope:expect io.conn_pool_starvation
			if err == nil {
				_ = resp.Body.Close()
			}
		}()
	}
	<-ctx.Done()
}

// FixedURL is the corrected version against url: the limit is raised to one connection per goroutine, so no goroutine waits for a
// connection. It returns when ctx ends.
func FixedURL(ctx context.Context, url string) {
	tr := &http.Transport{MaxConnsPerHost: goroutines}
	for i := 0; i < goroutines; i++ {
		go func() {
			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
			if err != nil {
				return
			}
			if resp, err := tr.RoundTrip(req); err == nil {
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
