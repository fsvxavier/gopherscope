// File auth_test.go checks the authorizer and the audit records of the API (RFC-0012 §5 R1, §8; RFC-0009 §9 T1, T2). Without an
// authorizer every route answers 403 and the Service is never called; a denied request reads none of its body; the reason of a
// denial stays in the log and out of the response; an allowed request carries its actor into the session and the log.

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/fsvxavier/gopherscope/collector"
)

// allowAll is the authorizer of the tests that are not about authorization: it lets every request through, with no actor.
func allowAll(*http.Request) (string, error) { return "", nil }

// deny returns an authorizer that refuses every request with the error msg.
func deny(msg string) func(*http.Request) (string, error) {
	return func(*http.Request) (string, error) { return "", errors.New(msg) }
}

// testCfg returns the Config of the tests that are not about limits: every request is allowed and the store keeps five sessions.
func testCfg() Config {
	return Config{Authorize: allowAll, Store: NewMemStore(5, 64<<20)}
}

// syncBuf is a bytes.Buffer that the session goroutine and the test can use at the same time.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

// Write implements io.Writer under the mutex.
func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

// String returns what was written so far.
func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// logRecords returns the JSON records of buf whose msg is msg, in the order written.
func logRecords(t *testing.T, buf string, msg string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf), "\n") {
		if line == "" {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("log line is not JSON: %v: %s", err, line)
		}
		if rec["msg"] == msg {
			out = append(out, rec)
		}
	}
	return out
}

// post sends POST /sessions with body to h and returns the response.
func post(h http.Handler, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/sessions", strings.NewReader(body)))
	return rec
}

// countReader is an endless request body that counts the bytes read from it.
type countReader struct{ n *int64 }

// Read implements io.Reader: it fills p and counts it.
func (c countReader) Read(p []byte) (int, error) {
	*c.n += int64(len(p))
	return len(p), nil
}

// TestClosedByDefault (T1): without an authorizer every route of RFC-0009 §4.2 answers 403 unauthorized, with the security headers, and
// the Service is never called. An unknown path and a wrong method are refused too, so nothing is reachable before the check.
func TestClosedByDefault(t *testing.T) {
	var calls atomic.Int32
	svc := fakeSvc{fn: func(context.Context, collector.Recipe, Meta) Result { calls.Add(1); return Result{} }}
	h := New(svc, Config{Store: NewMemStore(5, 64<<20)})
	rows := []struct{ method, path string }{
		{http.MethodGet, "/"},
		{http.MethodPost, "/sessions"},
		{http.MethodGet, "/sessions/abc"},
		{http.MethodDelete, "/sessions/abc"},
		{http.MethodGet, "/sessions/abc/report"},
		{http.MethodGet, "/sessions/abc/report.json"},
		{http.MethodGet, "/sessions/abc/profiles/cpu"},
		{http.MethodGet, "/healthz"},
		{http.MethodGet, "/no/such/route"},
		{http.MethodPut, "/sessions"},
	}
	for _, row := range rows {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(row.method, row.path, strings.NewReader(`{"recipe":"cpu-high"}`)))
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s: status %d, want 403", row.method, row.path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `"code":"unauthorized"`) {
			t.Errorf("%s %s: body %q has no unauthorized code", row.method, row.path, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s %s: Cache-Control %q on the 403, want no-store (R6 applies to every response)", row.method, row.path, got)
		}
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("the Service was called %d times without an authorizer, want 0", n)
	}
}

// TestAuthBeforeBody: a denied POST reads none of its body, so an anonymous client cannot make the server buffer a large upload.
func TestAuthBeforeBody(t *testing.T) {
	var read int64
	h := New(fakeSvc{}, Config{Store: NewMemStore(5, 64<<20), Authorize: deny("no")})
	req := httptest.NewRequest(http.MethodPost, "/sessions", countReader{n: &read})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d, want 403", rec.Code)
	}
	if read != 0 {
		t.Errorf("the denied POST read %d bytes of its body, want 0", read)
	}
}

