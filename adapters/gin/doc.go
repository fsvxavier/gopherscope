// File doc.go holds the package comment of the gin adapter (AGENTS.md §7.1, ADR-0002).

// Package gsgin serves the GopherScope under a gin router. Mount is the whole adapter: it registers the prefix and its wildcard on the
// router, and hands the requests to the handler of the Scope (RFC-0009 §4.1, §5 R5). It is a satellite module (ADR-0017 §5), so gin
// is a dependency of this module only and not of the library.
package gsgin
