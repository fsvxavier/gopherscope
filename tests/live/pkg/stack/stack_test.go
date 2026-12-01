// File stack_test.go holds the tests of the stack wrapper that need no Docker: the error path of Up, which must fail before any
// container starts when the compose file does not exist (ADR-0022 item 8).

package stack

import (
	"context"
	"path/filepath"
	"testing"
)

// TestUpMissingFile checks that Up returns an error, and no stack, for a compose file that does not exist.
func TestUpMissingFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-compose.yaml")
	s, err := Up(context.Background(), missing)
	if err == nil {
		_ = s.Down(context.Background())
		t.Fatalf("Up(%q) = nil error; want an error for a missing compose file", missing)
	}
	if s != nil {
		t.Fatalf("Up returned a stack with error %v; want nil", err)
	}
}
