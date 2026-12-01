// File stack_test.go holds the tests of the stack wrapper that need no Docker: the padding of trace ids (RFC-0017 T12) and the error path
// of Up, which must fail before any container starts when the compose file does not exist (ADR-0022 item 8).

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

// TestPadTraceID checks the padding of the trace ids that the search of Tempo returns without their leading zeros (RFC-0017 T12).
func TestPadTraceID(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"31 digits get one zero", "7edb2d8614725a8fcc9877f49f6326a", "07edb2d8614725a8fcc9877f49f6326a"},
		{"32 digits stay", "07edb2d8614725a8fcc9877f49f6326a", "07edb2d8614725a8fcc9877f49f6326a"},
		{"30 digits get two zeros", "edb2d8614725a8fcc9877f49f6326a", "00edb2d8614725a8fcc9877f49f6326a"},
		{"empty becomes 32 zeros", "", "00000000000000000000000000000000"},
		{"more than 32 stay", "1" + "07edb2d8614725a8fcc9877f49f6326a", "107edb2d8614725a8fcc9877f49f6326a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := PadTraceID(tt.in)
			if got != tt.want {
				t.Errorf("PadTraceID(%q) = %q; want %q", tt.in, got, tt.want)
			}
		})
	}
}
