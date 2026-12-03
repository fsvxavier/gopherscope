// File mount_test.go tests the five ways of serving the API under a prefix (RFC-0009 §9 T4): at the root, behind http.StripPrefix, with
// Prefixed, behind a reverse proxy that sends X-Forwarded-Prefix, and with Prefixed behind such a proxy (the mount and the public prefix differ). Each one must serve the page, the links of the page, the form,
// the report and its download, with the same answers.

package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// noRedirect is the client of the mount tests: it returns a redirect as it is, so each Location is checked on its own.
var noRedirect = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// attrRE finds the attributes that carry a link of the page: href, src and action (RFC-0009 §5 R3). It is a regexp on purpose: the
// module of the root has no HTML parser, and the pages only use double quotes.
var attrRE = regexp.MustCompile(`\b(href|src|action)="([^"]*)"`)

// sessionRE pulls the identifier out of a report path, "/…/sessions/{id}/report".
var sessionRE = regexp.MustCompile(`/sessions/([0-9a-f]{32})/report$`)

// mountCase is one way of serving the API. prefix is the public path of the page, with no slash at the end, "" at the root.
type mountCase struct {
	name   string
	prefix string
	serve  func(t *testing.T) *httptest.Server
}

// mountCases returns the mounts of RFC-0009 §9 T4, and the proxy case with a mount of its own.
func mountCases() []mountCase {
	return []mountCase{
		{name: "root", prefix: "", serve: func(t *testing.T) *httptest.Server {
			return httptest.NewServer(New(fakeSvc{}, testCfg()))
		}},
		{name: "strip-prefix", prefix: "/debug/gs", serve: func(t *testing.T) *httptest.Server {
			mux := http.NewServeMux()
			mux.Handle("/debug/gs/", http.StripPrefix("/debug/gs", New(fakeSvc{}, testCfg())))
			return httptest.NewServer(mux)
		}},
		{name: "prefixed", prefix: "/debug/gs", serve: func(t *testing.T) *httptest.Server {
			mux := http.NewServeMux()
			mux.Handle("/debug/gs/", Prefixed(New(fakeSvc{}, testCfg()), "/debug/gs"))
			return httptest.NewServer(mux)
		}},
		{name: "proxy", prefix: "/svc/gs", serve: func(t *testing.T) *httptest.Server {
			cfg := testCfg()
			cfg.TrustProxy = true
			backend := httptest.NewServer(New(fakeSvc{}, cfg))
			t.Cleanup(backend.Close)
			u, err := url.Parse(backend.URL)
			if err != nil {
				t.Fatal(err)
			}
			proxy := &httputil.ReverseProxy{Rewrite: func(pr *httputil.ProxyRequest) {
				pr.SetURL(u)
				pr.Out.Header.Set("X-Forwarded-Prefix", "/svc/gs")
			}}
			mux := http.NewServeMux()
			mux.Handle("/svc/gs/", http.StripPrefix("/svc/gs", proxy))
			return httptest.NewServer(mux)
		}},
		{name: "proxy-prefixed", prefix: "/svc/gs", serve: func(t *testing.T) *httptest.Server {
			cfg := testCfg()
			cfg.TrustProxy = true
			backend := httptest.NewServer(Prefixed(New(fakeSvc{}, cfg), "/internal/gs"))
			t.Cleanup(backend.Close)
			u, err := url.Parse(backend.URL)
			if err != nil {
				t.Fatal(err)
			}
			proxy := &httputil.ReverseProxy{Rewrite: func(pr *httputil.ProxyRequest) {
				pr.SetURL(u)
				pr.Out.URL.Path = "/internal/gs" + strings.TrimPrefix(pr.In.URL.Path, "/svc/gs")
				pr.Out.URL.RawPath = ""
				pr.Out.Header.Set("X-Forwarded-Prefix", "/svc/gs")
			}}
			mux := http.NewServeMux()
			mux.Handle("/svc/gs/", proxy)
			return httptest.NewServer(mux)
		}},
	}
}

