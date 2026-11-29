// File routes_test.go checks the route table of RFC-0009 §4.2 (T1), the request bodies, the error shape and the sessions over
// HTTP (T2, T3). It drives the handler of New with a fake Service and httptest, as RFC-0009 §9 asks.

package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/render/csv"
	"github.com/fsvxavier/gopherscope/render/docx"
	"github.com/fsvxavier/gopherscope/render/html"
	"github.com/fsvxavier/gopherscope/report"
)

// idPattern is the shape of a session identifier: 16 random bytes in hexadecimal (RFC-0009 §3).
var idPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// fakeSvc is a Service whose session is run by fn. With a nil fn the session ends at once with a valid report and two profiles:
// one taken and one skipped.
type fakeSvc struct {
	fn func(ctx context.Context, rc collector.Recipe, meta Meta) Result
}

// Session implements Service.
func (f fakeSvc) Session(ctx context.Context, rc collector.Recipe, meta Meta) Result {
	if f.fn != nil {
		return f.fn(ctx, rc, meta)
	}
	return Result{
		Report: doneReport(rc, meta),
		Raw: []collector.Raw{
			{Kind: report.KindCPU, TakenAt: time.Now(), Data: []byte("pprof-bytes")},
			{Kind: report.KindHeap, TakenAt: time.Now(), Skipped: "not taken"},
		},
	}
}

// doneReport returns a report that passes Report.Validate, with the session of rc and meta.
func doneReport(rc collector.Recipe, meta Meta) *report.Report {
	return &report.Report{
		SchemaVersion: report.SchemaVersion,
		Session: report.Session{
			ID: meta.ID, State: report.StateDone, Recipe: rc.Name, Trigger: report.TriggerManual, Service: "checkout",
			StartedAt: time.Now(), FinishedAt: time.Now(),
		},
	}
}

// do sends one request to h with the headers given and returns the recorded response.
func do(h http.Handler, method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// startSession posts a session and returns its identifier; it fails the test when the POST is not 202.
func startSession(t *testing.T, h http.Handler, body string) string {
	t.Helper()
	rec := do(h, http.MethodPost, "/sessions", body, nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST /sessions %s: status %d, want 202; body %s", body, rec.Code, rec.Body)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("POST /sessions: body is not JSON: %v", err)
	}
	return out.ID
}

// sessionState returns the state GET /sessions/{id} reports for id.
func sessionState(t *testing.T, h http.Handler, id string) string {
	t.Helper()
	rec := do(h, http.MethodGet, "/sessions/"+id, "", nil)
	var s struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatalf("GET /sessions/%s: body is not JSON: %v", id, err)
	}
	return s.State
}

