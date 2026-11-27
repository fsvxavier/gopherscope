// File main.go holds the slow-http sample: the defective version calls a server that answers after 5 s, with no deadline, so 80
// goroutines wait on the network under the HTTP round trip. The corrected version gives each request a timeout of 100 ms, so the
// goroutines end before the window does.

package slowhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// goroutines is the number of concurrent requests: above io.extcall_min_goroutines (50), so R1 fires on the defective version.
const goroutines = 80

// answer is how long the server takes to respond: longer than the window of a collection (at most 2 s).
const answer = 5 * time.Second

// timeout bounds each request of the corrected version: far below answer, so the goroutines end in 100 ms.
const timeout = 100 * time.Millisecond

// server returns a server that answers after answer, or when the client has given up. It is not closed: a closed server waits for its
// handlers, which end on their own after answer.
func server() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(answer):
		case <-r.Context().Done():
		}
	}))
}

// run is the defective version in process: it calls its own server, with no deadline on any request.
func run(ctx context.Context) {
	RunURL(ctx, server().URL)
}

// fixed is the corrected version in process: it calls its own server, with a deadline on each request.
func fixed(ctx context.Context) {
	FixedURL(ctx, server().URL)
}

// RunURL is the defective version against url: each goroutine waits on a request with no deadline. It returns when ctx ends. The
// requests go through an http.Transport directly: the frames of RoundTrip are the ones the httpclient catalog reads, and r6 forbids the
// http.Client literal outside cmd/gopherscope/pkg/httpclient (ADR-0022, RFC-0007 §3).
func RunURL(ctx context.Context, url string) {
	tr := &http.Transport{}
	for i := 0; i < goroutines; i++ {
		go func() {
			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
			if err != nil {
				return
			}
			resp, err := tr.RoundTrip(req) // gopherscope:expect io.slow_external_call
			if err == nil {
				_ = resp.Body.Close()
			}
		}()
	}
	<-ctx.Done()
}

// FixedURL is the corrected version against url: each request has a deadline of 100 ms, so its goroutine ends before the window does.
// It returns when ctx ends.
func FixedURL(ctx context.Context, url string) {
	tr := &http.Transport{}
	for i := 0; i < goroutines; i++ {
		go func() {
			rctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			req, err := http.NewRequestWithContext(rctx, http.MethodGet, url, nil)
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
		Name:   "slowhttp",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/slowhttp/main.go",
	})
}
