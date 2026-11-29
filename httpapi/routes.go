// File routes.go holds the routes of RFC-0009 §4.2 on one http.ServeMux (R1) and the handler of each one. No handler holds a connection
// open (R4): a session runs in its own goroutine, and the page asks for its state.

package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/render/csv"
	"github.com/fsvxavier/gopherscope/render/html"
	"github.com/fsvxavier/gopherscope/report"
)

// exportFormats are the extensions of GET /sessions/{id}/report.{ext} (RFC-0009 §4.2). json is always served.
var exportFormats = []string{"json", "csv", "docx", "pdf"}

// renderIndex writes the home page and renderWaiting the page of a session that has not ended. Both are variables only so that a
// test can make the render fail, as renderReport is (RFC-0009 §10.1).
var (
	renderIndex   = html.RenderIndex
	renderWaiting = html.RenderWaiting
)

// routes builds the mux of the routes of §4.2. The method and the pattern are the ones the standard library matches.
func (a *api) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.home)
	mux.HandleFunc("POST /sessions", a.create)
	mux.HandleFunc("GET /sessions/{id}", a.get)
	mux.HandleFunc("DELETE /sessions/{id}", a.remove)
	mux.HandleFunc("GET /sessions/{id}/report", a.reportPage)
	// POST /sessions/{id}/compare takes a exported report as the reference (RFC-0009 §10.1, RFC-0010 §5 R8, BE-F4-001).
	mux.HandleFunc("POST /sessions/{id}/compare", a.compareUpload)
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
	r, ok := a.enter(w, r)
	if !ok {
		return
	}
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

// home handles GET / (RFC-0009 §4.2): 200 with the home page, the recipes to choose from and the recent sessions (RFC-0010 §9).
// It answers 500 internal when the page cannot be rendered.
func (a *api) home(w http.ResponseWriter, r *http.Request) {
	var page bytes.Buffer
	if err := renderIndex(&page, a.indexData(), html.Options{Lang: a.lang(r), BasePath: a.prefix(r)}); err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "the home page could not be rendered")
		return
	}
	writeHTML(w, page.Bytes())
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
	in, ok := readCreate(w, r)
	if !ok {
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
	id, err := a.run.Start(rc, Meta{Actor: actorFrom(r.Context()), Trigger: string(report.TriggerManual), Parent: r.Context()})
	var limited *rateLimitedError
	switch {
	case errors.Is(err, collector.ErrBusy):
		a.denied(w, r, codeBusy, http.StatusConflict, "a session is already running")
	case errors.As(err, &limited):
		w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(limited.retryAfter)))
		a.denied(w, r, codeRateLimited, http.StatusTooManyRequests, "a session started too soon; wait for Retry-After seconds")
	case err != nil:
		writeError(w, http.StatusInternalServerError, codeInternal, "the session could not be started")
	case isForm(r) && wantsHTML(r):
		// The form of the home page is answered by the page of the session, which waits until it ends (RFC-0010 §5 R2).
		w.Header().Set("Location", a.location(r, "sessions/"+id+"/report"))
		w.WriteHeader(http.StatusSeeOther)
	default:
		w.Header().Set("Location", a.location(r, "sessions/"+id))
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

