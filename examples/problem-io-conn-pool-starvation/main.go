// File main.go holds the problem-io-conn-pool-starvation example (ADR-0021 item 2, RFC-0016 §3, ADR-0021 item 5): thirty requests share one
// connection to a host, so twenty-nine of them wait in the transport for it. The corrected version lets each request have its own
// connection, and runs with -fixed.

// Command problem-io-conn-pool-starvation sends thirty requests through a transport that keeps one connection to a local httptest server,
// runs one session of the library on them and prints the findings. With -fixed it runs the corrected version. With -record it writes
// report.json into the directory given, as RFC-0016 §5 R5 asks.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// requests is how many goroutines send through the transport; io.pool_min_waiters is 10 (RFC-0007 §5 R2).
const requests = 30

// server returns a server that answers only when release is closed, or when the client has given up, so every request stays in flight
// until scenario ends the window.
func server(release <-chan struct{}) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
}

// fetch sends one request through tr and waits for its response. The round trip is the line the report points to.
func fetch(tr *http.Transport, url string) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		return
	}
	resp, err := tr.RoundTrip(req)
	if err == nil {
		_ = resp.Body.Close()
	}
}

// scenario runs one session of the library with the defect or the corrected version, and returns its report. The defect's transport
// keeps one connection to the host; the corrected one keeps one for each request. In both, the requests are in flight when the snapshot is
// taken, and the server answers after the snapshot, so the test and the program end with none of them left. The test of the example calls
// it too, so the test and the program run the same code.
func scenario(fixed bool, lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang))
	if err != nil {
		return nil, err
	}
	release := make(chan struct{})
	srv := server(release)
	tr := &http.Transport{MaxConnsPerHost: 1}
	if fixed {
		tr = &http.Transport{MaxConnsPerHost: requests}
	}
	var wg sync.WaitGroup
	for range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fetch(tr, srv.URL)
		}()
	}
	time.Sleep(200 * time.Millisecond) // the requests are in flight, and the ones behind the connection are in the pool, before the snapshot
	r, err := s.Run(context.Background(), collector.Recipe{Name: "problem-io-conn-pool-starvation", Window: 2 * time.Second, Kinds: []report.Kind{report.KindGoroutine}})
	close(release)
	wg.Wait()
	tr.CloseIdleConnections()
	srv.Close()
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
