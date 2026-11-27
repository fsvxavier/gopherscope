// File routes.go holds the routes of RFC-0009 §4.2 on one http.ServeMux (R1) and the handler of each one. No handler holds a connection
// open (R4): a session runs in its own goroutine, and the page asks for its state.

package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/render/html"
	"github.com/fsvxavier/gopherscope/report"
)

// exportFormats are the extensions of GET /sessions/{id}/report.{ext} (RFC-0009 §4.2). json is always served.
var exportFormats = []string{"json", "csv", "docx", "pdf"}

// homePage is the page of GET / until BE-F2-005 writes the home page (RFC-0009 §4.2: receitas e sessões recentes).
const homePage = `<!doctype html><title>GopherScope</title>`

// routes builds the mux of the routes of §4.2. The method and the pattern are the ones the standard library matches.
func (a *api) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.home)
	mux.HandleFunc("POST /sessions", a.create)
	mux.HandleFunc("GET /sessions/{id}", a.get)
	mux.HandleFunc("DELETE /sessions/{id}", a.remove)
	mux.HandleFunc("GET /sessions/{id}/report", a.reportPage)
	// The wildcard matches a whole segment only, so report.{ext} is one route and export splits the extension (RFC-0009 §10.1).
	mux.HandleFunc("GET /sessions/{id}/{file}", a.export)
	mux.HandleFunc("GET /sessions/{id}/profiles/{kind}", a.profile)
	mux.HandleFunc("GET /healthz", a.healthz)
	return mux
}

// api is the handler that New returns: the routes over the store and the runner.
type api struct {
	cfg   Config
	store Store
	run   *runner
	mux   *http.ServeMux
}

// ServeHTTP routes the request. The mux answers an unknown path and a wrong method in plain text, so ServeHTTP asks it first and
// answers those two cases itself, in the error shape of §6.
func (a *api) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if _, pattern := a.mux.Handler(r); pattern == "" {
		a.unmatched(w, r)
		return
	}
	a.mux.ServeHTTP(w, r)
}

// unmatched answers a request that no route matches: 405 method_not_allowed with Allow when another method of the routes would match
// the path, and 404 not_found otherwise.
func (a *api) unmatched(w http.ResponseWriter, r *http.Request) {
	var allow []string
	for _, m := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		if m == r.Method {
			continue
		}
		probe := r.Clone(r.Context())
		probe.Method = m
		if _, pattern := a.mux.Handler(probe); pattern != "" {
			allow = append(allow, m)
		}
	}
	if len(allow) > 0 {
		w.Header().Set("Allow", strings.Join(allow, ", "))
		writeError(w, http.StatusMethodNotAllowed, codeMethodNotAllowed, "method not allowed for this route")
		return
	}
	writeError(w, http.StatusNotFound, codeNotFound, "no such route")
}

// home handles GET / (RFC-0009 §4.2): 200 with the home page. It is the placeholder homePage until BE-F2-005.
func (a *api) home(w http.ResponseWriter, _ *http.Request) {
	writeHTML(w, []byte(homePage))
}

