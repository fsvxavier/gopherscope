// File gin.go holds the gin adapter (RFC-0009 §4.1, §5 R5, ADR-0002): Mount registers the prefix and its wildcard for every method,
// and hands the requests to the handler of the Scope through gin.WrapH. It holds no rule of its own.

package gsgin

import (
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/fsvxavier/gopherscope"
)

// Mount serves the GopherScope under path on the gin router r (RFC-0009 §4.1). path starts with "/" and does not end with one. When r
// is a group, the public prefix is the group's base path followed by path, which is the one the Scope strips and writes into the links
// (RFC-0009 §5 R3). The engine's base path is "/", so on the engine the public prefix is path alone; a router without BasePath is
// treated the same way. Mount registers path and path/*any for every method, and the Scope answers the methods it uses and refuses the
// others (RFC-0009 §5 R5).
//
// Example: gsgin.Mount(engine.Group("/admin"), "/debug/gs", s) serves the page at /admin/debug/gs/.
func Mount(r gin.IRouter, path string, s *gopherscope.Scope) {
	full := path
	if b, ok := r.(interface{ BasePath() string }); ok {
		full = strings.TrimSuffix(b.BasePath(), "/") + path
	}
	h := gin.WrapH(s.HandlerAt(full))
	r.Any(path, h)
	r.Any(path+"/*any", h)
}
