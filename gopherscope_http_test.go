// File gopherscope_http_test.go checks the wiring of the Scope to the HTTP API (BE-F2-002, BE-F2-003): the handlers of Handler and
// HandlerAt are closed without an authorizer (ADR-0011) and open with WithInsecureNoAuth, the API served over the Scope's own sessions
// returns a valid report with the trigger manual, the raw profile of a session parses, and the Service adapter keeps the id and the actor.

package gopherscope

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/httpapi"
	"github.com/fsvxavier/gopherscope/render/csv"
	"github.com/fsvxavier/gopherscope/report"
)

// waitDone polls GET /sessions/{id} of srv until the session is done, and fails the test after 30 s.
func waitDone(t *testing.T, srv *httptest.Server, id string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		resp, err := srv.Client().Get(srv.URL + "/sessions/" + id)
		if err != nil {
			t.Fatal(err)
		}
		var s struct {
			State string `json:"state"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&s)
		_ = resp.Body.Close()
		if s.State == "done" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("session %s did not finish in 30 s; state %q", id, s.State)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// startAndWait posts a cpu-high session of 200 ms to srv, waits for it to finish and returns its id. The window only has to be a
// positive duration the API accepts, so the test does not wait a second for every session.
func startAndWait(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	resp, err := srv.Client().Post(srv.URL+"/sessions", "application/json", strings.NewReader(`{"recipe":"cpu-high","window":"200ms"}`))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST /sessions: status %d, want 202", resp.StatusCode)
	}
	waitDone(t, srv, out.ID)
	return out.ID
}

// TestHandlerClosedByDefault (ADR-0011): without an authorizer every route of Handler and HandlerAt answers 403 and no session starts.
// With WithInsecureNoAuth the same routes answer, and the warning of the insecure switch is written. Both handlers are the one API.
func TestHandlerClosedByDefault(t *testing.T) {
	closed, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for name, h := range map[string]http.Handler{"Handler": closed.Handler(), "HandlerAt": closed.HandlerAt("/debug/gs")} {
		for _, row := range []struct{ method, path string }{{http.MethodPost, "/sessions"}, {http.MethodGet, "/healthz"}, {http.MethodGet, "/nope"}} {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(row.method, row.path, strings.NewReader(`{"recipe":"cpu-high"}`)))
			if rec.Code != http.StatusForbidden {
				t.Errorf("%s: %s %s status %d, want 403", name, row.method, row.path, rec.Code)
			}
		}
	}

	var logs bytes.Buffer
	open, err := New(WithInsecureNoAuth(), WithLogger(slog.New(slog.NewJSONHandler(&logs, nil))))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	open.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusNoContent {
		t.Errorf("insecure: GET /healthz status %d, want 204", rec.Code)
	}
	if !strings.Contains(logs.String(), `"msg":"gopherscope.insecure"`) {
		t.Errorf("insecure: no gopherscope.insecure record: %q", logs.String())
	}
}

// TestHandlerWired serves the API over the Scope's own sessions: a session of 1 s ends done, and its report.json is a valid report
// that names the session and carries the trigger manual (RFC-0009 §4.2, DER-02 §2).
func TestHandlerWired(t *testing.T) {
	s, err := New(WithService("checkout"), WithInsecureNoAuth())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()

	id := startAndWait(t, srv)
	resp, err := srv.Client().Get(srv.URL + "/sessions/" + id + "/report.json")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("report.json: status %d, read error %v", resp.StatusCode, err)
	}
	rep, err := report.Decode(body)
	if err != nil {
		t.Fatalf("report.json is not a valid report: %v", err)
	}
	if rep.Session.ID != id {
		t.Errorf("session id %q, want %q", rep.Session.ID, id)
	}
	if rep.Session.Trigger != report.TriggerManual {
		t.Errorf("session trigger %q, want manual", rep.Session.Trigger)
	}
	if rep.Session.Service != "checkout" {
		t.Errorf("session service %q, want checkout", rep.Session.Service)
	}
}

// TestHandlerAt: HandlerAt returns the same API as Handler, built once: a Scope has one store and one runner, so the limits of the API are
// not multiplied by the prefixes (BE-F2-003, achado B2). The prefix is stripped by TestHandlerAtPrefix (BE-F2-006, achado B1).
func TestHandlerAt(t *testing.T) {
	s, err := New(WithInsecureNoAuth())
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.HandlerAt("/debug/gs").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusNoContent {
		t.Errorf("healthz under the prefix handler: status %d, want 204", rec.Code)
	}
}

// TestRawProfileDownload: the raw CPU profile of a finished session is a pprof profile that the library analyzes.
func TestRawProfileDownload(t *testing.T) {
	s, err := New(WithInsecureNoAuth())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	id := startAndWait(t, srv)

	resp, err := srv.Client().Get(srv.URL + "/sessions/" + id + "/profiles/cpu")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("cpu profile: status %d, read error %v", resp.StatusCode, err)
	}
	// The library's own reader is the check: the bytes must analyze as a CPU profile (pprof is read only in analysis, ADR-0003).
	in := []analysis.Input{{Kind: report.KindCPU, Name: string(report.KindCPU), Data: data}}
	if _, err := s.Analyze(context.Background(), in); err != nil {
		t.Fatalf("Analyze rejects the raw profile: %v", err)
	}
}

// TestScopeServiceKeepsMeta: the Service adapter runs the session with the id and the actor it is given, and returns the raw profiles
// with the report, so a failed session keeps them too.
func TestScopeServiceKeepsMeta(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	rc, ok := collector.Named("cpu-high")
	if !ok {
		t.Fatal("cpu-high recipe missing")
	}
	rc.Window = 200 * time.Millisecond
	res := scopeService{s}.Session(context.Background(), rc, httpapi.Meta{ID: "abc123", Actor: "ana", Trigger: string(report.TriggerManual)})
	if res.Err != nil {
		t.Fatalf("session failed: %v", res.Err)
	}
	if res.Report == nil || res.Report.Session.ID != "abc123" || res.Report.Session.Actor != "ana" {
		t.Fatalf("report session = %+v, want id abc123 and actor ana", res.Report)
	}
	if len(res.Raw) == 0 {
		t.Error("no raw profiles returned with the report")
	}
}

// TestScopeServiceBusy: while a session runs, the adapter reports ErrBusy and the report is absent.
func TestScopeServiceBusy(t *testing.T) {
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	rc, ok := collector.Named("cpu-high")
	if !ok {
		t.Fatal("cpu-high recipe missing")
	}
	rc.Window = 500 * time.Millisecond
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = s.Run(context.Background(), rc)
	}()
	for !s.coll.Busy() {
		time.Sleep(time.Millisecond)
	}
	res := scopeService{s}.Session(context.Background(), rc, httpapi.Meta{ID: "b"})
	if res.Report != nil || !errors.Is(res.Err, ErrBusy) {
		t.Errorf("busy adapter: report %v, err %v; want no report and ErrBusy", res.Report, res.Err)
	}
	<-done
}

// TestHandlerAtPrefix checks that HandlerAt serves the API under its prefix (RFC-0009 §5 R3, T4): the health check and the home page
// answer under the prefix, and the bare prefix goes to the prefix with a slash.
func TestHandlerAtPrefix(t *testing.T) {
	s, err := New(WithInsecureNoAuth())
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/debug/gs/", s.HandlerAt("/debug/gs"))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for path, want := range map[string]int{"/debug/gs/healthz": http.StatusNoContent, "/debug/gs/": http.StatusOK} {
		resp, err := client.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("GET %s: status %d, want %d", path, resp.StatusCode, want)
		}
	}
}

// TestTrustProxyOption checks WithTrustProxy: the Location of the form carries the prefix that a proxy sends in X-Forwarded-Prefix,
// and without the option the header is ignored, because any client can send it (RFC-0009 §5 R3). Each case waits for its session to end,
// so the next one starts with none running.
func TestTrustProxyOption(t *testing.T) {
	for _, trust := range []bool{false, true} {
		opts := []Option{WithInsecureNoAuth()}
		if trust {
			opts = append(opts, WithTrustProxy())
		}
		s, err := New(opts...)
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(s.Handler())
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/sessions", strings.NewReader("recipe=cpu-high&window=200ms"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "text/html")
		req.Header.Set("X-Forwarded-Prefix", "/svc/gs")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		loc := resp.Header.Get("Location")
		if got := strings.HasPrefix(loc, "/svc/gs/sessions/"); got != trust {
			t.Errorf("trust=%v: Location %q, prefixed=%v", trust, loc, got)
		}
		id := strings.TrimSuffix(loc[strings.Index(loc, "sessions/")+len("sessions/"):], "/report")
		waitReportReady(t, srv, id)
		srv.Close()
	}
}

// waitReportReady polls report.json of session id until it is 200, which is when its session has ended.
func waitReportReady(t *testing.T, srv *httptest.Server, id string) {
	t.Helper()
	for range 250 {
		resp, err := srv.Client().Get(srv.URL + "/sessions/" + id + "/report.json")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("session %s did not end", id)
}

// TestCSVRouteWired serves the CSV of a session of the Scope through its public handler (RFC-0011 §5 R2, R7): 200, the media type, the
// BOM, the header of DER-02 §5 and the attachment name; the top table of the cpu profile answers 200 too.
func TestCSVRouteWired(t *testing.T) {
	s, err := New(WithService("checkout"), WithInsecureNoAuth())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	id := startAndWait(t, srv)

	resp, err := srv.Client().Get(srv.URL + "/sessions/" + id + "/report.csv")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("report.csv: status %d, read error %v", resp.StatusCode, err)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	if cd := resp.Header.Get("Content-Disposition"); !regexp.MustCompile(`^attachment; filename="gopherscope-checkout-\d{8}-\d{6}-INTERNO\.csv"$`).MatchString(cd) {
		t.Errorf("Content-Disposition = %q", cd)
	}
	if !bytes.HasPrefix(body, []byte("\xEF\xBB\xBF")) {
		t.Fatalf("body does not start with the BOM")
	}
	header := strings.SplitN(string(bytes.TrimPrefix(body, []byte("\xEF\xBB\xBF"))), "\n", 2)[0]
	if want := strings.Join(csv.Columns[:], ","); strings.TrimRight(header, "\r") != want {
		t.Errorf("header = %q, want %q", header, want)
	}

	top, err := srv.Client().Get(srv.URL + "/sessions/" + id + "/report.csv?table=top&profile=cpu")
	if err != nil {
		t.Fatal(err)
	}
	_ = top.Body.Close()
	if top.StatusCode != http.StatusOK {
		t.Errorf("top table of cpu: status %d, want 200", top.StatusCode)
	}
}

// TestDOCXRouteWired serves the DOCX of a session of the Scope through its public handler, with no option (RFC-0011 §4.1 registers it by
// default, R7): 200, the media type of RFC-0011 R4, the attachment name, and a ZIP package.
func TestDOCXRouteWired(t *testing.T) {
	s, err := New(WithService("checkout"), WithInsecureNoAuth())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	id := startAndWait(t, srv)

	resp, err := srv.Client().Get(srv.URL + "/sessions/" + id + "/report.docx")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("report.docx: status %d, read error %v", resp.StatusCode, err)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/vnd.openxmlformats-officedocument.wordprocessingml.document" {
		t.Errorf("Content-Type = %q", ct)
	}
	if cd := resp.Header.Get("Content-Disposition"); !regexp.MustCompile(`^attachment; filename="gopherscope-checkout-\d{8}-\d{6}-INTERNO\.docx"$`).MatchString(cd) {
		t.Errorf("Content-Disposition = %q", cd)
	}
	if !bytes.HasPrefix(body, []byte("PK\x03\x04")) {
		t.Errorf("body is not a ZIP package")
	}
}

// fileExporter is a report.Exporter for the options tests: it has a format and writes its own text.
type fileExporter struct {
	format, text string
}

// Format implements report.Exporter.
func (f fileExporter) Format() string { return f.format }

// ContentType implements report.Exporter.
func (f fileExporter) ContentType() string { return "text/plain" }

// Export implements report.Exporter by writing the text.
func (f fileExporter) Export(_ context.Context, w io.Writer, _ *report.Report, _ report.ExportOptions) error {
	_, err := io.WriteString(w, f.text)
	return err
}

// TestWithExporterOptions is the contract of WithExporter (RFC-0011 §4.1, RFC-0001): a nil exporter, json and an unknown format are
// refused; two exporters of one format make New fail, naming WithExporter; a WithExporter of "pdf" is served, and one of "csv" replaces
// the default CSV exporter.
func TestWithExporterOptions(t *testing.T) {
	if _, err := New(WithExporter(nil)); err == nil {
		t.Error("nil exporter: no error")
	}
	if _, err := New(WithExporter(fileExporter{format: "json"})); err == nil {
		t.Error("json exporter: no error (json cannot be replaced)")
	}
	if _, err := New(WithExporter(fileExporter{format: "xlsx"})); err == nil {
		t.Error("unknown format: no error")
	}
	_, err := New(WithExporter(fileExporter{format: "pdf", text: "a"}), WithExporter(fileExporter{format: "pdf", text: "b"}))
	if err == nil || !strings.Contains(err.Error(), "WithExporter") {
		t.Errorf("two exporters of one format: error %v, want one that names WithExporter", err)
	}

	s, err := New(WithInsecureNoAuth(), WithExporter(fileExporter{format: "pdf", text: "%PDF-fake"}), WithExporter(fileExporter{format: "csv", text: "replaced"}))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	id := startAndWait(t, srv)
	for ext, want := range map[string]string{"pdf": "%PDF-fake", "csv": "replaced"} {
		resp, err := srv.Client().Get(srv.URL + "/sessions/" + id + "/report." + ext)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || string(body) != want {
			t.Errorf("report.%s: status %d, body %q, want 200 and %q", ext, resp.StatusCode, body, want)
		}
	}
}
