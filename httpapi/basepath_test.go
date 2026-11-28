// File basepath_test.go tests the public prefix of the API: the order in which basePath finds it (RFC-0009 §5 R3), the trust in
// X-Forwarded-Prefix (BE-F2-006), and the cleaning of a prefix that comes from the configuration or from a header.

package httpapi

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestCleanPrefix checks that a prefix is cleaned to "/a/b" form, and that anything that could turn into an open redirect or a
// different path is refused.
func TestCleanPrefix(t *testing.T) {
	ok := map[string]string{"": "", "/": "", "/a/": "/a", "a": "/a", "/debug/gs": "/debug/gs", "/a/b": "/a/b"}
	for in, want := range ok {
		got, err := cleanPrefix(in)
		if err != nil || got != want {
			t.Errorf("cleanPrefix(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"//evil.example", "/a/../b", "http://x/a", "/a?b", "/a#b", "/a\\b", "/a//b", "/..", "/.", ".", "/\t/evil.example", "/\n/evil.example", "/a b", "/a\x00", "/a\x7f", "/a\u0085b", "/a\u009bb"} {
		if got, err := cleanPrefix(in); err == nil {
			t.Errorf("cleanPrefix(%q) = %q, want an error", in, got)
		}
	}
}

// TestBasePathOrder checks the order of RFC-0009 §5 R3: Config.BasePath first, then X-Forwarded-Prefix when the proxy is trusted,
// then the mount, then the difference between the public path and the internal one.
func TestBasePathOrder(t *testing.T) {
	discard := slog.New(slog.DiscardHandler)

	r := httptest.NewRequest(http.MethodGet, "/debug/gs/sessions/abc", nil)
	r.Header.Set("X-Forwarded-Prefix", "/svc/gs")
	if got := basePath(r, Config{BasePath: "/x", TrustProxy: true, Logger: discard}, "", "/sessions/abc"); got != "/x" {
		t.Errorf("Config.BasePath: got %q, want /x", got)
	}

	r = httptest.NewRequest(http.MethodGet, "/sessions/abc", nil)
	r.Header.Set("X-Forwarded-Prefix", "/svc/gs")
	if got := basePath(r, Config{TrustProxy: true, Logger: discard}, "", "/sessions/abc"); got != "/svc/gs" {
		t.Errorf("X-Forwarded-Prefix with TrustProxy: got %q, want /svc/gs", got)
	}

	// The mount is the third step: it wins over the path difference, and the header wins over it when the proxy is trusted.
	if got := basePath(r, Config{Logger: discard}, "/internal/gs", "/sessions/abc"); got != "/internal/gs" {
		t.Errorf("mount without TrustProxy: got %q, want /internal/gs", got)
	}
	if got := basePath(r, Config{TrustProxy: true, Logger: discard}, "/internal/gs", "/sessions/abc"); got != "/svc/gs" {
		t.Errorf("mount with the header and TrustProxy: got %q, want /svc/gs", got)
	}

	r = httptest.NewRequest(http.MethodGet, "/debug/gs/sessions/abc", nil)
	if got := basePath(r, Config{Logger: discard}, "", "/sessions/abc"); got != "/debug/gs" {
		t.Errorf("difference of paths: got %q, want /debug/gs", got)
	}
}

// TestForwardedPrefixNeedsTrust is the negative proof of R3: without TrustProxy, a client that sends X-Forwarded-Prefix does not
// change the links of the page.
func TestForwardedPrefixNeedsTrust(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/sessions/abc", nil)
	r.Header.Set("X-Forwarded-Prefix", "/forged")
	if got := basePath(r, Config{Logger: slog.New(slog.DiscardHandler)}, "", "/sessions/abc"); got != "" {
		t.Errorf("forged header without TrustProxy: got %q, want the empty prefix", got)
	}
}

// TestInvalidForwardedPrefixIgnored checks that a header that is not a clean prefix is ignored and recorded in the log, and that the
// difference of paths is used in its place.
func TestInvalidForwardedPrefixIgnored(t *testing.T) {
	var buf syncBuf
	cfg := Config{TrustProxy: true, Logger: slog.New(slog.NewJSONHandler(&buf, nil))}
	r := httptest.NewRequest(http.MethodGet, "/debug/gs/sessions/abc", nil)
	r.Header.Set("X-Forwarded-Prefix", "//evil.example")
	if got := basePath(r, cfg, "", "/sessions/abc"); got != "/debug/gs" {
		t.Errorf("invalid header: got %q, want /debug/gs", got)
	}
	if recs := logRecords(t, buf.String(), "httpapi.prefix.ignored"); len(recs) != 1 {
		t.Errorf("invalid header: %d log records, want 1", len(recs))
	}
}

// postUnderMount posts a session to a handler mounted by Prefixed at /internal/gs, with the given header, and returns the response.
func postUnderMount(cfg Config, header string) *httptest.ResponseRecorder {
	h := Prefixed(New(fakeSvc{}, cfg), "/internal/gs")
	return do(h, http.MethodPost, "/internal/gs/sessions", `{"recipe":"cpu-high","window":"1s"}`,
		map[string]string{"X-Forwarded-Prefix": header})
}

// TestMountHeaderWins is the regression of achado M1 of PR #54 (BE-F2-006): with HandlerAt the mount cuts the path, but the public
// prefix of the links comes from X-Forwarded-Prefix when the proxy is trusted. The mount is not the public prefix.
func TestMountHeaderWins(t *testing.T) {
	cfg := testCfg()
	cfg.TrustProxy = true
	rec := postUnderMount(cfg, "/svc/gs")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST: status %d, want 202", rec.Code)
	}
	if loc := rec.Header().Get("Location"); !strings.HasPrefix(loc, "/svc/gs/sessions/") {
		t.Errorf("HandlerAt with TrustProxy: Location = %q, want /svc/gs/sessions/...", loc)
	}
}

// TestMountIgnoresForgedHeader is the negative proof of the trust: under HandlerAt without WithTrustProxy the header is ignored, and the
// Location carries the mount.
func TestMountIgnoresForgedHeader(t *testing.T) {
	rec := postUnderMount(testCfg(), "/forged")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST: status %d, want 202", rec.Code)
	}
	if loc := rec.Header().Get("Location"); !strings.HasPrefix(loc, "/internal/gs/sessions/") {
		t.Errorf("HandlerAt without TrustProxy: Location = %q, want the mount /internal/gs/sessions/...", loc)
	}
}

