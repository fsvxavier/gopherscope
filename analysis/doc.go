// File doc.go holds the package comment of analysis.

// Package analysis is pipeline stage 2 (normalization): it turns a raw pprof profile into a ProfileView with symbolized stacks and the user frame marked. It is the only package that imports github.com/google/pprof/profile (ADR-0003, ADR-0017); specified in RFC-0003.
package analysis
