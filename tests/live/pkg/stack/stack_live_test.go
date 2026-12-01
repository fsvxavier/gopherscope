//go:build live

// File stack_live_test.go checks, with Docker, that a failed Up of examples/dashboards/compose.yaml leaves no container behind (ADR-0022
// item 9). It is not part of make live: it shares the project name and the ports with make live-dashboards, which runs it.

package stack

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// TestUpDeadlineLeavesNothing starts the real stack with a deadline too short for it and checks that Up fails and no container of the project
// stays (ADR-0022 item 9, review M1 of PR 101). It replaces the test that started the whole stack in 25 s of the 30 s of the package: here
// the stack never gets up. It runs from make live-dashboards, before cmd/up, because the project name and the ports are shared with it.
func TestUpDeadlineLeavesNothing(t *testing.T) {
	file, err := filepath.Abs("../../../../examples/dashboards/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := Available(context.Background()); err != nil {
		t.Skip(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	s, err := Up(ctx, file)
	if err == nil {
		down, cancelDown := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancelDown()
		_ = s.Down(down)
		t.Fatal("Up with a 4 s deadline returned no error: the stack cannot be up in 4 s")
	}
	n, rerr := Running(context.Background())
	if rerr != nil || n != 0 {
		t.Fatalf("after the failed Up, %d container(s) of the project remain (error %v); Up: %v", n, rerr, err)
	}
}
