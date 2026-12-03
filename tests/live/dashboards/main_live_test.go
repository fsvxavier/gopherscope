//go:build live

// File main_live_test.go holds the helpers of the live tests of the dashboards. The stack is not started here: cmd/up starts it and cmd/down
// removes it (make live-dashboards), so each test package stays under -timeout 30s and the tests only read the backends.

package dashboards

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/tests/live/pkg/stack"
)

// client is the one HTTP client of the tests; it reaches the backends only through tests/live/pkg/stack (AGENTS.md §3).
var client = stack.NewClient()

// skipWithoutStack skips t with the reason when the stack does not answer, and fails it with LIVE_REQUIRED=1 (ADR-0022 item 8). The stack is
// started by make live-dashboards; a run of go test by hand without it skips here.
func skipWithoutStack(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Reachable(ctx); err != nil {
		msg := "Docker indisponível ou stack fora do ar (make live-dashboards sobe a stack): " + err.Error()
		if os.Getenv("LIVE_REQUIRED") == "1" {
			t.Fatal("LIVE_REQUIRED=1: " + msg)
		}
		t.Skip(msg)
	}
}

// pollCtx returns the context of the repeated queries of a test: the budget of pollBudget, which respects t.Deadline().
func pollCtx(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	dl, ok := t.Deadline()
	return context.WithTimeout(context.Background(), pollBudget(time.Until(dl), ok))
}
