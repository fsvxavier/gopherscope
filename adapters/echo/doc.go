// File doc.go holds the package comment of the echo adapter (AGENTS.md §7.1, ADR-0002).

// Package gsecho serves the GopherScope under an echo v5 instance. Mount is the whole adapter: it registers the prefix and its wildcard
// on the instance, and hands the requests to the handler of the Scope (RFC-0009 §4.1, §5 R5). It is a satellite module (ADR-0017 §5), so
// echo is a dependency of this module only and not of the library. The echo v4 adapter is package gsechov4 in adapters/echov4 (RFC-0009 §10.1).
package gsecho
