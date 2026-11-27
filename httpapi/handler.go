// File handler.go builds the http.Handler of the API from a Service and a Config: the store, the runner, the routes, and the two checks
// that wrap every response, the security headers and the origin check (RFC-0009 §4.2, §5 R6, R7). The limits are PRJ-09 §3.

package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/fsvxavier/gopherscope/report"
)

const (
	// defaultMaxSessions and defaultMaxStoreBytes are the store limits of PRJ-09 §3 (RFC-0012 §5 R6).
	// shortcut: fixed here until BE-F2-003 moves them to Limits with WithLimits, upgrade with that task.
	defaultMaxSessions   = 5
	defaultMaxStoreBytes = 64 << 20

	// maxBodyBytes bounds the body of POST /sessions (RFC-0009 §4.2 and the T1 body rules).
	maxBodyBytes = 4 << 10

	// contentSecurityPolicy lets a response load only what it carries itself (RFC-0009 §5 R6).
	contentSecurityPolicy = "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:"
)

// Config is what the handler needs besides the Service (RFC-0009 §4.1). BasePath is the public prefix (R3); Exporters are the report
// formats by extension, beyond the JSON that is always served; Logger receives the records of §8; Busy reports a session running in the
// process, and when it is nil the handler answers for its own sessions only.
type Config struct {
	BasePath  string
	Exporters map[string]report.Exporter
	Logger    *slog.Logger
	Busy      func() bool
}

// crossOrigin is the origin check of the standard library (RFC-0009 §10.1). Its zero value trusts no origin.
var crossOrigin = http.NewCrossOriginProtection()

// New returns the HTTP handler of the API over svc (RFC-0009 §4.1). It starts no goroutine: a session starts only with POST /sessions.
// Every response, including the errors, goes through securityHeaders and the origin check. New adds no authorizer: that is BE-F2-003.
func New(svc Service, cfg Config) http.Handler {
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	store := NewMemStore(defaultMaxSessions, defaultMaxStoreBytes)
	run := newRunner(svc, store, nil)
	if cfg.Busy == nil {
		cfg.Busy = run.running
	}
	run.busy = cfg.Busy
	a := &api{cfg: cfg, store: store, run: run}
	a.mux = a.routes()
	return securityHeaders(checkOrigin(a))
}

// running reports whether a session of this handler is running. It is the busy check when Config gives none.
func (r *runner) running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.cancels) > 0
}

// securityHeaders sets the headers of RFC-0009 §5 R6 on every response before the handler writes it.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		next.ServeHTTP(w, r)
	})
}

// checkOrigin refuses, with 403 unauthorized, a state-changing request that sameOrigin does not accept (RFC-0009 §5 R7).
func checkOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			writeError(w, http.StatusForbidden, codeUnauthorized, "cross-origin request refused")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sameOrigin reports whether r may change state. GET and HEAD always pass. A POST or DELETE passes when Sec-Fetch-Site is none or
// same-origin, when Origin names the host of Host, or when the request has neither header (curl and other non-browser clients).
// Cross-site and same-site requests fail (RFC-0009 §5 R7, T5).
func sameOrigin(r *http.Request) bool {
	return crossOrigin.Check(r) == nil
}