// TestMounts is T4 of RFC-0009 §9: from the home page, every link and the form lead to an answer of 200, 204 or 303, the form creates
// a session, the report page opens and report.json downloads as JSON.
func TestMounts(t *testing.T) {
	for _, c := range mountCases() {
		t.Run(c.name, func(t *testing.T) {
			srv := c.serve(t)
			t.Cleanup(srv.Close)
			home := mustParse(t, srv.URL+c.prefix+"/")

			body := mustGet(t, home, http.StatusOK)
			action := formAction(t, body)
			actURL := home.ResolveReference(mustParse(t, action))
			rec := postForm(t, actURL, "recipe=cpu-high&window=1s")
			if rec.StatusCode != http.StatusSeeOther {
				t.Fatalf("form POST: status %d, want 303", rec.StatusCode)
			}
			loc := actURL.ResolveReference(mustParse(t, rec.Header.Get("Location")))
			m := sessionRE.FindStringSubmatch(loc.Path)
			if m == nil {
				t.Fatalf("Location %q does not lead to a report", loc)
			}
			if want := c.prefix + "/sessions/" + m[1] + "/report"; loc.Path != want {
				t.Errorf("Location resolves to %s, want %s", loc.Path, want)
			}

			waitReport(t, loc.String())
			page := mustGet(t, loc, http.StatusOK)
			checkLinks(t, loc, page)
			raw := mustGet(t, mustParse(t, strings.TrimSuffix(loc.String(), "/report")+"/report.json"), http.StatusOK)
			if !json.Valid([]byte(raw)) {
				t.Errorf("report.json is not JSON")
			}
		})
	}
}

