//go:build live

// File main_live_test.go holds TestMain of the live tests of the dashboards: it starts the stack, waits until Loki answers /ready, sends
// the synthetic feed, runs the tests, and removes the stack even when a test failed (ADR-0022 items 8 and 9).

package dashboards

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/tests/live/pkg/stack"
)

// composeFile is the compose file of RFC-0017 §4.4, relative to this package.
const composeFile = "../../../examples/dashboards/compose.yaml"

// startupDeadline bounds the start of the stack and the wait for Loki (RFC-0017 §10.1, 2026-11-30: Loki answers /ready after about 100 s).
const startupDeadline = 240 * time.Second

// stackErr is the error of the start, or nil when the stack runs; the tests skip with it (ADR-0022 item 8).
var stackErr error

var client = stack.NewClient()

// TestMain starts the stack, waits for Loki, sends the synthetic feed and runs the tests. Without Docker, the tests skip with the reason,
// and with LIVE_REQUIRED=1 the run fails.
func TestMain(m *testing.M) {
	os.Exit(run(m))
}

// run is TestMain without the os.Exit, so that the deferred teardown runs before the process ends.
func run(m *testing.M) int {
	file, err := filepath.Abs(composeFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "live: "+err.Error())
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), startupDeadline)
	defer cancel()
	s, err := stack.Up(ctx, file)
	if err != nil {
		if os.Getenv("LIVE_REQUIRED") == "1" {
			fmt.Fprintln(os.Stderr, "LIVE_REQUIRED=1: Docker indisponível: "+err.Error())
			return 1
		}
		fmt.Fprintln(os.Stderr, "live: Docker indisponível: "+err.Error())
		stackErr = err
		return m.Run()
	}
	// The teardown has its own deadline: it runs even when the start ran out of time (ADR-0022 item 9).
	defer teardown(s)
	if err := waitLoki(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "live: "+err.Error())
		return 1
	}
	if err := sendFeed(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "live: feed sintético: "+err.Error())
		return 1
	}
	return m.Run()
}

// teardown removes the stack with a deadline of its own.
func teardown(s *stack.Stack) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := s.Down(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "live: derrubar a stack: "+err.Error())
	}
}

// waitLoki polls GET /ready of Loki until it answers 200 or ctx ends. It is a readiness poll, not a sleep: Loki has no healthcheck in
// the compose file (RFC-0017 §10.1, 2026-11-30).
func waitLoki(ctx context.Context) error {
	return poll(ctx, func() (bool, error) {
		status, err := client.LokiReady(ctx)
		return err == nil && status == 200, nil
	})
}

// poll calls check every second until it returns true, the deadline of ctx ends, or check returns an error. It is the one place the
// live tests wait for an ingestion: a repeated query with a deadline, never a fixed sleep (RFC-0017 §9 T9 to T14, AGENTS.md §2).
func poll(ctx context.Context, check func() (bool, error)) error {
	for {
		ok, err := check()
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("prazo esgotado: %w", ctx.Err())
		case <-time.After(time.Second):
		}
	}
}

// skipWithoutStack skips t with the reason of the start when there is no stack (ADR-0022 item 8).
func skipWithoutStack(t *testing.T) {
	t.Helper()
	if stackErr != nil {
		t.Skip("Docker indisponível: " + stackErr.Error())
	}
}