// waitState polls the session until its state is want, and fails the test after 10 s.
func waitState(t *testing.T, h http.Handler, id, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		got := sessionState(t, h, id)
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("session %s: state %q, want %q", id, got, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// checkErrCode asserts the error shape of RFC-0009 §6 (TestErrorShape): JSON, and {"error":{"code","message"}} with the code wanted.
func checkErrCode(t *testing.T, rec *httptest.ResponseRecorder, code string) {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("error Content-Type = %q, want application/json", ct)
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("error body is not JSON: %v; body %s", err, rec.Body)
	}
	if body.Error.Code != code {
		t.Errorf("error code = %q, want %q", body.Error.Code, code)
	}
	if body.Error.Message == "" {
		t.Errorf("error message is empty")
	}
}

// TestRouteTable is T1: one row per route of RFC-0009 §4.2, with its status, Content-Type and error code.
func TestRouteTable(t *testing.T) {
	h := New(fakeSvc{}, testCfg())
	id := startSession(t, h, `{"recipe":"cpu-high","window":"1s"}`)
	waitState(t, h, id, "done")
	base := "/sessions/" + id
	cases := []struct {
		name, method, path, body, ctype, code string
		status                                int
	}{
		{"home", http.MethodGet, "/", "", "text/html; charset=utf-8", "", http.StatusOK},
		{"get session", http.MethodGet, base, "", "application/json", "", http.StatusOK},
		{"get missing", http.MethodGet, "/sessions/nope", "", "application/json", "not_found", http.StatusNotFound},
		{"bad recipe", http.MethodPost, "/sessions", `{"recipe":"nope"}`, "application/json", "invalid_recipe", http.StatusBadRequest},
		{"report html", http.MethodGet, base + "/report", "", "text/html; charset=utf-8", "", http.StatusOK},
		{"report json", http.MethodGet, base + "/report.json", "", "application/json", "", http.StatusOK},
		{"report csv without exporter", http.MethodGet, base + "/report.csv", "", "application/json", "exporter_unavailable", http.StatusNotFound},
		{"report xyz", http.MethodGet, base + "/report.xyz", "", "application/json", "not_found", http.StatusNotFound},
		{"profile cpu", http.MethodGet, base + "/profiles/cpu", "", "application/octet-stream", "", http.StatusOK},
		{"profile heap skipped", http.MethodGet, base + "/profiles/heap", "", "application/json", "not_found", http.StatusNotFound},
		{"healthz", http.MethodGet, "/healthz", "", "", "", http.StatusNoContent},
		{"delete missing", http.MethodDelete, "/sessions/nope", "", "application/json", "not_found", http.StatusNotFound},
		{"put sessions", http.MethodPut, "/sessions", "", "application/json", "method_not_allowed", http.StatusMethodNotAllowed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := do(h, c.method, c.path, c.body, nil)
			if rec.Code != c.status {
				t.Fatalf("%s %s: status %d, want %d; body %s", c.method, c.path, rec.Code, c.status, rec.Body)
			}
			if c.ctype != "" {
				if got := rec.Header().Get("Content-Type"); got != c.ctype {
					t.Errorf("Content-Type = %q, want %q", got, c.ctype)
				}
			}
			if c.code != "" {
				checkErrCode(t, rec, c.code)
			}
		})
	}
}

// TestCreateSession checks POST /sessions: 202 with the identifier and Location, the default window, and the bad bodies of TestBadBody
// (RFC-0009 §9 T1, the window and body rules of §4.2 and §6).
func TestCreateSession(t *testing.T) {
	h := New(fakeSvc{}, testCfg())
	rec := do(h, http.MethodPost, "/sessions", `{"recipe":"cpu-high","window":"1s"}`, nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d, want 202; body %s", rec.Code, rec.Body)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !idPattern.MatchString(out.ID) {
		t.Fatalf("body %s: want {\"id\":<32 hex>}", rec.Body)
	}
	if loc := rec.Header().Get("Location"); loc != "sessions/"+out.ID {
		t.Errorf("Location = %q, want sessions/%s", loc, out.ID)
	}
	waitState(t, h, out.ID, "done")

	// No window: the recipe's own window applies, so the request is still accepted.
	rec = do(h, http.MethodPost, "/sessions", `{"recipe":"stuck"}`, nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("no window: status %d, want 202", rec.Code)
	}

	bad := []struct {
		name, body, code string
	}{
		{"not json", `{"recipe":`, "invalid_recipe"},
		{"unknown field", `{"recipe":"cpu-high","extra":1}`, "invalid_recipe"},
		{"trailing value", `{"recipe":"cpu-high"} {"recipe":"full"}`, "invalid_recipe"},
		{"window abc", `{"recipe":"cpu-high","window":"abc"}`, "invalid_window"},
		{"window -1s", `{"recipe":"cpu-high","window":"-1s"}`, "invalid_window"},
		{"window 0s", `{"recipe":"cpu-high","window":"0s"}`, "invalid_window"},
		{"body over 4 KiB", `{"recipe":"cpu-high","window":"` + strings.Repeat("1", 5000) + `s"}`, "invalid_recipe"},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			rec := do(h, http.MethodPost, "/sessions", c.body, nil)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status %d, want 400; body %s", rec.Code, rec.Body)
			}
			checkErrCode(t, rec, c.code)
		})
	}
}