// TestTrailingSlash checks the bare prefix: a request for /debug/gs gets 308 to /debug/gs/, with the query kept and the headers of
// RFC-0009 §5 R6, because the relative links of the page need the slash. The mux of the mount tests answers the bare prefix itself
// (see TestMounts), so this is tested on the handler that receives it.
func TestTrailingSlash(t *testing.T) {
	h := Prefixed(New(fakeSvc{}, testCfg()), "/debug/gs")
	rec := do(h, http.MethodGet, "/debug/gs", "", nil)
	if rec.Code != http.StatusPermanentRedirect {
		t.Fatalf("GET /debug/gs: status %d, want 308", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "/debug/gs/" {
		t.Errorf("Location = %q, want /debug/gs/", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("the 308 lacks the headers of R6: Cache-Control = %q", got)
	}
	rec = do(h, http.MethodGet, "/debug/gs?x=1", "", nil)
	if got := rec.Header().Get("Location"); got != "/debug/gs/?x=1" {
		t.Errorf("query not kept: Location = %q, want /debug/gs/?x=1", got)
	}
	if rec := do(h, http.MethodGet, "/debug/gs/", "", nil); rec.Code != http.StatusOK {
		t.Errorf("GET /debug/gs/: status %d, want 200", rec.Code)
	}
}

// TestLocationHeader checks that the Location of 202 and of 303 carry the prefix, so that a client that follows them from any page
// reaches the session (BE-F2-006 acceptance).
func TestLocationHeader(t *testing.T) {
	h := Prefixed(New(fakeSvc{}, testCfg()), "/debug/gs")
	rec := do(h, http.MethodPost, "/debug/gs/sessions", `{"recipe":"cpu-high","window":"1s"}`, nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST: status %d, want 202", rec.Code)
	}
	if loc := rec.Header().Get("Location"); !strings.HasPrefix(loc, "/debug/gs/sessions/") {
		t.Errorf("202 Location = %q, want the prefix /debug/gs/sessions/", loc)
	}
	// A second handler: the session of the JSON request above is still running, and one session runs at a time (RFC-0009 T3).
	h = Prefixed(New(fakeSvc{}, testCfg()), "/debug/gs")
	rec = do(h, http.MethodPost, "/debug/gs/sessions", "recipe=cpu-high&window=1s", formHeaders)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("form POST: status %d, want 303", rec.Code)
	}
	if loc := rec.Header().Get("Location"); !strings.HasPrefix(loc, "/debug/gs/sessions/") || !strings.HasSuffix(loc, "/report") {
		t.Errorf("303 Location = %q, want /debug/gs/sessions/{id}/report", loc)
	}
}

// TestPrefixedMatchesWholeSegment checks that the prefix is a whole path segment: /debug/gsx is not under /debug/gs.
func TestPrefixedMatchesWholeSegment(t *testing.T) {
	h := Prefixed(New(fakeSvc{}, testCfg()), "/debug/gs")
	if rec := do(h, http.MethodGet, "/debug/gsx/", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("GET /debug/gsx/: status %d, want 404", rec.Code)
	}
}

// TestPrefixedRefusesBadPrefix checks that Prefixed treats an unclean prefix as a programming error, and that the root is no prefix.
func TestPrefixedRefusesBadPrefix(t *testing.T) {
	h := New(fakeSvc{}, testCfg())
	if rec := do(Prefixed(h, "/"), http.MethodGet, "/", "", nil); rec.Code != http.StatusOK {
		t.Errorf("Prefixed with the root: GET / status %d, want 200", rec.Code)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("Prefixed with an unclean prefix did not panic")
		}
	}()
	Prefixed(h, "/a/../b")
}

// TestConfigBasePathStrips checks that Config.BasePath, like Prefixed, accepts the requests with the prefix in their path, and that
// a request without it is also served.
func TestConfigBasePathStrips(t *testing.T) {
	cfg := testCfg()
	cfg.BasePath = "/debug/gs/"
	h := New(fakeSvc{}, cfg)
	if rec := do(h, http.MethodGet, "/debug/gs/", "", nil); rec.Code != http.StatusOK {
		t.Errorf("GET under BasePath: status %d, want 200", rec.Code)
	}
	if rec := do(h, http.MethodGet, "/", "", nil); rec.Code != http.StatusOK {
		t.Errorf("GET without the prefix: status %d, want 200", rec.Code)
	}
}

// mustParse parses s or fails the test.
func mustParse(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// mustGet requests u with GET and checks the status; it returns the body.
func mustGet(t *testing.T, u *url.URL, want int) string {
	t.Helper()
	resp, err := noRedirect.Get(u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		t.Fatalf("GET %s: status %d, want %d", u, resp.StatusCode, want)
	}
	return string(body)
}

// postForm sends the form body to u as a browser does and returns the response; it does not follow the redirect.
func postForm(t *testing.T, u *url.URL, form string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, u.String(), strings.NewReader(form))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "text/html")
	resp, err := noRedirect.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

// formAction returns the action of the first form of the page.
func formAction(t *testing.T, page string) string {
	t.Helper()
	m := regexp.MustCompile(`<form[^>]*action="([^"]*)"`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the page has no form")
	}
	return m[1]
}

// checkLinks follows every href and src of page from base and checks that each one answers 200, 204 or 303. The action of a form is
// checked by postForm, because a form is sent with POST.
func checkLinks(t *testing.T, base *url.URL, page string) {
	t.Helper()
	for _, m := range attrRE.FindAllStringSubmatch(page, -1) {
		if m[1] == "action" || m[2] == "" || strings.HasPrefix(m[2], "#") || strings.HasPrefix(m[2], "data:") {
			continue
		}
		u := base.ResolveReference(mustParse(t, m[2]))
		resp, err := noRedirect.Get(u.String())
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusOK, http.StatusNoContent, http.StatusSeeOther:
		default:
			t.Errorf("link %s (%s=%q): status %d", u, m[1], m[2], resp.StatusCode)
		}
	}
}

// waitReport polls the report until it is ready, which the page does with its own refresh (RFC-0009 R4).
func waitReport(t *testing.T, report string) {
	t.Helper()
	for range 200 {
		resp, err := noRedirect.Get(strings.TrimSuffix(report, "/report") + "/report.json")
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return
		}
		waitTick()
	}
	t.Fatalf("report %s not ready", report)
}
