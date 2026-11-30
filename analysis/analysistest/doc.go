// File doc.go holds the package comment of analysis/analysistest.

// Package analysistest builds synthetic pprof profiles for the tests of the detectors. A detector package cannot import
// github.com/google/pprof/profile (ADR-0003, ADR-0007: only analysis may), so the fixtures are encoded here, under analysis.
// It is test support, not part of the analysis pipeline (ADR-0017).
package analysistest
