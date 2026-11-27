// File fiberv2.go holds the fiber v2 adapter (RFC-0009 §4.1, §5 R5, ADR-0002): Mount registers the prefix and its wildcard for every
// method, and hands the requests to the handler of the Scope through adaptor.HTTPHandler. It holds no rule of its own.

package gsfiberv2

import (
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"

	"github.com/fsvxavier/gopherscope"
)

// Mount serves the GopherScope under path on the fiber v2 router r (RFC-0009 §4.1). path starts with "/" and does not end with one.
// When r is a group, the public prefix is the group's prefix followed by path, which is the one the Scope strips and writes into the
// links (RFC-0009 §5 R3): fiber keeps that prefix in Group.Prefix, so the adapter reads it there. On the app, or on a router without that
// field, the public prefix is path alone. Mount registers path and path/* for every method, and the Scope answers the methods it uses
// and refuses the others (RFC-0009 §5 R5).
//
// Example: gsfiberv2.Mount(app.Group("/admin"), "/debug/gs", s) serves the page at /admin/debug/gs/.
func Mount(r fiber.Router, path string, s *gopherscope.Scope) {
	full := path
	if g, ok := r.(*fiber.Group); ok {
		full = g.Prefix + path
	}
	h := adaptor.HTTPHandler(s.HandlerAt(full))
	r.All(path, h)
	r.All(path+"/*", h)
}
