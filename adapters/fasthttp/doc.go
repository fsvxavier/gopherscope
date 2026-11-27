// File doc.go holds the package comment of the fasthttp adapter (AGENTS.md §7.1, ADR-0002).

// Package gsfasthttp serves the GopherScope as a fasthttp request handler. Handler is the whole adapter: it answers the requests under
// the prefix through fasthttpadaptor.NewFastHTTPHandler and the handler of the Scope, and leaves the rest to the composer (RFC-0009 §4.1,
// §5 R5). fasthttp has no router, so the prefix is compared by hand. It is a satellite module (ADR-0017 §5), so fasthttp is a dependency
// of this module only and not of the library.
package gsfasthttp
