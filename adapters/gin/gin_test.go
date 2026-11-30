// File gin_test.go checks the gin adapter with the real framework on 127.0.0.1 (RFC-0009 §9 T6): the page, the POST that starts a
// session, the binary download checked by its hash, the 404 of the API inside the prefix, DELETE, the prefix under a group, the closed
// Scope, and the headers of R6. The raw profile the hash is taken from is read from the store the test gives the Scope.

package gsgin

import (
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/httpapi"
	"github.com/fsvxavier/gopherscope/report"
)

// linkRE finds the attributes of the page that carry a link or a form target (RFC-0009 §5 R3).
var linkRE = regexp.MustCompile(`\b(href|action)="([^"]*)"`)

// init silences the debug output of gin, which is not part of what the tests check.
func init() { gin.SetMode(gin.TestMode) }

// allowAll is an Authorizer that lets every request through; the tests of the closed Scope use none.
func allowAll(*http.Request) error { return nil }

// newScope returns a Scope with allowAll, and the store given when it is not nil; the Scope is closed at the end of the test.
func newScope(t *testing.T, st httpapi.Store) *gopherscope.Scope {
	t.Helper()
	opts := []gopherscope.Option{gopherscope.WithAuthorizer(allowAll)}
	if st != nil {
		opts = append(opts, gopherscope.WithStore(st))
	}
	s, err := gopherscope.New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// newServer serves a gin engine on 127.0.0.1 with the Scope mounted under prefix, and returns the server.
func newServer(t *testing.T, s *gopherscope.Scope, prefix string) *httptest.Server {
	t.Helper()
	r := gin.New()
	Mount(r, prefix, s)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv
}

// startSession posts a cpu-high session of 1 s under base+prefix, waits until it is done and returns its id.
func startSession(t *testing.T, srv *httptest.Server, prefix string) string {
	t.Helper()
	resp, err := srv.Client().Post(srv.URL+prefix+"/sessions", "application/json", strings.NewReader(`{"recipe":"cpu-high","window":"1s"}`))
	if err != nil {
		t.Fatal(err)
	}
	var created struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&created)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted || created.ID == "" {
		t.Fatalf("POST sessions: status %d, id %q", resp.StatusCode, created.ID)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		resp, err := srv.Client().Get(srv.URL + prefix + "/sessions/" + created.ID)
		if err != nil {
			t.Fatal(err)
		}
		var st struct {
			State string `json:"state"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&st)
		_ = resp.Body.Close()
		if st.State == "done" {
			return created.ID
		}
		if time.Now().After(deadline) {
			t.Fatalf("session %s did not finish in 30 s; state %q", created.ID, st.State)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// get sends one request to srv and returns its status, headers and body.
func get(t *testing.T, srv *httptest.Server, method, path string) (int, http.Header, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, body
}

// TestMountPage: GET <prefix>/ serves the page, and its form posts to a relative action, which resolves under the prefix. GET <prefix>
// with no slash gets 308 to the slash (RFC-0009 §5 R3): only the route for path itself gives it, since the wildcard alone is answered
// 301 by gin.
func TestMountPage(t *testing.T) {
	srv := newServer(t, newScope(t, nil), "/debug/gs")
	code, h, body := get(t, srv, http.MethodGet, "/debug/gs/")
	if code != http.StatusOK || !strings.HasPrefix(h.Get("Content-Type"), "text/html") {
		t.Fatalf("GET page: status %d, Content-Type %q", code, h.Get("Content-Type"))
	}
	if !strings.Contains(string(body), `action="sessions"`) {
		t.Errorf("the page has no relative form action to sessions")
	}
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := noFollow.Get(srv.URL + "/debug/gs")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusPermanentRedirect || resp.Header.Get("Location") != "/debug/gs/" {
		t.Errorf("GET /debug/gs: status %d, Location %q; want 308 to /debug/gs/", resp.StatusCode, resp.Header.Get("Location"))
	}
}

// TestMountPost: POST <prefix>/sessions starts a session (202), and the session ends.
func TestMountPost(t *testing.T) {
	srv := newServer(t, newScope(t, nil), "/debug/gs")
	if id := startSession(t, srv, "/debug/gs"); id == "" {
		t.Fatal("the session has no id")
	}
}

// TestMountBinary: the CPU profile downloaded under the prefix is byte for byte the raw profile the session kept.
func TestMountBinary(t *testing.T) {
	st := httpapi.NewMemStore(10, 64<<20)
	srv := newServer(t, newScope(t, st), "/debug/gs")
	id := startSession(t, srv, "/debug/gs")
	code, _, body := get(t, srv, http.MethodGet, "/debug/gs/sessions/"+id+"/profiles/cpu")
	if code != http.StatusOK {
		t.Fatalf("GET cpu profile: status %d", code)
	}
	e, ok := st.Get(id)
	if !ok {
		t.Fatalf("the store has no session %s", id)
	}
	for _, raw := range e.Raw {
		if raw.Kind == report.KindCPU {
			if sha256.Sum256(body) != sha256.Sum256(raw.Data) {
				t.Errorf("the downloaded profile differs from the raw one: %d and %d bytes", len(body), len(raw.Data))
			}
			return
		}
	}
	t.Fatal("the session kept no CPU profile")
}

// TestMount404: a path inside the prefix that is no route gets the API's own 404, not the framework's.
func TestMount404(t *testing.T) {
	srv := newServer(t, newScope(t, nil), "/debug/gs")
	code, _, body := get(t, srv, http.MethodGet, "/debug/gs/nao-existe")
	var out struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("the 404 body is not the API's JSON: %v: %s", err, body)
	}
	if code != http.StatusNotFound || out.Error.Code != "not_found" {
		t.Errorf("GET not-found: status %d, body %s", code, body)
	}
}

// TestMountDelete: DELETE <prefix>/sessions/{id} is registered and removes the session (204).
func TestMountDelete(t *testing.T) {
	srv := newServer(t, newScope(t, nil), "/debug/gs")
	id := startSession(t, srv, "/debug/gs")
	code, _, _ := get(t, srv, http.MethodDelete, "/debug/gs/sessions/"+id)
	if code != http.StatusNoContent {
		t.Errorf("DELETE session: status %d, want 204", code)
	}
}

// TestMountPrefix: mounted at /debug/gs and at /admin/gs under a group, every link and form of the page resolves under its prefix,
// and no link of the page answers 404.
func TestMountPrefix(t *testing.T) {
	cases := []struct {
		name, prefix string
		mount        func(r *gin.Engine, s *gopherscope.Scope)
	}{
		{"engine", "/debug/gs", func(r *gin.Engine, s *gopherscope.Scope) { Mount(r, "/debug/gs", s) }},
		{"group", "/admin/gs", func(r *gin.Engine, s *gopherscope.Scope) { Mount(r.Group("/admin"), "/gs", s) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := gin.New()
			c.mount(r, newScope(t, nil))
			srv := httptest.NewServer(r)
			t.Cleanup(srv.Close)
			// The report page of a finished session has the relative links that the prefix must keep (report.json, report.csv, ...).
			id := startSession(t, srv, c.prefix)
			page, err := url.Parse(srv.URL + c.prefix + "/sessions/" + id + "/report")
			if err != nil {
				t.Fatal(err)
			}
			_, _, body := get(t, srv, http.MethodGet, page.RequestURI())
			checked := 0
			for _, m := range linkRE.FindAllStringSubmatch(string(body), -1) {
				if m[1] != "href" {
					continue
				}
				ref, err := url.Parse(m[2])
				if err != nil {
					t.Fatalf("link %q does not parse: %v", m[2], err)
				}
				link := page.ResolveReference(ref)
				checked++
				if !strings.HasPrefix(link.Path, c.prefix+"/") {
					t.Errorf("link %q resolves to %s, outside %s/", m[2], link.Path, c.prefix)
					continue
				}
				if code, _, _ := get(t, srv, http.MethodGet, link.RequestURI()); code == http.StatusNotFound {
					t.Errorf("link %q answers 404 at %s", m[2], link.RequestURI())
				}
			}
			if checked == 0 {
				t.Fatal("the report page has no link to check")
			}
		})
	}
}

// TestMountClosed: a Scope with no authorizer refuses every request of the mount with 403 (ADR-0011); the adapter opens no shortcut.
func TestMountClosed(t *testing.T) {
	s, err := gopherscope.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	srv := newServer(t, s, "/debug/gs")
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/debug/gs/"},
		{http.MethodPost, "/debug/gs/sessions"},
		{http.MethodGet, "/debug/gs/nao-existe"},
	} {
		if code, _, _ := get(t, srv, c.method, c.path); code != http.StatusForbidden {
			t.Errorf("%s %s: status %d, want 403", c.method, c.path, code)
		}
	}
}

// TestMountHeaders: the page keeps the headers of RFC-0009 §5 R6 under the adapter.
func TestMountHeaders(t *testing.T) {
	srv := newServer(t, newScope(t, nil), "/debug/gs")
	_, h, _ := get(t, srv, http.MethodGet, "/debug/gs/")
	if got := h.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control %q, want no-store", got)
	}
	if h.Get("Content-Security-Policy") == "" {
		t.Error("no Content-Security-Policy")
	}
}
