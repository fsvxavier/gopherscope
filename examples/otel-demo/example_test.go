// File example_test.go holds the test of the commands of README.md of the otel-demo example (RFC-0016 §5 R6, §9 T4). The invariants of
// the demonstration are in demo_test.go.

package main

import (
	"testing"

	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
