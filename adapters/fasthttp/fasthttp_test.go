// File fasthttp_test.go checks the fasthttp adapter with the real server on 127.0.0.1 (RFC-0009 §9 T6, T7): the page, the POST that
// starts a session, the binary download checked by its hash, the 404 of the API inside the prefix, DELETE, the prefix under a group, the
// closed Scope, the headers of R6, the origin check through the converter, and the absence of chunked responses. The raw profile the
// hash is taken from is read from the store the test gives the Scope.

package gsfasthttp

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/valyala/fasthttp"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/httpapi"
	"github.com/fsvxavier/gopherscope/report"
)

// linkRE finds the attributes of the page that carry a link or a form target (RFC-0009 §5 R3).
var linkRE = regexp.MustCompile(`\b(href|action)="([^"]*)"`)

// allowAll is an Authorizer that lets every request through; the tests of the closed Scope use none.
func allowAll(*http.Request) error { return nil }

// newScope returns a Scope with allowAll, the store given when it is not nil, and the logger given when it is not nil; the Scope is
// closed at the end of the test.
func newScope(t *testing.T, st httpapi.Store, lg *slog.Logger) *gopherscope.Scope {
	t.Helper()
	opts := []gopherscope.Option{gopherscope.WithAuthorizer(allowAll)}
	if st != nil {
		opts = append(opts, gopherscope.WithStore(st))
	}
	if lg != nil {
		opts = append(opts, gopherscope.WithLogger(lg))
	}
	s, err := gopherscope.New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// serve listens on 127.0.0.1 with the fasthttp handler and returns the base URL; the server is shut down at the end of the test.
func serve(t *testing.T, h fasthttp.RequestHandler) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &fasthttp.Server{Handler: h}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()
	t.Cleanup(func() {
		_ = srv.Shutdown()
		<-done
	})
	return "http://" + ln.Addr().String()
}

// newServer serves the Handler of the Scope under prefix and returns the base URL.
func newServer(t *testing.T, s *gopherscope.Scope, prefix string) string {
	t.Helper()
	return serve(t, Handler(prefix, s))
}

// noFollow is a client that does not follow redirects, so the 308 of the page is seen as it is.
var noFollow = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// do sends one request to base+path with the headers given and returns the response and its body.
func do(t *testing.T, base, method, path string, body string, hdr map[string]string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, base+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := noFollow.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, data
}

// get is do with no body and no headers, for the checks that need only the status, the headers and the body.
func get(t *testing.T, base, method, path string) (int, http.Header, []byte) {
	t.Helper()
	resp, data := do(t, base, method, path, "", nil)
	return resp.StatusCode, resp.Header, data
}

