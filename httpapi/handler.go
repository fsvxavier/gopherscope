// File handler.go builds the http.Handler of the API from a Service and a Config: the store, the runner, the routes, and the checks that
// wrap every response: the security headers, the authorizer and the origin check (RFC-0009 §4.2, §5 R6, R7; RFC-0012 §5 R1). The
// limits come in Config from the root package, where they are set (RFC-0012 §3, PRJ-09 §3).

package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/fsvxavier/gopherscope/render/html"
	"github.com/fsvxavier/gopherscope/report"
)

const (
	// maxBodyBytes bounds the body of POST /sessions (RFC-0009 §4.2 and the T1 body rules).
	maxBodyBytes = 4 << 10
)

// contentSecurityPolicy lets a response load only what it carries itself (RFC-0009 §5 R6). The page's inline style and script are
// admitted by their own digests (RFC-0010 §7), so no 'unsafe-inline' is needed.
var contentSecurityPolicy = "default-src 'none'; style-src " + html.StyleSource() + "; script-src " + html.ScriptSource()

// Config is what the handler needs besides the Service (RFC-0009 §4.1). BasePath is the public prefix (R3); Exporters are the report
// formats by extension, beyond the JSON that is always served; Logger receives the records of RFC-0012 §8; Busy reports a session
// running in the process, and when it is nil the handler answers for its own sessions only.
type Config struct {
	BasePath  string
	Exporters map[string]report.Exporter
	Logger    *slog.Logger
	// OnDenied, when set, is called once for each request the API refuses: with the reason (unauthorized, busy or rate_limited) and
	// the request. It does not change the response (RFC-0014 §4.1 EventDenied).
	OnDenied func(reason string, r *http.Request)
	Busy     func() bool
	// LastEnd, when set, returns the end of the last session that ran outside this API, such as one of the automatic trigger; the zero
	// time means none. The interval of MinInterval counts from the later of it and the last session of the API (RFC-0012 §5 R2).
	LastEnd func() time.Time
	// Lang is the language of the report page (RFC-0010 R6): "pt-BR", "en-US" or "es-ES" (html.Langs); empty means pt-BR.
	Lang string

	// TrustProxy lets basePath read X-Forwarded-Prefix (RFC-0009 §5 R3). It is off by default: without a proxy in front of the API the
	// header is forged by whoever sends the request.
	TrustProxy bool

	// Store keeps the sessions. It is required: New panics without it, because a handler with no store is a programming error. The
	// root package builds it from its Limits, so one Scope has one store.
	Store Store

	// Authorize decides each request (RFC-0012 §5 R1). It returns the actor the session is recorded with, or an error that refuses
	// the request. Nil refuses every request.
	Authorize func(r *http.Request) (actor string, err error)

	// MinInterval is the time between the end of a session and the start of the next one (RFC-0012 §5 R2). MaxCPUWindow and
	// MaxTraceWindow are the largest windows of a recipe, and of a recipe that collects the execution trace (R3). Zero disables the
	// check it names.
	MinInterval    time.Duration
	MaxCPUWindow   time.Duration
	MaxTraceWindow time.Duration

	// Now is the clock of the interval and of the session ends; nil uses time.Now.
	Now func() time.Time
}

// New returns the HTTP handler of the API over svc (RFC-0009 §4.1). It starts no goroutine: a session starts only with POST /sessions.
// Every response, the refusals included, goes through securityHeaders. authorize runs before the mux and before any body is read, and it
// refuses every request when Config.Authorize is nil (RFC-0012 §5 R1, ADR-0011). New panics when Config.Store is nil.
func New(svc Service, cfg Config) http.Handler {
	if cfg.Store == nil {
		panic("httpapi: Config.Store is nil")
	}
	prefix, err := cleanPrefix(cfg.BasePath)
	if err != nil {
		panic("httpapi: Config.BasePath is not a clean prefix")
	}
	cfg.BasePath = prefix
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	run := newRunner(svc, cfg.Store, cfg.Busy)
	run.log = cfg.Logger
	run.now = cfg.Now
	run.lim.minInterval = cfg.MinInterval
	run.extEnd = cfg.LastEnd
	a := &api{cfg: cfg, store: cfg.Store, run: run}
	a.mux = a.routes()
	return securityHeaders(authorize(cfg, checkOrigin(cfg, a)))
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

// checkOrigin refuses, with 403 unauthorized, a state-changing request that sameOrigin does not accept (RFC-0009 §5 R7). The refusal is
// logged as gopherscope.denied with reason cross_origin and the remote address, as the authorizer's refusal is (RFC-0012 §8); no header,
// token or query goes to the log.
func checkOrigin(cfg Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			cfg.Logger.Warn("gopherscope.denied", "reason", "cross_origin", "remote", r.RemoteAddr)
			notifyDenied(cfg, codeUnauthorized, r)
			writeError(w, http.StatusForbidden, codeUnauthorized, "cross-origin request refused")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// crossOrigin is the origin check of the standard library (RFC-0009 §10.1). Its zero value trusts no origin.
var crossOrigin = http.NewCrossOriginProtection()

// sameOrigin reports whether r may change state. GET and HEAD always pass. A POST or DELETE passes when Sec-Fetch-Site is none or
// same-origin, when Origin names the host of Host, or when the request has neither header (curl and other non-browser clients).
// Cross-site and same-site requests fail (RFC-0009 §5 R7, T5).
func sameOrigin(r *http.Request) bool {
	return crossOrigin.Check(r) == nil
}