// TestBusyAndDelete is T3 and the DELETE rules of §4.2: a second POST during a session gets 409 busy; DELETE of a running session
// cancels it and leaves it canceled, without Store.Delete on the running entry; DELETE of a finished session discards it.
func TestBusyAndDelete(t *testing.T) {
	release := make(chan struct{})
	h := New(fakeSvc{fn: func(ctx context.Context, _ collector.Recipe, _ Meta) Result {
		select {
		case <-release:
			return Result{}
		case <-ctx.Done():
			return Result{Err: ctx.Err()}
		}
	}}, testCfg())
	defer close(release)

	id := startSession(t, h, `{"recipe":"cpu-high"}`)
	rec := do(h, http.MethodPost, "/sessions", `{"recipe":"cpu-high"}`, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("second POST: status %d, want 409", rec.Code)
	}
	checkErrCode(t, rec, "busy")

	if rec := do(h, http.MethodDelete, "/sessions/"+id, "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE running: status %d, want 204", rec.Code)
	}
	if got := sessionState(t, h, id); got != "canceled" {
		t.Fatalf("after DELETE of a running session: state %q, want canceled (Put must not be undone by Delete)", got)
	}
	if rec := do(h, http.MethodGet, "/sessions/"+id+"/report", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("report of a canceled session: status %d, want 404", rec.Code)
	}

	// A finished session is discarded by DELETE.
	h2 := New(fakeSvc{}, testCfg())
	done := startSession(t, h2, `{"recipe":"cpu-high"}`)
	waitState(t, h2, done, "done")
	if rec := do(h2, http.MethodDelete, "/sessions/"+done, "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE finished: status %d, want 204", rec.Code)
	}
	if rec := do(h2, http.MethodGet, "/sessions/"+done, "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("GET after DELETE: status %d, want 404", rec.Code)
	}
}

// TestSessionOverHTTP is T2: a real server, a session with a 1 s window, polled until done, then its report.
func TestSessionOverHTTP(t *testing.T) {
	svc := fakeSvc{fn: func(ctx context.Context, rc collector.Recipe, meta Meta) Result {
		select {
		case <-time.After(rc.Window):
		case <-ctx.Done():
			return Result{Err: ctx.Err()}
		}
		return Result{Report: doneReport(rc, meta)}
	}}
	srv := httptest.NewServer(New(svc, testCfg()))
	defer srv.Close()

	start := time.Now()
	resp, err := srv.Client().Post(srv.URL+"/sessions", "application/json", strings.NewReader(`{"recipe":"cpu-high","window":"1s"}`))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST status %d, want 202", resp.StatusCode)
	}

	deadline := time.Now().Add(10 * time.Second)
	for {
		r, err := srv.Client().Get(srv.URL + "/sessions/" + out.ID)
		if err != nil {
			t.Fatal(err)
		}
		var s struct {
			State string `json:"state"`
		}
		_ = json.NewDecoder(r.Body).Decode(&s)
		_ = r.Body.Close()
		if s.State == "done" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("session did not finish within 10 s; last state %q", s.State)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if elapsed := time.Since(start); elapsed < time.Second {
		t.Errorf("session finished in %v, before its 1 s window", elapsed)
	}
	r, err := srv.Client().Get(srv.URL + "/sessions/" + out.ID + "/report")
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Errorf("GET report status %d, want 200", r.StatusCode)
	}
}

// TestNumericWindow checks a window that is valid JSON but not a string: the body does not decode, so 400 invalid_recipe.
func TestNumericWindow(t *testing.T) {
	h := New(fakeSvc{}, testCfg())
	rec := do(h, http.MethodPost, "/sessions", `{"recipe":"cpu-high","window":5}`, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("numeric window: status %d, want 400", rec.Code)
	}
	checkErrCode(t, rec, "invalid_recipe")
}

// TestUnknownRouteShape checks that an unknown path answers with the error shape and not the mux's plain text.
func TestUnknownRouteShape(t *testing.T) {
	h := New(fakeSvc{}, testCfg())
	rec := do(h, http.MethodGet, "/nope", "", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", rec.Code)
	}
	checkErrCode(t, rec, "not_found")
}

// errStub is an error value used where a test needs one.
var errStub = errors.New("stub failure")