// reportPage handles GET /sessions/{id}/report (RFC-0009 §4.2, §10.1): 200 with the HTML report once the session has ended; while it
// runs, 200 with the waiting page for a client that accepts HTML and 409 not_ready for any other; 200 with the page of the error for
// a failed session that has no report; 404 not_found when a canceled session has none. ?lang= (one of html.Langs: pt-BR, en-US or es-ES) sets the language of
// the page and of its finding texts (RFC-0010 §5 R6, RFC-0015 §4.1); another value falls to the Scope's language (RFC-0015 §6).
// ?compare={id} (RFC-0010 §5 R8, BE-F4-001) compares the session with the one named: the marks and the resolved problems are the ones
// compareWith explains; on an ended session only, because a page that waits has nothing to mark.
func (a *api) reportPage(w http.ResponseWriter, r *http.Request) {
	e, ok := a.entry(w, r)
	if !ok {
		return
	}
	// A client that does not accept HTML keeps the 409 of §4.2 while the session runs (RFC-0009 §10.1); a page asks again, so it gets
	// the waiting page (R4).
	if !wantsHTML(r) && !ready(w, e) {
		return
	}
	opts := a.pageOptions(r)
	if ended(e.State) {
		base, ok := a.compareWith(w, r, e)
		if !ok {
			return
		}
		if base != nil {
			opts.Compare = localized(base, opts.Lang, a.cfg.Lang)
		}
	}
	var page bytes.Buffer
	var err error
	switch {
	case !ended(e.State):
		err = renderWaiting(&page, e.ID, e.State, opts)
	case e.Report == nil && e.State == report.StateFailed:
		err = renderReport(&page, failedReport(e), opts)
	case e.Report == nil:
		writeError(w, http.StatusNotFound, codeNotFound, "the session has no report")
		return
	default:
		err = renderReport(&page, localized(e.Report, opts.Lang, a.cfg.Lang), opts)
	}
	// The page is built before the status line is written, so a failed render is still a 500 in the error shape of §6.
	if err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "the report page could not be rendered")
		return
	}
	writeHTML(w, page.Bytes())
}

// maxCompareBytes is the largest body POST /sessions/{id}/compare reads: a report exported as JSON (RFC-0010 §5 R8, BE-F4-001).
const maxCompareBytes = 8 << 20

// maxCompareFindings is the most findings (listed and silenced) a reference uploaded to POST /sessions/{id}/compare may carry. A real
// report has dozens, and the 8 MiB body alone allows tens of thousands of small ones, each copied and drawn on the page (RFC-0009 §10.1).
const maxCompareFindings = 2000

// pageOptions returns the options of the HTML page of a request: its language, its public prefix and the export formats it links to.
func (a *api) pageOptions(r *http.Request) html.Options {
	return html.Options{Lang: a.lang(r), BasePath: a.prefix(r), Formats: slices.Collect(maps.Keys(a.cfg.Exporters))}
}

// compareWith reads ?compare= of a page or of an export of e. It returns nil with ok when the parameter is absent, and the stored report
// of the session it names otherwise. When it cannot, it writes the refusal: 400 invalid_compare when the session names e itself, 404
// not_found for an unknown session or one with no report, 409 not_ready while that session runs (RFC-0009 §10.1, BE-F4-001).
func (a *api) compareWith(w http.ResponseWriter, r *http.Request, e *Entry) (*report.Report, bool) {
	if !r.URL.Query().Has("compare") {
		return nil, true
	}
	id := r.URL.Query().Get("compare")
	if id == e.ID {
		writeError(w, http.StatusBadRequest, codeInvalidCompare, "compare must name another session")
		return nil, false
	}
	other, ok := a.store.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, codeNotFound, "no such session")
		return nil, false
	}
	if !ready(w, other) {
		return nil, false
	}
	if other.Report == nil {
		writeError(w, http.StatusNotFound, codeNotFound, "the compared session has no report")
		return nil, false
	}
	return other.Report, true
}