// startSession posts a cpu-high session of 1 s under prefix, waits until it is done and returns its id.
func startSession(t *testing.T, base, prefix string) string {
	t.Helper()
	resp, data := do(t, base, http.MethodPost, prefix+"/sessions", `{"recipe":"cpu-high","window":"1s"}`,
		map[string]string{"Content-Type": "application/json"})
	var created struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(data, &created)
	if resp.StatusCode != http.StatusAccepted || created.ID == "" {
		t.Fatalf("POST sessions: status %d, id %q", resp.StatusCode, created.ID)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		_, data := do(t, base, http.MethodGet, prefix+"/sessions/"+created.ID, "", nil)
		var st struct {
			State string `json:"state"`
		}
		_ = json.Unmarshal(data, &st)
		if st.State == "done" {
			return created.ID
		}
		if time.Now().After(deadline) {
			t.Fatalf("session %s did not finish in 30 s; state %q", created.ID, st.State)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestMountPage: GET <prefix>/ serves the page, and its form posts to a relative action, which resolves under the prefix. GET <prefix>
// with no slash gets 308 to the slash (RFC-0009 §5 R3).
func TestMountPage(t *testing.T) {
	base := newServer(t, newScope(t, nil, nil), "/debug/gs")
	resp, body := do(t, base, http.MethodGet, "/debug/gs/", "", nil)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("GET page: status %d, Content-Type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if !strings.Contains(string(body), `action="sessions"`) {
		t.Errorf("the page has no relative form action to sessions")
	}
	resp, _ = do(t, base, http.MethodGet, "/debug/gs", "", nil)
	if resp.StatusCode != http.StatusPermanentRedirect || resp.Header.Get("Location") != "/debug/gs/" {
		t.Errorf("GET /debug/gs: status %d, Location %q; want 308 to /debug/gs/", resp.StatusCode, resp.Header.Get("Location"))
	}
}

// TestMountPost: POST <prefix>/sessions starts a session (202), and the session ends.
func TestMountPost(t *testing.T) {
	base := newServer(t, newScope(t, nil, nil), "/debug/gs")
	if id := startSession(t, base, "/debug/gs"); id == "" {
		t.Fatal("the session has no id")
	}
}

// TestMountBinary: the CPU profile downloaded under the prefix is byte for byte the raw profile the session kept (RFC-0009 §9 T6).
func TestMountBinary(t *testing.T) {
	st := httpapi.NewMemStore(10, 64<<20)
	base := newServer(t, newScope(t, st, nil), "/debug/gs")
	id := startSession(t, base, "/debug/gs")
	code, _, body := get(t, base, http.MethodGet, "/debug/gs/sessions/"+id+"/profiles/cpu")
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

// TestMount404: a path inside the prefix that is no route gets the API's own 404, not the framework's (RFC-0009 §9 T6).
func TestMount404(t *testing.T) {
	base := newServer(t, newScope(t, nil, nil), "/debug/gs")
	code, _, body := get(t, base, http.MethodGet, "/debug/gs/nao-existe")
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
	base := newServer(t, newScope(t, nil, nil), "/debug/gs")
	id := startSession(t, base, "/debug/gs")
	if code, _, _ := get(t, base, http.MethodDelete, "/debug/gs/sessions/"+id); code != http.StatusNoContent {
		t.Errorf("DELETE session: status %d, want 204", code)
	}
}

// TestMountPrefix: mounted at /debug/gs and at /admin/gs (the prefix that a router composed above Handler gives, since fasthttp has no
// groups), every link and form of the report page resolves under its prefix, and no link of the page answers 404.
func TestMountPrefix(t *testing.T) {
	for _, prefix := range []string{"/debug/gs", "/admin/gs"} {
		t.Run(prefix, func(t *testing.T) {
			base := newServer(t, newScope(t, nil, nil), prefix)
			// The report page of a finished session has the relative links that the prefix must keep (report.json, report.csv, ...).
			id := startSession(t, base, prefix)
			page, err := url.Parse(base + prefix + "/sessions/" + id + "/report")
			if err != nil {
				t.Fatal(err)
			}
			_, body := do(t, base, http.MethodGet, page.RequestURI(), "", nil)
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
				if !strings.HasPrefix(link.Path, prefix+"/") {
					t.Errorf("link %q resolves to %s, outside %s/", m[2], link.Path, prefix)
					continue
				}
				if code, _, _ := get(t, base, http.MethodGet, link.RequestURI()); code == http.StatusNotFound {
					t.Errorf("link %q answers 404 at %s", m[2], link.RequestURI())
				}
			}
			if checked == 0 {
				t.Fatal("the report page has no link to check")
			}
		})
	}
}

// TestFasthttpOutsidePrefix: a path outside the prefix gets the 404 of fasthttp and not the JSON of the API, so the composer of the
// handler decides what the rest of the server answers (RFC-0009 §5 R5).
func TestFasthttpOutsidePrefix(t *testing.T) {
	base := newServer(t, newScope(t, nil, nil), "/debug/gs")
	code, _, body := get(t, base, http.MethodGet, "/outra-coisa")
	if code != http.StatusNotFound {
		t.Fatalf("GET outside the prefix: status %d, want 404", code)
	}
	if strings.Contains(string(body), `"error"`) {
		t.Errorf("the 404 outside the prefix is the API's JSON: %s", body)
	}
}

// TestMountClosed: a Scope with no authorizer refuses every request of the mount with 403 (ADR-0011); the adapter opens no shortcut.
func TestMountClosed(t *testing.T) {
	s, err := gopherscope.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	base := newServer(t, s, "/debug/gs")
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/debug/gs/"},
		{http.MethodPost, "/debug/gs/sessions"},
		{http.MethodGet, "/debug/gs/nao-existe"},
	} {
		if code, _, _ := get(t, base, c.method, c.path); code != http.StatusForbidden {
			t.Errorf("%s %s: status %d, want 403", c.method, c.path, code)
		}
	}
}

// TestMountHeaders: the page keeps the headers of RFC-0009 §5 R6 under the adapter.
func TestMountHeaders(t *testing.T) {
	base := newServer(t, newScope(t, nil, nil), "/debug/gs")
	_, h, _ := get(t, base, http.MethodGet, "/debug/gs/")
	if got := h.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control %q, want no-store", got)
	}
	if h.Get("Content-Security-Policy") == "" {
		t.Error("no Content-Security-Policy")
	}
}

// TestOriginThroughAdaptor: a state change from another site is refused with 403 also through the converter, so Sec-Fetch-Site reaches
// the handler (RFC-0009 §5 R7).
func TestOriginThroughAdaptor(t *testing.T) {
	base := newServer(t, newScope(t, nil, nil), "/debug/gs")
	code, _, _ := do2(t, base, http.MethodPost, "/debug/gs/sessions", `{"recipe":"cpu-high","window":"1s"}`,
		map[string]string{"Content-Type": "application/json", "Sec-Fetch-Site": "cross-site"})
	if code != http.StatusForbidden {
		t.Fatalf("POST cross-site: status %d, want 403", code)
	}
}

// syncBuf is a log sink that the server goroutine writes and the test reads, guarded by a mutex.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (w *syncBuf) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

func (w *syncBuf) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

// TestRemoteThroughAdaptor: the converter fills in the remote address and the host that the Scope reads, so a refusal by the authorizer
// logs gopherscope.denied with a remote address (RFC-0009 §8, §5 R5).
func TestRemoteThroughAdaptor(t *testing.T) {
	seen := make(chan string, 1)
	var logs syncBuf
	s, err := gopherscope.New(
		gopherscope.WithAuthorizer(func(r *http.Request) error {
			seen <- r.RemoteAddr + " " + r.Host
			return errors.New("refused for the test")
		}),
		gopherscope.WithLogger(slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	base := newServer(t, s, "/debug/gs")
	if code, _, _ := do2(t, base, http.MethodPost, "/debug/gs/sessions", `{"recipe":"cpu-high","window":"1s"}`,
		map[string]string{"Content-Type": "application/json"}); code != http.StatusForbidden {
		t.Fatalf("POST refused by the authorizer: status %d, want 403", code)
	}
	got := <-seen
	if !strings.HasPrefix(got, "127.0.0.1:") || strings.HasSuffix(got, " ") {
		t.Errorf("the authorizer saw RemoteAddr and Host %q, want a 127.0.0.1 address and a host", got)
	}
	if !strings.Contains(logs.String(), `"msg":"gopherscope.denied"`) || !strings.Contains(logs.String(), `"remote":"127.0.0.1:`) {
		t.Errorf("gopherscope.denied without the remote address: %s", logs.String())
	}
}

// TestNoStreamingNeeded: no route answers with chunked transfer coding, because the converter buffers each response whole (PRJ-06 §3
// item 4); the page, the JSON of a session and the binary profile are all checked.
func TestNoStreamingNeeded(t *testing.T) {
	st := httpapi.NewMemStore(10, 64<<20)
	base := newServer(t, newScope(t, st, nil), "/debug/gs")
	id := startSession(t, base, "/debug/gs")
	for _, path := range []string{"/debug/gs/", "/debug/gs/sessions/" + id, "/debug/gs/sessions/" + id + "/profiles/cpu"} {
		resp, _ := do(t, base, http.MethodGet, path, "", nil)
		if len(resp.TransferEncoding) > 0 {
			t.Errorf("GET %s: Transfer-Encoding %v, want none", path, resp.TransferEncoding)
		}
	}
}

// do2 is do with the status and the headers, for the checks that do not need the response object.
func do2(t *testing.T, base, method, path, body string, hdr map[string]string) (int, http.Header, []byte) {
	t.Helper()
	resp, data := do(t, base, method, path, body, hdr)
	return resp.StatusCode, resp.Header, data
}