// TestConcurrentPostOneSession: of many simultaneous POST /sessions exactly one starts a session and the rest get 409 (RFC-0009 §9 T3).
// The busy check and the registration of the session are one critical section; a check-then-register gap lets two sessions start.
func TestConcurrentPostOneSession(t *testing.T) {
	release := make(chan struct{})
	h := New(fakeSvc{fn: func(context.Context, collector.Recipe, Meta) Result {
		<-release
		return Result{}
	}}, testCfg())
	var wg sync.WaitGroup
	var mu sync.Mutex
	accepted, busy := 0, 0
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := do(h, http.MethodPost, "/sessions", `{"recipe":"cpu-high"}`, nil)
			mu.Lock()
			defer mu.Unlock()
			switch rec.Code {
			case http.StatusAccepted:
				accepted++
			case http.StatusConflict:
				busy++
			}
		}()
	}
	wg.Wait()
	close(release)
	if accepted != 1 || busy != 49 {
		t.Errorf("accepted %d and busy %d, want 1 and 49", accepted, busy)
	}
}

// TestReportPage is RFC-0010 through RFC-0009 §4.2: the report of a finished session is the HTML page in the language of the
// config, and the CSP of the response admits exactly the inline script and style of that page (RFC-0009 §5 R6).
func TestReportPage(t *testing.T) {
	h := New(fakeSvc{}, testCfg())
	id := startSession(t, h, `{"recipe":"cpu-high","window":"1s"}`)
	waitState(t, h, id, "done")

	rec := do(h, http.MethodGet, "/sessions/"+id+"/report", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("report status %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("Content-Type %q", ct)
	}
	page := rec.Body.String()
	if !strings.Contains(page, `id="gs-findings"`) || !strings.Contains(page, `<html lang="pt-BR">`) {
		t.Errorf("the body is not the report page: %.200s", page)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, html.ScriptSource()) || !strings.Contains(csp, html.StyleSource()) {
		t.Errorf("CSP %q does not admit the page's inline script and style", csp)
	}
	if strings.Contains(csp, "unsafe-inline") {
		t.Errorf("CSP still allows unsafe-inline: %q", csp)
	}

	en := New(fakeSvc{}, Config{Authorize: allowAll, Store: NewMemStore(5, 64<<20), Lang: "en-US", BasePath: "/gs/"})
	id = startSession(t, en, `{"recipe":"cpu-high","window":"1s"}`)
	waitState(t, en, id, "done")
	rec = do(en, http.MethodGet, "/sessions/"+id+"/report", "", nil)
	if !strings.Contains(rec.Body.String(), `<html lang="en-US">`) || !strings.Contains(rec.Body.String(), `href="report.json"`) {
		t.Errorf("Lang of the config is not in the page, or a link carries BasePath")
	}
}

// TestReportPageInjectionAndDigest serves, through the route, a report whose texts carry markup, and checks that the page
// has only its own script and that the SHA-256 of the exact inline blocks served is what the CSP header admits.
func TestReportPageInjectionAndDigest(t *testing.T) {
	const evil = `<script>alert(1)</script><img src=x onerror=alert(1)>`
	svc := fakeSvc{fn: func(_ context.Context, rc collector.Recipe, meta Meta) Result {
		r := doneReport(rc, meta)
		r.Session.Service = evil
		r.Findings = []report.Finding{{
			Code: "cpu.hotspot", Severity: report.SeverityHigh, Confidence: report.ConfidenceHigh, Title: evil, Why: evil, Fix: evil, Runbook: "x",
			Location: report.Location{Function: evil, File: `"><img src=x onerror=alert(1)>`, Line: 7},
		}}
		r.Summary.Counts = map[string]int64{"high": 1}
		return Result{Report: r}
	}}
	h := New(svc, testCfg())
	id := startSession(t, h, `{"recipe":"cpu-high","window":"1s"}`)
	waitState(t, h, id, "done")
	rec := do(h, http.MethodGet, "/sessions/"+id+"/report", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	page := rec.Body.String()
	if strings.Count(page, "<script") != 1 || strings.Contains(page, "<img src=x") {
		t.Errorf("planted markup reached the page as markup")
	}
	csp := rec.Header().Get("Content-Security-Policy")
	for _, b := range [][2]string{{"<script>", "</script>"}, {"<style>", "</style>"}} {
		i, j := strings.Index(page, b[0]), strings.Index(page, b[1])
		sum := sha256.Sum256([]byte(page[i+len(b[0]) : j]))
		want := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q does not carry %s of the served %s block", csp, want, b[0])
		}
	}
}

// TestReportPageNoImages checks that the CSP of the page admits no images, since the page has none (review B2).
func TestReportPageNoImages(t *testing.T) {
	h := New(fakeSvc{}, testCfg())
	id := startSession(t, h, `{"recipe":"cpu-high","window":"1s"}`)
	waitState(t, h, id, "done")
	csp := do(h, http.MethodGet, "/sessions/"+id+"/report", "", nil).Header().Get("Content-Security-Policy")
	if strings.Contains(csp, "img-src") {
		t.Errorf("CSP %q still names img-src", csp)
	}
}

// TestReportPageLang is M1: ?lang= wins when it is a language of the page; otherwise the language of the Scope (Config.Lang)
// is used, and an unknown value falls back to it. Accept-Language is not read (RFC-0009 §10.1).
func TestReportPageLang(t *testing.T) {
	cases := []struct {
		name, cfgLang, target, header, want string
	}{
		{"query wins", "pt-BR", "?lang=en-US", "", "en-US"},
		{"scope when no query", "en-US", "", "", "en-US"},
		{"unknown query falls to scope", "en-US", "?lang=fr-FR", "", "en-US"},
		{"unknown query, empty scope, pt-BR", "", "?lang=xx", "", "pt-BR"},
		{"Accept-Language is ignored", "pt-BR", "", "en-US", "pt-BR"},
	}
	for _, c := range cases {
		h := New(fakeSvc{}, Config{Authorize: allowAll, Store: NewMemStore(5, 64<<20), Lang: c.cfgLang})
		id := startSession(t, h, `{"recipe":"cpu-high","window":"1s"}`)
		waitState(t, h, id, "done")
		hdr := map[string]string{}
		if c.header != "" {
			hdr["Accept-Language"] = c.header
		}
		rec := do(h, http.MethodGet, "/sessions/"+id+"/report"+c.target, "", hdr)
		if want := `<html lang="` + c.want + `">`; !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: page does not have %s", c.name, want)
		}
	}
}

