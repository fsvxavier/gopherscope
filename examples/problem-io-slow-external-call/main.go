// File main.go holds the problem-io-slow-external-call example (ADR-0021 item 2, RFC-0016 §3, ADR-0021 item 5): eighty requests to a
// server that answers late, with no deadline, so each goroutine waits on the network. The corrected version gives each request a deadline.

// Command problem-io-slow-external-call sends eighty requests to a local httptest server that answers late, runs one session of the library
// on them and prints the findings. With -fixed it runs the corrected version. With -record it writes report.json into the directory given,
// as RFC-0016 §5 R5 asks.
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

// requests is how many goroutines call the server; the library's extcall_min_goroutines is 50 (RFC-0007 §5 R1).
const requests = 80

// timeout bounds each request of the corrected version: far below the time the server takes to answer.
const timeout = 100 * time.Millisecond

// server returns a server that answers only when release is closed, or when the client has given up. It is closed by scenario after the
// window, which lets the defect's requests end.
func server(release <-chan struct{}) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
}

// fetch is the defect: one request with no deadline, which waits for the server for as long as it takes. The round trip goes through the
// transport directly, as the sample of internal/testprog does (RFC-0007 §3, ADR-0022).
func fetch(tr *http.Transport, url string) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		return
	}
	resp, err := tr.RoundTrip(req) // the report points here
	if err == nil {
		_ = resp.Body.Close()
	}
}

// fetchFixed is the corrected version of fetch: the request has a deadline, so its goroutine ends within timeout.
func fetchFixed(tr *http.Transport, url string) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return
	}
	if resp, err := tr.RoundTrip(req); err == nil {
		_ = resp.Body.Close()
	}
}

// scenario runs one session of the library with the defect or the corrected version, and returns its report. With the defect, the requests
// are in flight when the snapshot is taken; with -fixed, they have all ended before it. The requests end and the server is closed after the
// snapshot, so the test and the program end with none of them left. The test of the example calls it too, so the test and the program run
// the same code.
func scenario(fixed bool, lang string) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithLang(lang))
	if err != nil {
		return nil, err
	}
	release := make(chan struct{})
	srv := server(release)
	tr := &http.Transport{}
	var wg sync.WaitGroup
	for range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if fixed {
				fetchFixed(tr, srv.URL)
			} else {
				fetch(tr, srv.URL)
			}
		}()
	}
	if fixed {
		wg.Wait()
	} else {
		time.Sleep(200 * time.Millisecond) // every request is in flight before the snapshot
	}
	r, err := s.Run(context.Background(), collector.Recipe{Name: "problem-io-slow-external-call", Window: 2 * time.Second, Kinds: []report.Kind{report.KindGoroutine}})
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
