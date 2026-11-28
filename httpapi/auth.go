// File auth.go holds the authorizer check, the first middleware of the API: a request the authorizer refuses, or any request when no
// authorizer is configured, gets 403 before the mux and before the body is read (RFC-0012 §5 R1, ADR-0011).

package httpapi

import (
	"context"
	"errors"
	"net/http"
)

// errNoAuthorizer is the reason logged when Config has no Authorize: the API is closed by default.
var errNoAuthorizer = errors.New("no authorizer configured")

// actorKey is the context key of the actor that the authorizer named for the request.
type actorKey struct{}

// authorize returns the middleware that asks cfg.Authorize about each request (RFC-0012 §5 R1). A refusal, or a missing
// authorizer, answers 403 unauthorized with a fixed message; the reason goes to the log as gopherscope.denied (§8), never to the
// response. An allowed request continues with its actor in the context, read by actorFrom.
func authorize(cfg Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, err := check(cfg, r)
		if err != nil {
			cfg.Logger.Warn("gopherscope.denied", "reason", codeUnauthorized, "remote", r.RemoteAddr, "err", err.Error())
			notifyDenied(cfg, codeUnauthorized, r)
			writeError(w, http.StatusForbidden, codeUnauthorized, "not authorized")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), actorKey{}, actor)))
	})
}

// check asks the authorizer about r. It fails with errNoAuthorizer when the Config has none.
func check(cfg Config, r *http.Request) (string, error) {
	if cfg.Authorize == nil {
		return "", errNoAuthorizer
	}
	return cfg.Authorize(r)
}

// actorFrom returns the actor the authorizer named for the request, or "" when none did.
func actorFrom(ctx context.Context) string {
	a, _ := ctx.Value(actorKey{}).(string)
	return a
}

// denied answers a start that the API refuses for the reason code, with status and msg, and logs gopherscope.denied at Warn with the
// reason and the remote address (RFC-0012 §8). The response carries no more than the message.
func (a *api) denied(w http.ResponseWriter, r *http.Request, code string, status int, msg string) {
	a.cfg.Logger.Warn("gopherscope.denied", "reason", code, "remote", r.RemoteAddr)
	notifyDenied(a.cfg, code, r)
	writeError(w, status, code, msg)
}

// notifyDenied calls Config.OnDenied, when it is set, for a refused request. It is the one call that every refusal makes, so an observer
// sees each refusal once (RFC-0014 §4.1).
func notifyDenied(cfg Config, reason string, r *http.Request) {
	if cfg.OnDenied != nil {
		cfg.OnDenied(reason, r)
	}
}
