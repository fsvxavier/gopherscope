// File main.go holds the slow HTTP server of the live tests. A request names its delay in the query (?delay=<duration>), and the server
// answers after that delay or when the client goes away. The delay is capped at maxDelay, so that a mistaken test cannot hold a
// connection for long (ADR-0022 item 5).

package main

import (
	"log"
	"net/http"
	"time"
)

// maxDelay is the longest answer the server gives: above the 5 s of the samples and below the 30 s timeout of a test run.
const maxDelay = 10 * time.Second

// readHeaderTimeout bounds how long a client may take to send its headers.
const readHeaderTimeout = 5 * time.Second

// main listens on port 8080 and serves until the container stops.
func main() {
	srv := &http.Server{Addr: ":8080", Handler: http.HandlerFunc(handle), ReadHeaderTimeout: readHeaderTimeout}
	log.Fatal(srv.ListenAndServe())
}

// handle answers after the delay of the request. A missing delay, a negative one, or one above maxDelay gives 400 and no wait.
func handle(w http.ResponseWriter, r *http.Request) {
	d, err := time.ParseDuration(r.URL.Query().Get("delay"))
	if err != nil || d < 0 || d > maxDelay {
		http.Error(w, "delay: want a duration from 0 to 10s", http.StatusBadRequest)
		return
	}
	select {
	case <-time.After(d):
		_, _ = w.Write([]byte("ok"))
	case <-r.Context().Done():
	}
}