// TestReportPageFormats is M2: the page links to a format only when an exporter is registered for it; json is always there.
func TestReportPageFormats(t *testing.T) {
	h := New(fakeSvc{}, Config{Authorize: allowAll, Store: NewMemStore(5, 64<<20), Exporters: map[string]report.Exporter{"csv": nil}})
	id := startSession(t, h, `{"recipe":"cpu-high","window":"1s"}`)
	waitState(t, h, id, "done")
	page := do(h, http.MethodGet, "/sessions/"+id+"/report", "", nil).Body.String()
	if !strings.Contains(page, `href="report.csv"`) || !strings.Contains(page, `href="report.json"`) {
		t.Errorf("registered csv or json missing from the page")
	}
	if strings.Contains(page, `href="report.docx"`) || strings.Contains(page, `href="report.pdf"`) {
		t.Errorf("a format with no exporter is linked")
	}
}

// TestReportLinksResolveUnderPrefix is review A1: with BasePath the page is served under the prefix, and each export link
// resolves, against the page URL, to the export route of RFC-0009 §4.2 (GET /sessions/{id}/{file}).
func TestReportLinksResolveUnderPrefix(t *testing.T) {
	const prefix = "/debug/gopherscope"
	exp := map[string]report.Exporter{"csv": nil, "docx": nil, "pdf": nil}
	h := New(fakeSvc{}, Config{Authorize: allowAll, Store: NewMemStore(5, 64<<20), BasePath: prefix, Exporters: exp})
	id := startSession(t, h, `{"recipe":"cpu-high","window":"1s"}`)
	waitState(t, h, id, "done")
	page := do(h, http.MethodGet, "/sessions/"+id+"/report", "", nil).Body.String()
	pageURL, err := url.Parse("http://host" + prefix + "/sessions/" + id + "/report")
	if err != nil {
		t.Fatal(err)
	}
	links := regexp.MustCompile(`href="(report\.(json|csv|docx|pdf))"`).FindAllStringSubmatch(page, -1)
	if len(links) != 4 {
		t.Fatalf("export links = %d, want 4", len(links))
	}
	for _, m := range links {
		ref, err := url.Parse(m[1])
		if err != nil {
			t.Fatal(err)
		}
		got := pageURL.ResolveReference(ref)
		if want := prefix + "/sessions/" + id + "/" + m[1]; got.Path != want {
			t.Errorf("%s resolves to %s, want %s", m[1], got.Path, want)
		}
		req := httptest.NewRequest(http.MethodGet, strings.TrimPrefix(got.Path, prefix), nil)
		if _, pattern := (&api{}).routes().Handler(req); pattern != "GET /sessions/{id}/{file}" {
			t.Errorf("%s is served by %q, not by the export route", m[1], pattern)
		}
	}
}