// compareUpload handles POST /sessions/{id}/compare (RFC-0009 §4.2, §10.1; RFC-0010 §5 R8; BE-F4-001). The body is a report exported as
// JSON, the reference of the comparison, and the answer is the HTML page of session {id} compared with it. The body comes from outside:
// it is read up to 8 MiB, checked by report.Decode (schema_version and Validate), and its texts reach the page only through html/template,
// which escapes them. Responses: 200 with the page; 400 invalid_compare for a body that is not a valid report, names an unknown
// schema_version or has more than maxCompareFindings findings; 413 invalid_compare above 8 MiB; 404 not_found for a canceled session with no report; 409 not_ready while the session
// runs; 500 internal when the page cannot be rendered. The authorizer and the origin check (§5 R7) run before it, as for every route.
func (a *api) compareUpload(w http.ResponseWriter, r *http.Request) {
	e, ok := a.entry(w, r)
	if !ok {
		return
	}
	if !ready(w, e) {
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCompareBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, codeInvalidCompare, "the report is larger than 8 MiB")
			return
		}
		writeError(w, http.StatusBadRequest, codeInvalidCompare, "the body could not be read")
		return
	}
	base, err := report.Decode(data)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidCompare, "body must be an exported report in JSON with a known schema_version")
		return
	}
	if len(base.Findings)+len(base.Suppressed) > maxCompareFindings {
		writeError(w, http.StatusBadRequest, codeInvalidCompare, "the report has more than 2000 findings")
		return
	}
	head := e.Report
	if head == nil {
		if e.State != report.StateFailed {
			writeError(w, http.StatusNotFound, codeNotFound, "the session has no report")
			return
		}
		head = failedReport(e)
	}
	opts := a.pageOptions(r)
	opts.Compare = localized(base, opts.Lang, a.cfg.Lang)
	var page bytes.Buffer
	if err := renderReport(&page, localized(head, opts.Lang, a.cfg.Lang), opts); err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "the report page could not be rendered")
		return
	}
	writeHTML(w, page.Bytes())
}

// localized returns r with its finding texts in lang when lang is not the Scope's language (BE-F2-008, RFC-0015 §4.1). The copy
// is changed, and the stored session is not: the texts the Scope wrote are cleared on the copy, because Localize keeps the
// fields a finding already carries. A render failure adds its warning to the copy only.
func localized(r *report.Report, lang, scope string) *report.Report {
	if lang == scope {
		return r
	}
	c := *r
	c.Findings = clearTexts(r.Findings)
	c.Suppressed = clearTexts(r.Suppressed)
	c.Warnings = slices.Clone(r.Warnings)
	c.Localize(lang)
	return &c
}

// clearTexts returns a copy of fs whose title, why, fix and runbook are empty, so that Localize fills them again.
func clearTexts(fs []report.Finding) []report.Finding {
	out := slices.Clone(fs)
	for i := range out {
		out[i].Title, out[i].Why, out[i].Fix, out[i].Runbook = "", "", "", ""
	}
	return out
}

// lang returns the language of a page: ?lang= when it is one of the page's, else the Scope's (BE-F2-004 review M1). Accept-Language
// is not read: RFC-0010 §10.1 records that as the owner's decision.
func (a *api) lang(r *http.Request) string {
	if l := r.URL.Query().Get("lang"); slices.Contains(html.Langs(), l) {
		return l
	}
	return a.cfg.Lang
}

// ended reports whether a session has reached a final state (RFC-0002 §6).
func ended(s report.State) bool {
	switch s {
	case report.StateDone, report.StateFailed, report.StateCanceled:
		return true
	}
	return false
}

// failedReport is the report a failed session shows: the session with its error, and the profiles collected before the failure,
// without tables (RFC-0010 §6).
func failedReport(e *Entry) *report.Report {
	rep := &report.Report{SchemaVersion: report.SchemaVersion, Session: sessionView(e)}
	for _, raw := range e.Raw {
		if raw.Skipped == "" {
			rep.Profiles = append(rep.Profiles, report.ProfileSummary{Kind: raw.Kind})
		}
	}
	return rep
}

