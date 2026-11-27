// File fasthttp.go holds the fasthttp adapter (RFC-0009 §4.1, §5 R5, ADR-0002): Handler answers the requests under the prefix through
// the net/http handler of the Scope, and leaves every other path to the composer of the server.

package gsfasthttp

import (
	"strings"

	"github.com/valyala/fasthttp"
	"github.com/valyala/fasthttp/fasthttpadaptor"

	"github.com/fsvxavier/gopherscope"
)

// Handler serves the GopherScope under path as a fasthttp request handler (RFC-0009 §4.1). path starts with "/" and does not end with one.
// A request whose path is path or starts with path+"/" goes to the handler of the Scope, which strips the prefix and writes it into the
// links (RFC-0009 §5 R3). Any other path gets the 404 of fasthttp, not the JSON of the API, so a composer that mounts other routes on
// the same server decides about them: fasthttp has no router to do it here.
//
// Example: server := &fasthttp.Server{Handler: gsfasthttp.Handler("/debug/gs", s)} serves the page at /debug/gs/.
func Handler(path string, s *gopherscope.Scope) fasthttp.RequestHandler {
	inner := fasthttpadaptor.NewFastHTTPHandler(s.HandlerAt(path))
	return func(ctx *fasthttp.RequestCtx) {
		p := string(ctx.Path())
		if p != path && !strings.HasPrefix(p, path+"/") {
			ctx.NotFound()
			return
		}
		inner(ctx)
	}
}
