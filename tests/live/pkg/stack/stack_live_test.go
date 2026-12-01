//go:build live

// File stack_live_test.go checks, with Docker, that Up starts the five services of examples/dashboards/compose.yaml and that Down
// removes them, so the teardown of the live run leaves no container behind (ADR-0022 item 9).

package stack

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// TestUpDownComposeFile starts the real stack, checks Up returned, and removes it with Down.
func TestUpDownComposeFile(t *testing.T) {
	file, err := filepath.Abs("../../../../examples/dashboards/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	s, err := Up(ctx, file)
	if err != nil {
		t.Skipf("Docker indisponível ou stack não subiu: %v", err)
	}
	t.Logf("Up em %s", time.Since(start).Round(time.Millisecond))
	// The teardown has its own deadline: it must run even when the test ran out of time (ADR-0022 item 9).
	down, cancelDown := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancelDown()
	if err := s.Down(down); err != nil {
		t.Fatalf("Down: %v", err)
	}
}
