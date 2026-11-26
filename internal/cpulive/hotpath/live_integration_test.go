//go:build integration

// File live_integration_test.go runs the hotpath and busyloop samples live (RFC-0004 §9 T1, T6; PRJ-08 §3). It runs with -tags=integration.

package hotpath

import (
	"testing"

	"github.com/fsvxavier/gopherscope/internal/cpulive"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/busyloop"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/hotpath"
)

// TestHotPathLive is T1: the loop of the hotpath sample is reported at its marked line, and the corrected sample is not.
func TestHotPathLive(t *testing.T) {
	cpulive.Case(t, "hotpath", "cpu.hot_path")
}

// TestBusyLoopLive is T6: the busy loop of the busyloop sample is reported at its marked line, and the corrected sample is not.
func TestBusyLoopLive(t *testing.T) {
	cpulive.Case(t, "busyloop", "cpu.busy_loop")
}
