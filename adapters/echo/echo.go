// File echo.go holds the echo adapter (echo v5; RFC-0009 §4.1, §5 R5, ADR-0002): Mount registers the prefix and its wildcard for every
// method, and hands the requests to the handler of the Scope through echo.WrapHandler. It holds no rule of its own.

package gsecho

import (
	"github.com/labstack/echo/v5"

	"github.com/fsvxavier/gopherscope"
)

// Mount serves the GopherScope under path on the echo instance e (RFC-0009 §4.1). path starts with "/" and does not end with one; it is
// the public prefix the Scope strips and writes into the links (RFC-0009 §5 R3). Mount registers path and path/* for every method, and the
// Scope answers the methods it uses and refuses the others (RFC-0009 §5 R5). echo v4 is not covered here: its adapter waits for the
// owner's answer (RFC-0009 §10.1).
//
// Example: gsecho.Mount(e, "/debug/gs", s) serves the page at /debug/gs/.
func Mount(e *echo.Echo, path string, s *gopherscope.Scope) {
	h := echo.WrapHandler(s.HandlerAt(path))
	e.Any(path, h)
	e.Any(path+"/*", h)
}
