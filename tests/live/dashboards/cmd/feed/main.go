// File main.go runs the continuous synthetic feed of the live dashboards test (RFC-0017 §9 T9). The make target live-dashboards starts it in
// the background after cmd/up, waits for its ready file, runs the tests while it keeps sending, and stops it with SIGTERM before cmd/down.
// It exits with 0 after a stop signal and 1 when the feed does not start or does not get ready in time.

// Command feed runs the continuous synthetic feed of the live dashboards test, for make live-dashboards.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/fsvxavier/gopherscope/tests/live/dashboards/feed"
)

// readyTimeout bounds the wait for the gates of the feed: the first collector flushes (15 s each), the rate windows and the ingestion take
// about a minute (measured, RFC-0017 §10.1 2026-12-01).
const readyTimeout = 240 * time.Second

func main() {
	os.Exit(run())
}

// run sends the feed until SIGINT or SIGTERM and returns the exit code. The file of -ready is created when the feed is ready.
func run() int {
	ready := flag.String("ready", "", "file created when the backends hold the feed and every rate has points")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := feed.Run(ctx, feed.Options{
		ReadyTimeout: readyTimeout,
		Ready: func() {
			fmt.Fprintln(os.Stderr, "live: feed pronto")
			if *ready == "" {
				return
			}
			if err := os.WriteFile(*ready, []byte("ready\n"), 0o600); err != nil {
				fmt.Fprintln(os.Stderr, "live: arquivo de pronto: "+err.Error())
			}
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "live: feed sintético: "+err.Error())
		return 1
	}
	return 0
}