// TestExplicitBasePathBeatsMount checks the order of RFC-0009 §5 R3: a Config.BasePath given by the user is the public prefix even when
// HandlerAt mounts the API under another path.
func TestExplicitBasePathBeatsMount(t *testing.T) {
	cfg := testCfg()
	cfg.BasePath = "/x"
	cfg.TrustProxy = true
	rec := postUnderMount(cfg, "/svc/gs")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST: status %d, want 202", rec.Code)
	}
	if loc := rec.Header().Get("Location"); !strings.HasPrefix(loc, "/x/sessions/") {
		t.Errorf("Config.BasePath under HandlerAt: Location = %q, want /x/sessions/...", loc)
	}
}

// TestMountInvalidHeaderIgnored checks that, under HandlerAt with the proxy trusted, a header that is not a clean prefix is ignored and
// logged, and the Location carries the mount (the same validation as TestInvalidForwardedPrefixIgnored).
func TestMountInvalidHeaderIgnored(t *testing.T) {
	for _, bad := range []string{"//evil.example", "/\t/evil.example"} {
		var buf syncBuf
		cfg := testCfg()
		cfg.TrustProxy = true
		cfg.Logger = slog.New(slog.NewJSONHandler(&buf, nil))
		rec := postUnderMount(cfg, bad)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("header %q: POST status %d, want 202", bad, rec.Code)
		}
		if loc := rec.Header().Get("Location"); !strings.HasPrefix(loc, "/internal/gs/sessions/") {
			t.Errorf("header %q: Location = %q, want the mount /internal/gs/sessions/...", bad, loc)
		}
		if recs := logRecords(t, buf.String(), "httpapi.prefix.ignored"); len(recs) != 1 {
			t.Errorf("header %q: %d httpapi.prefix.ignored records, want 1", bad, len(recs))
		}
	}
}

// TestNewRejectsBadBasePath checks that an invalid Config.BasePath is a programming error: New panics, as it does without a store.
func TestNewRejectsBadBasePath(t *testing.T) {
	cfg := testCfg()
	cfg.BasePath = "//evil.example"
	defer func() {
		if recover() == nil {
			t.Fatal("New with an invalid BasePath did not panic")
		}
	}()
	New(fakeSvc{}, cfg)
}

// TestForwardedPrefixInLocation checks, end to end, that X-Forwarded-Prefix reaches Location only when the proxy is trusted and the
// value is a clean prefix: a forged value must never turn the Location into an open redirect (RFC-0009 §5 R3).
func TestForwardedPrefixInLocation(t *testing.T) {
	post := func(trust bool, prefix string) string {
		cfg := testCfg()
		cfg.TrustProxy = trust
		rec := do(New(fakeSvc{}, cfg), http.MethodPost, "/sessions", `{"recipe":"cpu-high","window":"1s"}`,
			map[string]string{"X-Forwarded-Prefix": prefix})
		if rec.Code != http.StatusAccepted {
			t.Fatalf("POST: status %d, want 202", rec.Code)
		}
		return rec.Header().Get("Location")
	}
	if got := post(true, "/svc/gs"); !strings.HasPrefix(got, "/svc/gs/sessions/") {
		t.Errorf("trusted header: Location = %q, want /svc/gs/sessions/...", got)
	}
	for _, bad := range []string{"/svc/gs", "//evil.example", "/../x", "http://evil.example", "/\t/evil.example", "/a\\b"} {
		for _, trust := range []bool{false, true} {
			got := post(trust, bad)
			if trust && bad == "/svc/gs" {
				continue
			}
			if got != "" && !strings.HasPrefix(got, "sessions/") {
				t.Errorf("trust=%v header %q: Location = %q, want the relative sessions/{id}", trust, bad, got)
			}
		}
	}
}

