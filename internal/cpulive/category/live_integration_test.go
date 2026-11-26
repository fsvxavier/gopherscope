//go:build integration

// File live_integration_test.go runs the jsonheavy, regexloop and logspam samples live (RFC-0004 §9 T2, T3, T5; PRJ-08 §3). It runs with
// -tags=integration.

package category

import (
	"testing"

	"github.com/fsvxavier/gopherscope/internal/cpulive"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/jsonheavy"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/logspam"
	_ "github.com/fsvxavier/gopherscope/internal/testprog/regexloop"
)

// TestJSONHeavyLive is T2: the encoding in the jsonheavy sample is reported at its marked line as cpu.serialization, and the corrected
// sample is not (R2, R7).
func TestJSONHeavyLive(t *testing.T) {
	cpulive.Case(t, "jsonheavy", "cpu.serialization")
}

// TestRegexLoopLive is T3: the compilation in the regexloop sample is reported at its marked line as cpu.regex_compile, and the corrected
// sample, which compiles once, is not (R3). The corrected sample must not fire cpu.gc_pressure either: it matches with a precompiled
// expression and MatchString, which allocates nothing (BE-F1-007, review M1 of PR #23).
func TestRegexLoopLive(t *testing.T) {
	cpulive.Case(t, "regexloop", "cpu.regex_compile")
}

// TestLogSpamLive is T5: the log line in the logspam sample is reported at its marked line as cpu.logging, and the corrected sample is
// not (R5).
func TestLogSpamLive(t *testing.T) {
	cpulive.Case(t, "logspam", "cpu.logging")
}
