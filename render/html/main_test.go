// File main_test.go fixes the build information that the appendix reads, so the golden files do not change with the module
// versions of the test binary.

package html

import (
	"os"
	"runtime/debug"
	"testing"
)

// TestMain replaces readBuildInfo for the whole package, so the appendix lists the same dependencies on every machine.
func TestMain(m *testing.M) {
	readBuildInfo = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Deps: []*debug.Module{{Path: "github.com/google/pprof", Version: "v0.0.0-fixo"}}}, true
	}
	os.Exit(m.Run())
}
