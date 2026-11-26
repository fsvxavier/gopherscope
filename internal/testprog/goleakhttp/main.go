// File main.go holds the goleak-http sample: the defective version calls a server that never answers, with no deadline, so each
// goroutine waits on the network. The runtime profile does not see that wait (ADR-0008 §2), so only the growth between portraits
// finds it. The corrected version gives each request a timeout.

package goleakhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// step is the period between two requests; 10 ms gives about 200 waiting goroutines in a 2 s window.
const step = 10 * time.Millisecond

// timeout bounds each request of the corrected version: it is far above the time the sample takes to answer, which is never.
const timeout = 100 * time.Millisecond

// server returns a server whose handler waits until the client gives up. It never answers before that, so a request without a
// deadline waits for good. It is not closed: a closed server waits for its handlers, which here never end on their own.
func server() *httptest.Server {
	release := make(chan struct{})
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
}

// run is the defective version: each goroutine waits on a request with no deadline. The client is the loopback client of httptest:
// the outbound-HTTP check of the architecture test (r6) matches http.Get, http.Post, http.Client and http.DefaultClient, and does not
// match it. Whether internal/testprog is exempt from r6 is an owner decision, not made here.
func run(ctx context.Context) {
	srv := server()
	client := srv.Client()
	for ctx.Err() == nil {
		go func() {
			resp, err := client.Get(srv.URL) // gopherscope:expect conc.goroutine_leak
			if err == nil {
				_ = resp.Body.Close()
			}
		}()
		time.Sleep(step)
	}
}

// fixed is the corrected version: each request has a deadline, so its goroutine ends in 100 ms.
func fixed(ctx context.Context) {
	srv := server()
	client := srv.Client()
	for ctx.Err() == nil {
		go func() {
			rctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			req, err := http.NewRequestWithContext(rctx, http.MethodGet, srv.URL, nil)
			if err != nil {
				return
			}
			if resp, err := client.Do(req); err == nil {
				_ = resp.Body.Close()
			}
		}()
		time.Sleep(step)
	}
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "goleak-http",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/goleakhttp/main.go",
	})
}