// indexData builds the home page: the recipes in the order of collector.Names, with the cost warning of those that collect block,
// mutex, trace or goroutineleak (PRJ-09 §2); the sessions the store keeps; the limits; and whether a session runs.
func (a *api) indexData() html.IndexData {
	d := html.IndexData{
		Busy:   a.busy(),
		Limits: html.LimitsInfo{MinInterval: a.cfg.MinInterval, MaxCPUWindow: a.cfg.MaxCPUWindow, MaxTraceWindow: a.cfg.MaxTraceWindow},
	}
	for _, name := range collector.Names() {
		rc, _ := collector.Named(name)
		d.Recipes = append(d.Recipes, html.RecipeInfo{Name: name, Kinds: kindNames(rc), Window: rc.Window, CostWarning: costly(rc)})
	}
	now := a.cfg.Now()
	list := a.store.List()
	for _, e := range list {
		d.Sessions = append(d.Sessions, sessionRow(e, now))
	}
	// The list is newest first, so the reference of a session is the next older one with a report (BE-F4-001).
	for i := range list {
		for j := i + 1; ended(list[i].State) && j < len(list); j++ {
			if ended(list[j].State) && list[j].Report != nil {
				d.Sessions[i].CompareWith = list[j].ID
				break
			}
		}
	}
	return d
}

// busy reports whether a session runs in this handler or in the process, as Start checks it (RFC-0009 §5 R2).
func (a *api) busy() bool {
	a.run.mu.Lock()
	defer a.run.mu.Unlock()
	return len(a.run.cancels) > 0 || (a.run.busy != nil && a.run.busy())
}

// sessionRow is one session of the home page. A session that runs has run until now.
func sessionRow(e *Entry, now time.Time) html.SessionRow {
	end := e.FinishedAt
	if end.IsZero() {
		end = now
	}
	row := html.SessionRow{ID: e.ID, State: string(e.State), Recipe: e.Recipe, Started: e.StartedAt, Duration: end.Sub(e.StartedAt)}
	if e.Report != nil {
		row.Problems = len(e.Report.Findings)
		row.MaxSeverity = string(e.Report.Summary.MaxSeverity)
	}
	return row
}

// kindNames returns the profiles of rc by name.
func kindNames(rc collector.Recipe) []string {
	out := make([]string, 0, len(rc.Kinds))
	for _, k := range rc.Kinds {
		out = append(out, string(k))
	}
	return out
}

// costly reports whether rc collects a profile that weighs on the application while it runs (PRJ-09 §2): block, mutex, trace or
// goroutineleak.
func costly(rc collector.Recipe) bool {
	for _, k := range rc.Kinds {
		switch k {
		case report.KindBlock, report.KindMutex, report.KindTrace, report.KindGoroutineLeak:
			return true
		}
	}
	return false
}

// createInput is the body of POST /sessions: a recipe and an optional window.
type createInput struct {
	Recipe string `json:"recipe"`
	Window string `json:"window"`
}

// readCreate reads the body of POST /sessions as a form (application/x-www-form-urlencoded, with the fields recipe and window, which
// the home page sends) or as the JSON of §4.2. A body it cannot read is 400 invalid_recipe, and readCreate reports false.
func readCreate(w http.ResponseWriter, r *http.Request) (createInput, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if isForm(r) {
		if err := r.ParseForm(); err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidRecipe, "body must be a form with recipe and window")
			return createInput{}, false
		}
		return createInput{Recipe: r.PostForm.Get("recipe"), Window: r.PostForm.Get("window")}, true
	}
	var in createInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	// A second JSON value after the first is as invalid as a malformed one.
	if err := dec.Decode(&in); err != nil || dec.More() {
		writeError(w, http.StatusBadRequest, codeInvalidRecipe, "body must be JSON with recipe and window")
		return createInput{}, false
	}
	return in, true
}

// isForm reports whether the body of r is a form, as the home page sends it.
func isForm(r *http.Request) bool {
	return strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded")
}

// wantsHTML reports whether the client accepts HTML.
func wantsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