// bareMount gets the bare mount /internal/gs under Prefixed, with the given query and X-Forwarded-Prefix, and returns the response.
func bareMount(cfg Config, query, header string) *httptest.ResponseRecorder {
	h := Prefixed(New(fakeSvc{}, cfg), "/internal/gs")
	return do(h, http.MethodGet, "/internal/gs"+query, "", map[string]string{"X-Forwarded-Prefix": header})
}

// TestMountRedirectUsesPublicPrefix is the regression of finding B1 of PR #57: behind a trusted proxy the 308 of the bare mount goes to
// the public prefix, with the query kept, and not to the internal mount.
func TestMountRedirectUsesPublicPrefix(t *testing.T) {
	cfg := testCfg()
	cfg.TrustProxy = true
	rec := bareMount(cfg, "?q=1", "/svc/gs")
	if rec.Code != http.StatusPermanentRedirect {
		t.Fatalf("GET bare mount: status %d, want 308", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/svc/gs/?q=1" {
		t.Errorf("Location = %q, want /svc/gs/?q=1", loc)
	}
}

// TestMountRedirectIgnoresForgedHeader is the negative proof of the trust for the 308: without WithTrustProxy the header is ignored and
// the redirect goes to the mount.
func TestMountRedirectIgnoresForgedHeader(t *testing.T) {
	rec := bareMount(testCfg(), "", "/forged")
	if loc := rec.Header().Get("Location"); loc != "/internal/gs/" {
		t.Errorf("Location = %q, want the mount /internal/gs/", loc)
	}
}

// TestMountRedirectInvalidHeader checks that, behind a trusted proxy, a header that is not a clean prefix is ignored and logged once, and
// the 308 goes to the mount. The target never comes from the raw header, so no open redirect is possible.
func TestMountRedirectInvalidHeader(t *testing.T) {
	for _, bad := range []string{"//evil.example", "/\t/evil.example"} {
		var buf syncBuf
		cfg := testCfg()
		cfg.TrustProxy = true
		cfg.Logger = slog.New(slog.NewJSONHandler(&buf, nil))
		rec := bareMount(cfg, "", bad)
		if loc := rec.Header().Get("Location"); loc != "/internal/gs/" {
			t.Errorf("header %q: Location = %q, want the mount /internal/gs/", bad, loc)
		}
		if recs := logRecords(t, buf.String(), "httpapi.prefix.ignored"); len(recs) != 1 {
			t.Errorf("header %q: %d httpapi.prefix.ignored records, want 1", bad, len(recs))
		}
	}
}

// TestMountRedirectExplicitBasePath checks that Config.BasePath wins over the header and the mount for the 308 too.
func TestMountRedirectExplicitBasePath(t *testing.T) {
	cfg := testCfg()
	cfg.BasePath = "/x"
	cfg.TrustProxy = true
	rec := bareMount(cfg, "", "/svc/gs")
	if loc := rec.Header().Get("Location"); loc != "/x/" {
		t.Errorf("Config.BasePath: Location = %q, want /x/", loc)
	}
}

// TestMountRedirectHostileHeaders is the review round 1 table of the open redirect: every forged X-Forwarded-Prefix, even behind a trusted
// proxy, ends in the mount, and the Location is always a path on the same host.
func TestMountRedirectHostileHeaders(t *testing.T) {
	for _, bad := range []string{"/\\evil.example", "\\\\evil.example", "/a\r/evil.example", "/a\n/evil.example", "http://evil.example", "/a/../b", "/a b"} {
		cfg := testCfg()
		cfg.TrustProxy = true
		rec := bareMount(cfg, "", bad)
		loc := rec.Header().Get("Location")
		if loc != "/internal/gs/" {
			t.Errorf("header %q: Location = %q, want the mount /internal/gs/", bad, loc)
		}
		if strings.HasPrefix(loc, "//") || strings.ContainsAny(loc, "\\\r\n") {
			t.Errorf("header %q: Location %q is not a same-host path", bad, loc)
		}
	}
}

// TestMountRedirectKeepsRawQuery checks that a query with characters to escape goes through the 308 byte for byte.
func TestMountRedirectKeepsRawQuery(t *testing.T) {
	cfg := testCfg()
	cfg.TrustProxy = true
	q := "?a=%2F%2Fevil.example&b=x%20y&c=%E2%82%AC"
	rec := bareMount(cfg, q, "/svc/gs")
	if loc := rec.Header().Get("Location"); loc != "/svc/gs/"+q {
		t.Errorf("Location = %q, want %q", loc, "/svc/gs/"+q)
	}
}