// healthz handles GET /healthz (RFC-0009 §4.2): 204 with no body. It reveals nothing about the library.
func (a *api) healthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// writeHTML writes the page body with the HTML content type.
func writeHTML(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// create handles POST /sessions (RFC-0009 §4.2, §5 R2). The body is {"recipe": name, "window": duration}; window is optional and,
// when empty, the recipe's own applies. Responses: 202 with {"id"} and a Location of sessions/{id}; 400 invalid_recipe for a body that
// does not decode, has an unknown field or is over 4 KiB, or for an unknown recipe; 400 invalid_window for a window that is not a
// positive duration, or that is above MaxCPUWindow (or MaxTraceWindow for a recipe with the trace), the default window included,
// and the message names the maximum; 403 unauthorized is answered by the authorize check before this handler runs (RFC-0012 §5 R1), so it
// never comes from here; 409 busy while another session runs; 429 rate_limited, with
// Retry-After in whole seconds, while MinInterval has not passed since the last session ended (RFC-0012 §5 R2).
func (a *api) create(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Recipe string `json:"recipe"`
		Window string `json:"window"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	// A second JSON value after the first is as invalid as a malformed one.
	if err := dec.Decode(&in); err != nil || dec.More() {
		writeError(w, http.StatusBadRequest, codeInvalidRecipe, "body must be JSON with recipe and window")
		return
	}
	rc, ok := collector.Named(in.Recipe)
	if !ok {
		writeError(w, http.StatusBadRequest, codeInvalidRecipe, "unknown recipe")
		return
	}
	if in.Window != "" {
		d, err := time.ParseDuration(in.Window)
		if err != nil || d <= 0 {
			writeError(w, http.StatusBadRequest, codeInvalidWindow, "window must be a positive duration")
			return
		}
		rc.Window = d
	}
	if err := a.checkWindow(rc); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidWindow, err.Error())
		return
	}
	id, err := a.run.Start(rc, Meta{Actor: actorFrom(r.Context()), Trigger: string(report.TriggerManual)})
	var limited *rateLimitedError
	switch {
	case errors.Is(err, collector.ErrBusy):
		a.denied(w, r, codeBusy, http.StatusConflict, "a session is already running")
	case errors.As(err, &limited):
		w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(limited.retryAfter)))
		a.denied(w, r, codeRateLimited, http.StatusTooManyRequests, "a session started too soon; wait for Retry-After seconds")
	case err != nil:
		writeError(w, http.StatusInternalServerError, codeInternal, "the session could not be started")
	default:
		w.Header().Set("Location", "sessions/"+id)
		writeJSON(w, http.StatusAccepted, map[string]string{"id": id})
	}
}

// entry returns the stored session named by the path. It writes 404 not_found and reports false when the store does not keep it.
func (a *api) entry(w http.ResponseWriter, r *http.Request) (*Entry, bool) {
	e, ok := a.store.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, codeNotFound, "no such session")
		return nil, false
	}
	return e, true
}

// get handles GET /sessions/{id} (RFC-0009 §4.2, DER-02 §2): 200 with the session as JSON, 404 not_found for an unknown id.
func (a *api) get(w http.ResponseWriter, r *http.Request) {
	e, ok := a.entry(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, sessionView(e))
}

// sessionView is the session of DER-02 §2 as GET shows it: the report's session when there is one, with the state, the times and the
// error the store holds, which are the authority while the session runs.
func sessionView(e *Entry) report.Session {
	s := report.Session{}
	if e.Report != nil {
		s = e.Report.Session
	}
	s.ID = e.ID
	s.State = e.State
	s.Recipe = e.Recipe
	s.Actor = e.Actor
	s.StartedAt = e.StartedAt
	s.FinishedAt = e.FinishedAt
	s.Error = e.Err
	if s.Trigger == "" {
		// shortcut: every session that HTTP starts is manual, and the entry keeps no trigger yet; upgrade with WithTrigger (BE-F4).
		s.Trigger = report.TriggerManual
	}
	return s
}

// remove handles DELETE /sessions/{id} (RFC-0009 §4.2). A running session is cancelled, and the call returns once it has ended, so
// its state reads canceled. A finished session is discarded. 204 on success; 404 not_found for an unknown id.
func (a *api) remove(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if a.run.Cancel(id) {
		a.run.Wait()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !a.store.Delete(id) {
		writeError(w, http.StatusNotFound, codeNotFound, "no such session")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ready writes 409 not_ready and reports false while the session runs. A session that has ended, in any final state, reports true.
func ready(w http.ResponseWriter, e *Entry) bool {
	switch e.State {
	case report.StateDone, report.StateFailed, report.StateCanceled:
		return true
	}
	writeError(w, http.StatusConflict, codeNotReady, "the session has not finished")
	return false
}

// renderReport writes the report page. It is a variable only so that a test can make the render fail (RFC-0009 §10.1).
var renderReport = html.Render

// reportPage handles GET /sessions/{id}/report (RFC-0009 §4.2): 200 with the HTML report once the session has ended; 409 not_ready
// while it runs; 404 not_found when it ended without a report, as a canceled session or a failed one that has none.
func (a *api) reportPage(w http.ResponseWriter, r *http.Request) {
	e, ok := a.entry(w, r)
	if !ok || !ready(w, e) {
		return
	}
	if e.Report == nil {
		writeError(w, http.StatusNotFound, codeNotFound, "the session has no report")
		return
	}
	// The page is built before the status line is written, so a failed render is still a 500 in the error shape of §6.
	// The language is ?lang= when it is one of the page's, else the Scope's (M1); Accept-Language is not read.
	lang := r.URL.Query().Get("lang")
	if !slices.Contains(html.Langs(), lang) {
		lang = a.cfg.Lang
	}
	var page bytes.Buffer
	opts := html.Options{Lang: lang, BasePath: a.cfg.BasePath, Formats: slices.Collect(maps.Keys(a.cfg.Exporters))}
	if err := renderReport(&page, e.Report, opts); err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "the report page could not be rendered")
		return
	}
	writeHTML(w, page.Bytes())
}

// export handles GET /sessions/{id}/{file} for file report.{json,csv,docx,pdf} (RFC-0009 §4.2). The body is the report in that format,
// as an attachment named gopherscope-{id}.{ext}. Responses: 404 not_found for an unknown session or extension; 404
// exporter_unavailable for a known format with no exporter registered; 409 not_ready while the session runs; 500 internal when the
// exporter or the JSON encoder fails.
func (a *api) export(w http.ResponseWriter, r *http.Request) {
	e, ok := a.entry(w, r)
	if !ok {
		return
	}
	ext, ok := strings.CutPrefix(r.PathValue("file"), "report.")
	if !ok || !slices.Contains(exportFormats, ext) {
		writeError(w, http.StatusNotFound, codeNotFound, "no such file")
		return
	}
	var exp report.Exporter
	if ext != "json" {
		if exp, ok = a.cfg.Exporters[ext]; !ok {
			writeError(w, http.StatusNotFound, codeExporterUnavailable, "no exporter is registered for this format")
			return
		}
	}
	if !ready(w, e) {
		return
	}
	if e.Report == nil {
		writeError(w, http.StatusNotFound, codeNotFound, "the session has no report")
		return
	}
	var body []byte
	var ctype string
	if exp == nil {
		b, err := e.Report.MarshalJSON()
		if err != nil {
			writeError(w, http.StatusInternalServerError, codeInternal, "the report could not be encoded")
			return
		}
		body, ctype = b, "application/json"
	} else {
		var buf bytes.Buffer
		// shortcut: Lang is left empty; the report is already localized by the Scope, and RFC-0011 sets the exporter options (BE-F3).
		if err := exp.Export(r.Context(), &buf, e.Report, report.ExportOptions{}); err != nil {
			writeError(w, http.StatusInternalServerError, codeInternal, "the report could not be exported")
			return
		}
		body, ctype = buf.Bytes(), exp.ContentType()
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="gopherscope-%s.%s"`, e.ID, ext))
	_, _ = w.Write(body)
}

// profile handles GET /sessions/{id}/profiles/{kind} (RFC-0009 §4.2): the raw pprof profile of kind as application/octet-stream, the
// input of go tool pprof. 404 not_found for an unknown session, a kind the session did not take, or a profile that was skipped. The trace
// is not served (RFC-0009 §10.1, RFC-0012 §10.1): it reaches the report by its summary only, so this route answers 404 for it.
func (a *api) profile(w http.ResponseWriter, r *http.Request) {
	e, ok := a.entry(w, r)
	if !ok {
		return
	}
	kind := r.PathValue("kind")
	for _, raw := range e.Raw {
		if string(raw.Kind) == kind && raw.Skipped == "" && raw.Kind != report.KindTrace {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(raw.Data)
			return
		}
	}
	writeError(w, http.StatusNotFound, codeNotFound, "no such profile in this session")
}
