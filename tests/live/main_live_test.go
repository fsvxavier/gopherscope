//go:build live

// File main_live_test.go is the TestMain of the live module: it hands the run to ctr.Main, which starts Postgres and the slow server
// once for the package and terminates them when the tests end (ADR-0022 items 7 and 8).

package live

import (
	"os"
	"testing"

	"github.com/fsvxavier/gopherscope/tests/live/pkg/ctr"
)

// TestMain runs the live tests between the start and the stop of the containers.
func TestMain(m *testing.M) { os.Exit(ctr.Main(m)) }
