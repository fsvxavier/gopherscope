// File handler_test.go checks the security headers on every response (RFC-0009 §5 R6), the origin check of the state-changing
// methods (R7, T5), the downloads, the profiles, the readiness of the report (§4.2) and the error paths of the handlers.

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
)

// TestCrossOriginLogged: a state change from another site is refused with 403 and logged as gopherscope.denied at Warn, with reason
// cross_origin and the remote address (RFC-0012 §8). The log keeps no header, token or query, and no err field.
func TestCrossOriginLogged(t *testing.T) {
	var logs syncBuf
	cfg := testCfg()
	cfg.Logger = slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	h := New(fakeSvc{}, cfg)
	for _, hdr := range []map[string]string{{"Sec-Fetch-Site": "cross-site"}, {"Origin": "https://evil.example"}} {
		req := httptest.NewRequest(http.MethodPost, "/sessions?token=s3cr3t", strings.NewReader(`{"recipe":"cpu-high"}`))
		req.Header.Set("Authorization", "Bearer s3cr3t")
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("cross-origin %v: status %d, want 403", hdr, rec.Code)
		}
	}
	denied := logRecords(t, logs.String(), "gopherscope.denied")
	if len(denied) != 2 {
		t.Fatalf("gopherscope.denied records = %d, want 2: %s", len(denied), logs.String())
	}
	for _, d := range denied {
		if d["level"] != "WARN" || d["reason"] != "cross_origin" || d["remote"] == "" {
			t.Errorf("gopherscope.denied = %v, want Warn with reason cross_origin and remote", d)
		}
		if _, ok := d["err"]; ok {
			t.Errorf("gopherscope.denied has err, want none: %v", d)
		}
	}
	if strings.Contains(logs.String(), "s3cr3t") {
		t.Errorf("the log keeps a header or a query value: %s", logs.String())
	}
}

// TestCrossOriginAfterAuthorizer: a request that the authorizer refuses is logged once, with reason unauthorized, and never reaches the
// origin check (RFC-0012 §5 R1, §8).
func TestCrossOriginAfterAuthorizer(t *testing.T) {
	var logs syncBuf
	cfg := testCfg()
	cfg.Logger = slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg.Authorize = deny("no")
	req := httptest.NewRequest(http.MethodPost, "/sessions", strings.NewReader(`{"recipe":"cpu-high"}`))
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	New(fakeSvc{}, cfg).ServeHTTP(rec, req)
	denied := logRecords(t, logs.String(), "gopherscope.denied")
	if rec.Code != http.StatusForbidden || len(denied) != 1 || denied[0]["reason"] != "unauthorized" {
		t.Errorf("status %d, denied %v: want 403 and one record with reason unauthorized", rec.Code, denied)
	}
}

// fakeExp is a report.Exporter for the tests: it writes csvText, or fails when fail is set.
type fakeExp struct {
	format string
	fail   bool
	late   bool // writes a first part and then fails, as an exporter that breaks after the first byte
}

// Format implements report.Exporter.
func (e fakeExp) Format() string { return e.format }

// ContentType implements report.Exporter.
func (e fakeExp) ContentType() string { return "text/" + e.format }

// Export implements report.Exporter.
func (e fakeExp) Export(_ context.Context, w io.Writer, _ *report.Report, _ report.ExportOptions) error {
	if e.fail {
		return errStub
	}
	if e.late {
		_, _ = io.WriteString(w, "kind,value\n")
		return errStub
	}
	_, err := io.WriteString(w, "kind,value\n")
	return err
}

