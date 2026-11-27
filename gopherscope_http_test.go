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
	"strings"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/httpapi"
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

// startAndWait posts a cpu-high session of 1 s to srv, waits for it to finish and returns its id.
func startAndWait(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	resp, err := srv.Client().Post(srv.URL+"/sessions", "application/json", strings.NewReader(`{"recipe":"cpu-high","window":"1s"}`))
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
// not multiplied by the prefixes (BE-F2-003, achado B2). The prefix itself is not used yet (BE-F2-006, achado B1).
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