// TestAuthorizerDenies (T2): an authorizer that refuses gives 403 unauthorized and no session is started.
func TestAuthorizerDenies(t *testing.T) {
	var calls atomic.Int32
	svc := fakeSvc{fn: func(context.Context, collector.Recipe, Meta) Result { calls.Add(1); return Result{} }}
	h := New(svc, Config{Store: NewMemStore(5, 64<<20), Authorize: deny("no")})
	rec := post(h, `{"recipe":"cpu-high","window":"1s"}`)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"code":"unauthorized"`) {
		t.Fatalf("status %d body %q, want 403 unauthorized", rec.Code, rec.Body.String())
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("the Service was called %d times for a denied request, want 0", n)
	}
}

// TestAuthorizerAllows (T2): an authorizer that allows with the actor "ana" gives the session that actor, in Meta.Actor.
func TestAuthorizerAllows(t *testing.T) {
	gotActor := make(chan string, 1)
	svc := fakeSvc{fn: func(_ context.Context, _ collector.Recipe, m Meta) Result { gotActor <- m.Actor; return Result{} }}
	cfg := Config{Store: NewMemStore(5, 64<<20), Authorize: func(*http.Request) (string, error) { return "ana", nil }}
	h := New(svc, cfg)
	if rec := post(h, `{"recipe":"cpu-high","window":"1s"}`); rec.Code != http.StatusAccepted {
		t.Fatalf("status %d, want 202", rec.Code)
	}
	if a := <-gotActor; a != "ana" {
		t.Errorf("the Service got actor %q, want ana", a)
	}
}

// TestDeniedMessageGeneric: the reason of a refusal stays in the log; the response carries only the fixed message.
func TestDeniedMessageGeneric(t *testing.T) {
	var logs syncBuf
	cfg := Config{Store: NewMemStore(5, 64<<20), Logger: slog.New(slog.NewJSONHandler(&logs, nil)),
		Authorize: deny("user bob lacks role sre")}
	rec := post(New(fakeSvc{}, cfg), `{"recipe":"cpu-high"}`)
	if strings.Contains(rec.Body.String(), "bob") || strings.Contains(rec.Body.String(), "sre") {
		t.Errorf("response leaks the authorizer's reason: %q", rec.Body.String())
	}
	if !strings.Contains(logs.String(), "user bob lacks role sre") {
		t.Errorf("the log does not keep the authorizer's reason: %q", logs.String())
	}
}

// TestAuditLog (§8): a started session is logged at Info with its actor and trigger, its end at Info with state, duration, findings
// and max_severity, and a refusal at Warn with reason and remote.
func TestAuditLog(t *testing.T) {
	var logs syncBuf
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg := Config{Store: NewMemStore(5, 64<<20), Logger: logger, Authorize: func(*http.Request) (string, error) { return "ana", nil }}
	h := New(fakeSvc{}, cfg)
	rec := post(h, `{"recipe":"cpu-high","window":"1s"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d, want 202", rec.Code)
	}
	id := waitAccepted(t, h, rec, "done")

	start := logRecords(t, logs.String(), "gopherscope.session.start")
	if len(start) != 1 || start[0]["level"] != "INFO" || start[0]["actor"] != "ana" || start[0]["trigger"] != "manual" ||
		start[0]["session_id"] != id || start[0]["recipe"] != "cpu-high" {
		t.Errorf("gopherscope.session.start = %v, want one Info record with actor ana, trigger manual, the id and the recipe", start)
	}
	end := logRecords(t, logs.String(), "gopherscope.session.end")
	if len(end) != 1 || end[0]["level"] != "INFO" || end[0]["state"] != "done" || end[0]["session_id"] != id {
		t.Fatalf("gopherscope.session.end = %v, want one Info record with state done", end)
	}
	for _, k := range []string{"duration", "findings", "max_severity"} {
		if _, ok := end[0][k]; !ok {
			t.Errorf("gopherscope.session.end has no %s", k)
		}
	}

	denyCfg := Config{Store: NewMemStore(5, 64<<20), Logger: logger, Authorize: deny("no")}
	post(New(fakeSvc{}, denyCfg), `{"recipe":"cpu-high"}`)
	denied := logRecords(t, logs.String(), "gopherscope.denied")
	if len(denied) != 1 || denied[0]["level"] != "WARN" || denied[0]["reason"] != "unauthorized" || denied[0]["remote"] == "" {
		t.Errorf("gopherscope.denied = %v, want one Warn record with reason unauthorized and remote", denied)
	}
}

// waitAccepted polls the session that rec was accepted with, through h, until it reaches state, and returns its id. It fails the test
// after 5 s.
func waitAccepted(t *testing.T, h http.Handler, rec *httptest.ResponseRecorder, state string) string {
	t.Helper()
	var accepted struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &accepted); err != nil || accepted.ID == "" {
		t.Fatalf("no id in the 202 body %q: %v", rec.Body.String(), err)
	}
	for i := 0; i < 250; i++ {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/sessions/"+accepted.ID, nil))
		var s struct {
			State string `json:"state"`
		}
		_ = json.Unmarshal(r.Body.Bytes(), &s)
		if s.State == state {
			return accepted.ID
		}
		waitTick()
	}
	t.Fatalf("session %s did not reach %s", accepted.ID, state)
	return ""
}