// TestReportPageRenderFailure is review B2: a failed render is a 500 internal in the error shape of §6, and no page is
// written. The failure is injected through renderReport.
func TestReportPageRenderFailure(t *testing.T) {
	saved := renderReport
	renderReport = func(io.Writer, *report.Report, html.Options) error { return errors.New("injected") }
	defer func() { renderReport = saved }()
	h := New(fakeSvc{}, testCfg())
	id := startSession(t, h, `{"recipe":"cpu-high","window":"1s"}`)
	waitState(t, h, id, "done")
	rec := do(h, http.MethodGet, "/sessions/"+id+"/report", "", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", rec.Code)
	}
	checkErrCode(t, rec, codeInternal)
}

// TestExportCSVRoute is the CSV route of RFC-0011 §5 R2 and R7 with the real exporter: 200, the media type, the attachment name, the BOM and
// the header of DER-02 §5; a table that is not "top" or a profile the session did not take answers 404 not_found.
func TestExportCSVRoute(t *testing.T) {
	cfg := testCfg()
	cfg.Exporters = map[string]report.Exporter{"csv": csv.New()}
	h := New(fakeSvc{}, cfg)
	id := startSession(t, h, `{"recipe":"cpu-high"}`)
	waitState(t, h, id, "done")

	rec := do(h, http.MethodGet, "/sessions/"+id+"/report.csv", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("report.csv: status %d, body %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !fileNameOK(cd, "csv") {
		t.Errorf("Content-Disposition = %q", cd)
	}
	body := rec.Body.Bytes()
	if !bytes.HasPrefix(body, []byte("\xEF\xBB\xBF")) {
		t.Fatalf("body does not start with the BOM")
	}
	if first := strings.SplitN(string(body[3:]), "\n", 2)[0]; !strings.HasPrefix(first, "session_id,service,finished_at,code,") {
		t.Errorf("header = %q", first)
	}
	if rec := do(h, http.MethodGet, "/sessions/"+id+"/report.csv?table=cpu&profile=cpu", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("table other than top: status %d, want 404", rec.Code)
	} else {
		checkErrCode(t, rec, "not_found")
	}
	if rec := do(h, http.MethodGet, "/sessions/"+id+"/report.csv?table=top&profile=heap", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("profile not taken: status %d, want 404", rec.Code)
	} else {
		checkErrCode(t, rec, "not_found")
	}
}

// TestExportDOCXRoute serves report.docx with the media type and the attachment name of RFC-0011 R4 and R7, as a ZIP package.
func TestExportDOCXRoute(t *testing.T) {
	cfg := testCfg()
	cfg.Exporters = map[string]report.Exporter{"docx": docx.New()}
	h := New(fakeSvc{}, cfg)
	id := startSession(t, h, `{"recipe":"cpu-high"}`)
	waitState(t, h, id, "done")

	rec := do(h, http.MethodGet, "/sessions/"+id+"/report.docx", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("report.docx: status %d, body %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/vnd.openxmlformats-officedocument.wordprocessingml.document" {
		t.Errorf("Content-Type = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !fileNameOK(cd, "docx") {
		t.Errorf("Content-Disposition = %q", cd)
	}
	if !bytes.HasPrefix(rec.Body.Bytes(), []byte("PK\x03\x04")) {
		t.Errorf("body is not a ZIP package")
	}
}