// TestHeadersEverywhere is R6: every response, including 200, 204, 403, 404 and 405, carries the four headers.
func TestHeadersEverywhere(t *testing.T) {
	h := New(fakeSvc{}, testCfg())
	want := map[string]string{
		"Cache-Control":           "no-store",
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "no-referrer",
		"Content-Security-Policy": contentSecurityPolicy,
	}
	cases := []struct {
		name, method, path string
		hdr                map[string]string
	}{
		{"home 200", http.MethodGet, "/", nil},
		{"healthz 204", http.MethodGet, "/healthz", nil},
		{"unknown 404", http.MethodGet, "/nope", nil},
		{"put 405", http.MethodPut, "/sessions", nil},
		{"cross-site 403", http.MethodPost, "/sessions", map[string]string{"Sec-Fetch-Site": "cross-site"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := do(h, c.method, c.path, "", c.hdr)
			for k, v := range want {
				if got := rec.Header().Get(k); got != v {
					t.Errorf("%s = %q, want %q", k, got, v)
				}
			}
		})
	}
}

// TestCrossOrigin is T5 and R7: POST and DELETE from another site get 403; a same-origin, none or header-less request passes;
// GET is never refused for its origin.
func TestCrossOrigin(t *testing.T) {
	h := New(fakeSvc{}, testCfg())
	const body = `{"recipe":"cpu-high"}`
	refused := []struct {
		name, method string
		hdr          map[string]string
	}{
		{"POST cross-site", http.MethodPost, map[string]string{"Sec-Fetch-Site": "cross-site"}},
		{"POST same-site", http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-site"}},
		{"POST foreign Origin", http.MethodPost, map[string]string{"Origin": "https://evil.example"}},
		{"POST Origin null", http.MethodPost, map[string]string{"Origin": "null"}},
		{"DELETE cross-site", http.MethodDelete, map[string]string{"Sec-Fetch-Site": "cross-site"}},
		{"DELETE foreign Origin", http.MethodDelete, map[string]string{"Origin": "https://evil.example"}},
	}
	for _, c := range refused {
		t.Run(c.name, func(t *testing.T) {
			path := "/sessions"
			if c.method == http.MethodDelete {
				path = "/sessions/nope"
			}
			rec := do(h, c.method, path, body, c.hdr)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("status %d, want 403", rec.Code)
			}
			checkErrCode(t, rec, "unauthorized")
		})
	}

	allowed := []struct {
		name string
		hdr  map[string]string
	}{
		{"same-origin", map[string]string{"Sec-Fetch-Site": "same-origin"}},
		{"none", map[string]string{"Sec-Fetch-Site": "none"}},
		{"no headers (curl)", nil},
		{"same Origin as Host", map[string]string{"Origin": "http://example.com"}},
	}
	for _, c := range allowed {
		t.Run(c.name, func(t *testing.T) {
			rec := do(h, http.MethodPost, "/sessions", body, c.hdr)
			if rec.Code != http.StatusAccepted {
				t.Fatalf("status %d, want 202; body %s", rec.Code, rec.Body)
			}
			var out struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			waitState(t, h, out.ID, "done") // one session at a time: let this one end before the next POST
		})
	}

	// GET is never refused for its origin, even from another site.
	if rec := do(h, http.MethodGet, "/", "", map[string]string{"Sec-Fetch-Site": "cross-site"}); rec.Code != http.StatusOK {
		t.Errorf("GET cross-site: status %d, want 200", rec.Code)
	}
}

// TestNewIDFails covers the error path of POST /sessions when crypto/rand fails: 500 with the internal code.
func TestNewIDFails(t *testing.T) {
	saved := randRead
	randRead = func([]byte) (int, error) { return 0, errStub }
	defer func() { randRead = saved }()

	h := New(fakeSvc{}, testCfg())
	rec := do(h, http.MethodPost, "/sessions", `{"recipe":"cpu-high"}`, nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", rec.Code)
	}
	checkErrCode(t, rec, "internal")
}

