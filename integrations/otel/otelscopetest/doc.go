// File doc.go holds the package comment of the test helper of the otelscope module (RFC-0014 T7). It is imported by tests only.

// Package otelscopetest holds the helper of the catalogue test of package otelscope (RFC-0014 §9 T7). It takes names as strings, so it
// imports no SDK: the test converts the records of the SDK itself (ADR-0016).
package otelscopetest