// export handles GET /sessions/{id}/{file} for file report.{json,csv,docx,pdf} (RFC-0009 §4.2). The body is the report in that format,
// as an attachment named by report.FileName (RFC-0011 R7). The exporter writes into the response as it goes (R8); the table of one
// profile is the csv variant ?table=top&profile=<kind> (RFC-0011 R2). Responses: 404 not_found for an unknown session, extension, table
// or profile; 404 exporter_unavailable for a known format with no exporter registered; 409 not_ready while the session runs; 500
// internal when the exporter or the JSON encoder fails before its first byte. On report.json, ?compare={id} marks the findings against
// that session (RFC-0010 §5 R8, BE-F4-001); its refusals are those of compareWith (400 invalid_compare, 404, 409). The other formats
// take no comparison.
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
			writeError(w, http.StatusNotFound, codeExporterUnavailable, exporterHint(ext))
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
	name := report.FileName(e.Report, ext)
	if exp == nil {
		// ?compare={id} marks the findings of the JSON against that session (RFC-0010 §5 R8); the other formats do not carry marks.
		rep := e.Report
		base, ok := a.compareWith(w, r, e)
		if !ok {
			return
		}
		if base != nil {
			rep, _ = html.Compare(base, rep)
		}
		b, err := rep.MarshalJSON()
		if err != nil {
			writeError(w, http.StatusInternalServerError, codeInternal, "the report could not be encoded")
			return
		}
		attach(w, "application/json", name)
		_, _ = w.Write(b)
		return
	}
	if ext == "csv" && r.URL.Query().Has("table") {
		a.topTable(w, r, e.Report, name)
		return
	}
	cw := &countingWriter{w: w}
	attach(w, exp.ContentType(), name)
	// shortcut: the exporter gets the language of the request, so its texts follow ?lang= (RFC-0015 §3.1); the JSON keeps the texts stored.
	if err := exp.Export(r.Context(), cw, e.Report, report.ExportOptions{Lang: a.lang(r)}); err != nil {
		if cw.n == 0 {
			w.Header().Del("Content-Disposition")
			writeError(w, http.StatusInternalServerError, codeInternal, "the report could not be exported")
			return
		}
		// The status and the headers are out: the body is cut short, and the record is the only place that says so.
		a.cfg.Logger.Warn("gopherscope.export_failed", "format", ext, "err", err.Error())
	}
}

// topTable writes the top table of the profile named by ?profile= as CSV (RFC-0011 §5 R2). 404 not_found when the table is not "top",
// or when the session did not take that profile.
func (a *api) topTable(w http.ResponseWriter, r *http.Request, rep *report.Report, name string) {
	q := r.URL.Query()
	if q.Get("table") != "top" {
		writeError(w, http.StatusNotFound, codeNotFound, "no such table")
		return
	}
	i := slices.IndexFunc(rep.Profiles, func(p report.ProfileSummary) bool { return string(p.Kind) == q.Get("profile") })
	if i < 0 {
		writeError(w, http.StatusNotFound, codeNotFound, "no such profile in this session")
		return
	}
	var buf bytes.Buffer
	if err := csv.WriteTop(&buf, rep.Profiles[i]); err != nil {
		writeError(w, http.StatusInternalServerError, codeInternal, "the table could not be exported")
		return
	}
	attach(w, "text/csv; charset=utf-8", name)
	_, _ = w.Write(buf.Bytes())
}

// attach sets the media type and the attachment name of a download. The name has only the characters of report.FileName, so it needs no
// escaping inside the quotes (RFC-0011 R7).
func attach(w http.ResponseWriter, ctype, name string) {
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Content-Disposition", `attachment; filename="`+name+`"`)
}

// countingWriter passes the writes to w and counts the bytes, so that export knows whether a failure came before the first byte.
type countingWriter struct {
	w io.Writer
	n int64
}

// Write implements io.Writer by writing to the response and counting the bytes that went out.
func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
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

// exporterHint is the message of 404 exporter_unavailable: it names the module to import (RFC-0011 §6). PDF is the format that is not
// registered by default (RFC-0011 §4.1); csv and docx are missing only when the Scope was built without them.
func exporterHint(ext string) string {
	if ext == "pdf" {
		return "no pdf exporter is registered: import github.com/fsvxavier/gopherscope/exporters/pdf and pass gopherscope.WithExporter(pdf.New())"
	}
	return "no " + ext + " exporter is registered: pass gopherscope.WithExporter with an exporter whose Format is " + ext
}