// TestReportReadiness is the 409 not_ready rule: a running session has no report yet; a failed one with a report serves it; a failed
// one without a report, and a canceled one, answer 404.
func TestReportReadiness(t *testing.T) {
	release := make(chan struct{})
	h := New(fakeSvc{fn: func(ctx context.Context, rc collector.Recipe, meta Meta) Result {
		<-release
		return Result{Err: errStub, Report: doneReport(rc, meta)}
	}}, testCfg())
	id := startSession(t, h, `{"recipe":"cpu-high"}`)
	// A page gets the waiting page, which asks again (RFC-0009 §5 R4); a JSON client keeps the 409 of §4.2.
	rec := do(h, http.MethodGet, "/sessions/"+id+"/report", "", map[string]string{"Accept": "text/html"})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<meta http-equiv="refresh" content="2">`) {
		t.Fatalf("report page while running: status %d, want 200 with the waiting page", rec.Code)
	}
	// Accept without text/html, or no Accept at all, keeps the 409 (RFC-0009 §10.1, BE-F2-005 item 3).
	for _, hdr := range []map[string]string{{"Accept": "application/json"}, {"Accept": "*/*"}, nil} {
		rec = do(h, http.MethodGet, "/sessions/"+id+"/report", "", hdr)
		if rec.Code != http.StatusConflict {
			t.Fatalf("report while running with Accept %v: status %d, want 409", hdr, rec.Code)
		}
		checkErrCode(t, rec, "not_ready")
	}
	close(release)
	waitState(t, h, id, "failed")
	if rec := do(h, http.MethodGet, "/sessions/"+id+"/report", "", nil); rec.Code != http.StatusOK {
		t.Errorf("report of a failed session with a report: status %d, want 200", rec.Code)
	}
	if rec := do(h, http.MethodGet, "/sessions/"+id, "", nil); !strings.Contains(rec.Body.String(), `"error":"stub failure"`) {
		t.Errorf("GET of a failed session does not show its error: %s", rec.Body)
	}

	noReport := New(fakeSvc{fn: func(context.Context, collector.Recipe, Meta) Result {
		return Result{Err: errStub}
	}}, testCfg())
	id2 := startSession(t, noReport, `{"recipe":"cpu-high"}`)
	waitState(t, noReport, id2, "failed")
	// A failed session without a report shows its error in the page (RFC-0010 §6).
	if rec := do(noReport, http.MethodGet, "/sessions/"+id2+"/report", "", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "stub failure") {
		t.Errorf("report page of a failed session without a report: status %d, want 200 with the error", rec.Code)
	}
	if rec := do(noReport, http.MethodGet, "/sessions/"+id2+"/report.json", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("report.json of a failed session without a report: status %d, want 404", rec.Code)
	}
}

// TestExporters covers the report formats of §4.2: a registered exporter gives 200 with its type and a file name; a failing exporter
// gives 500; a format that is known but not registered gives 404 exporter_unavailable; a session still running gives 409 not_ready.
func TestExporters(t *testing.T) {
	release := make(chan struct{})
	h := New(fakeSvc{fn: func(ctx context.Context, rc collector.Recipe, meta Meta) Result {
		<-release
		return Result{Report: doneReport(rc, meta)}
	}}, Config{Store: NewMemStore(5, 64<<20), Authorize: allowAll, Exporters: map[string]report.Exporter{
		"csv": fakeExp{format: "csv"},
		"pdf": fakeExp{format: "pdf", fail: true},
	}})
	running := startSession(t, h, `{"recipe":"cpu-high"}`)
	if rec := do(h, http.MethodGet, "/sessions/"+running+"/report.csv", "", nil); rec.Code != http.StatusConflict {
		t.Fatalf("csv while running: status %d, want 409", rec.Code)
	}
	close(release)
	waitState(t, h, running, "done")

	rec := do(h, http.MethodGet, "/sessions/"+running+"/report.csv", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("csv: status %d, want 200; body %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/csv" {
		t.Errorf("csv Content-Type = %q, want text/csv", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !fileNameOK(cd, "csv") {
		t.Errorf("csv Content-Disposition = %q", cd)
	}
	if rec.Body.String() != "kind,value\n" {
		t.Errorf("csv body = %q", rec.Body)
	}
	if rec := do(h, http.MethodGet, "/sessions/"+running+"/report.pdf", "", nil); rec.Code != http.StatusInternalServerError {
		t.Errorf("pdf whose exporter fails: status %d, want 500", rec.Code)
	} else {
		checkErrCode(t, rec, "internal")
	}
	if rec := do(h, http.MethodGet, "/sessions/"+running+"/report.docx", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("docx without exporter: status %d, want 404", rec.Code)
	} else {
		checkErrCode(t, rec, "exporter_unavailable")
	}
	if rec := do(h, http.MethodGet, "/sessions/nope/report.csv", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("csv of a missing session: status %d, want 404", rec.Code)
	}
}

// TestJSONDownload is the download of §4.2: Content-Disposition with the file name, the body is Report.MarshalJSON, and a report that
// fails validation answers 500 internal.
func TestJSONDownload(t *testing.T) {
	h := New(fakeSvc{}, testCfg())
	id := startSession(t, h, `{"recipe":"cpu-high"}`)
	waitState(t, h, id, "done")
	rec := do(h, http.MethodGet, "/sessions/"+id+"/report.json", "", nil)
	if cd := rec.Header().Get("Content-Disposition"); !fileNameOK(cd, "json") {
		t.Errorf("Content-Disposition = %q", cd)
	}
	back, err := report.Decode(rec.Body.Bytes())
	if err != nil {
		t.Fatalf("body is not a valid report: %v", err)
	}
	if back.Session.ID != id {
		t.Errorf("report session id = %q, want %q", back.Session.ID, id)
	}

	bad := New(fakeSvc{fn: func(_ context.Context, rc collector.Recipe, meta Meta) Result {
		r := doneReport(rc, meta)
		r.Session.Trigger = report.Trigger("bogus")
		return Result{Report: r}
	}}, testCfg())
	badID := startSession(t, bad, `{"recipe":"cpu-high"}`)
	waitState(t, bad, badID, "done")
	rec = do(bad, http.MethodGet, "/sessions/"+badID+"/report.json", "", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("invalid report: status %d, want 500", rec.Code)
	}
	checkErrCode(t, rec, "internal")
}

// TestProfiles is the profile route of §4.2: the body is the raw profile, and a missing or skipped kind is 404.
func TestProfiles(t *testing.T) {
	h := New(fakeSvc{}, testCfg())
	id := startSession(t, h, `{"recipe":"cpu-high"}`)
	waitState(t, h, id, "done")
	rec := do(h, http.MethodGet, "/sessions/"+id+"/profiles/cpu", "", nil)
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), []byte("pprof-bytes")) {
		t.Fatalf("cpu profile: status %d body %q", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Errorf("Content-Type = %q, want application/octet-stream", ct)
	}
	if rec := do(h, http.MethodGet, "/sessions/"+id+"/profiles/mutex", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("absent kind: status %d, want 404", rec.Code)
	}
	if rec := do(h, http.MethodGet, "/sessions/nope/profiles/cpu", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("missing session: status %d, want 404", rec.Code)
	}
}

// TestUnknownAndMethods covers the fallback of the mux: an unknown path gives 404 not_found, and a known path with another method
// gives 405 with the methods it accepts in Allow.
func TestUnknownAndMethods(t *testing.T) {
	h := New(fakeSvc{}, testCfg())
	if rec := do(h, http.MethodDelete, "/healthz", "", nil); rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET" {
		t.Errorf("DELETE /healthz: status %d Allow %q, want 405 GET", rec.Code, rec.Header().Get("Allow"))
	}
	if rec := do(h, http.MethodPut, "/sessions/x", "", nil); rec.Header().Get("Allow") != "GET, DELETE" {
		t.Errorf("PUT /sessions/x: Allow %q, want GET, DELETE", rec.Header().Get("Allow"))
	}
	if rec := do(h, http.MethodPut, "/sessions", "", nil); rec.Header().Get("Allow") != "POST" {
		t.Errorf("PUT /sessions: Allow %q, want POST", rec.Header().Get("Allow"))
	}
	if rec := do(h, http.MethodGet, "/nope/deeper", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown path: status %d, want 404", rec.Code)
	}
}

// TestSessionViewFields checks that GET /sessions/{id} carries the DER-02 §2 fields, and that a session that is still running
// reports its state and recipe without a report behind it.
func TestSessionViewFields(t *testing.T) {
	release := make(chan struct{})
	h := New(fakeSvc{fn: func(ctx context.Context, rc collector.Recipe, meta Meta) Result {
		<-release
		return Result{Report: doneReport(rc, meta)}
	}}, testCfg())
	id := startSession(t, h, `{"recipe":"cpu-high"}`)
	rec := do(h, http.MethodGet, "/sessions/"+id, "", nil)
	for _, field := range []string{`"id"`, `"state":"collecting"`, `"recipe":"cpu-high"`, `"trigger":"manual"`, `"started_at"`} {
		if !strings.Contains(rec.Body.String(), field) {
			t.Errorf("GET body lacks %s: %s", field, rec.Body)
		}
	}
	close(release)
	waitState(t, h, id, "done")
	rec = do(h, http.MethodGet, "/sessions/"+id, "", nil)
	if !strings.Contains(rec.Body.String(), `"service":"checkout"`) {
		t.Errorf("finished session does not carry the report's session fields: %s", rec.Body)
	}
}

// fileNameOK reports whether cd is the attachment name of RFC-0011 R7 for ext: gopherscope-<service>-<AAAAMMDD-HHMMSS>-INTERNO.<ext>.
func fileNameOK(cd, ext string) bool {
	return regexp.MustCompile(`^attachment; filename="gopherscope-[a-z0-9-]+-\d{8}-\d{6}-INTERNO\.` + ext + `"$`).MatchString(cd)
}

// TestExportFailsAfterFirstByte is RFC-0011 §10.1 (h): when the exporter fails after it wrote, the status stays 200, the body is the part
// that went out, and the only trace is the gopherscope.export_failed record; the security headers are the ones of every route.
func TestExportFailsAfterFirstByte(t *testing.T) {
	var logs syncBuf
	cfg := Config{Store: NewMemStore(5, 64<<20), Authorize: allowAll, Logger: slog.New(slog.NewJSONHandler(&logs, nil)),
		Exporters: map[string]report.Exporter{"csv": fakeExp{format: "csv", late: true}}}
	h := New(fakeSvc{}, cfg)
	id := startSession(t, h, `{"recipe":"cpu-high"}`)
	waitState(t, h, id, "done")
	rec := do(h, http.MethodGet, "/sessions/"+id+"/report.csv", "", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "kind,value\n" {
		t.Errorf("late failure: status %d body %q, want 200 and the part written", rec.Code, rec.Body)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("late failure: security headers missing: %v", rec.Header())
	}
	if !strings.Contains(logs.String(), "gopherscope.export_failed") {
		t.Errorf("log = %q, want gopherscope.export_failed", logs.String())
	}
}

// TestExporterHint checks that 404 exporter_unavailable names what to import or register (RFC-0011 §6).
func TestExporterHint(t *testing.T) {
	h := New(fakeSvc{fn: func(ctx context.Context, rc collector.Recipe, meta Meta) Result {
		return Result{Report: doneReport(rc, meta)}
	}}, Config{Store: NewMemStore(5, 64<<20), Authorize: allowAll})
	id := startSession(t, h, `{"recipe":"cpu-high"}`)
	waitState(t, h, id, "done")
	rec := do(h, http.MethodGet, "/sessions/"+id+"/report.pdf", "", nil)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "github.com/fsvxavier/gopherscope/exporters/pdf") {
		t.Errorf("report.pdf without exporter: %d %s, want 404 naming the pdf module", rec.Code, rec.Body.String())
	}
	if got := exporterHint("docx"); !strings.Contains(got, "WithExporter") {
		t.Errorf("exporterHint(docx) = %q, want it to name WithExporter", got)
	}
}
