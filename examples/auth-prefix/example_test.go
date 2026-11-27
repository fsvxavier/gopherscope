// File example_test.go holds the invariants of the auth-prefix example (RFC-0016 §5 R3, R4 a and d, R6, §7, §9 T3 to T5) and runs the
// commands of its README.

package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// externalRE finds a script, a stylesheet or an import that loads from another origin (ADR-0009, RFC-0016 R4 d).
var externalRE = regexp.MustCompile(`(src|href)="https?://|@import[^;]*https?://`)

// linkRE finds the attributes of the page that point to a resource the browser fetches (RFC-0016 §9 T3, §5 R4 d).
var linkRE = regexp.MustCompile(`\b(?:href|src|action)="([^"]*)"`)

// testToken is the bearer token of the tests; each test server is built with it.
const testToken = "s3cret-test-token"

// startStack serves the backend and the proxy of the example on httptest servers, with token and with or without WithTrustProxy, and
// returns the public base URL: the proxy address plus publicPrefix.
func startStack(t *testing.T, token string, trust bool) string {
	t.Helper()
	backend, s, err := newBackend(token, trust)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	bsrv := httptest.NewServer(backend)
	t.Cleanup(bsrv.Close)
	target, err := url.Parse(bsrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	psrv := httptest.NewServer(newProxy(target))
	t.Cleanup(psrv.Close)
	return psrv.URL + publicPrefix
}

// mustSession runs runSession against base and stops the test when the session fails. The reportURL it returns is the page of the session
// through base, so the links of that page resolve through the proxy.
func mustSession(t *testing.T, base, token string) (raw, page []byte, reportURL string) {
	t.Helper()
	raw, page, path, err := runSession(client{base: base, token: token})
	if err != nil {
		t.Fatal(err)
	}
	return raw, page, base + path
}

// get sends a GET to u with the Authorization header auth (empty sends none) and returns its status and body.
func get(t *testing.T, u, auth string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		t.Fatal(err)
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, body
}

// TestForbiddenWithoutToken checks R3 with a token: a request without it is refused with 403, and one with the token is served (ADR-0011).
func TestForbiddenWithoutToken(t *testing.T) {
	base := startStack(t, testToken, true)
	code, body := get(t, base+"/", "")
	if code != http.StatusForbidden || !strings.Contains(string(body), "unauthorized") {
		t.Errorf("without token: status %d, want 403 with the unauthorized problem", code)
	}
	if code, _ := get(t, base+"/", "Bearer "+testToken); code != http.StatusOK {
		t.Errorf("with token: status %d, want 200", code)
	}
}

// TestNoTokenNeedsLoopback checks R3 without a token: only 127.0.0.1 is served, so the public address must be loopback and serve refuses
// any other before it listens (ADR-0011).
func TestNoTokenNeedsLoopback(t *testing.T) {
	if err := serve("0.0.0.0:0", "", io.Discard); err == nil {
		t.Error("serve without token on 0.0.0.0 started; want an error")
	}
}

// TestLinksBehindProxy runs one session through the proxy and checks that every href, src and action of the home page and of the report
// page resolves (RFC-0016 §9 T3, RFC-0009 §5 R3).
func TestLinksBehindProxy(t *testing.T) {
	base := startStack(t, testToken, true)
	_, _, reportURL := mustSession(t, base, testToken)
	for _, page := range []string{base + "/", reportURL} {
		_, body := get(t, page, "Bearer "+testToken)
		for _, m := range linkRE.FindAllSubmatch(body, -1) {
			link := string(m[1])
			if link == "" || strings.HasPrefix(link, "#") {
				continue
			}
			ref, err := url.Parse(link)
			if err != nil {
				t.Errorf("%s: link %q: %v", page, link, err)
				continue
			}
			target, err := url.Parse(page)
			if err != nil {
				t.Fatal(err)
			}
			u := target.ResolveReference(ref).String()
			code, _ := get(t, u, "Bearer "+testToken)
			want := []int{http.StatusOK, http.StatusNoContent, http.StatusSeeOther}
			if strings.HasPrefix(string(m[0]), "action") { // a form is POST only: a GET of a resolved route answers 405, a broken one 404
				want = []int{http.StatusMethodNotAllowed}
			}
			if !slices.Contains(want, code) {
				t.Errorf("%s: link %q -> %s: status %d, want one of %v", page, link, u, code, want)
			}
		}
	}
}

// TestWithoutTrustProxy shows what WithTrustProxy changes in the Location of POST /sessions. With it, the Location is an absolute path under
// the public prefix that the proxy sent, and a client behind the proxy follows it. Without it, the Location names the internal mount, which
// the proxy does not publish, so the same client gets 404 (RFC-0009 §5 R3, §10.1).
func TestWithoutTrustProxy(t *testing.T) {
	for _, tc := range []struct {
		trust  bool
		prefix string // the start of the Location
		code   int    // the status of the Location, followed from the public page
	}{
		{true, publicPrefix + "/", http.StatusOK},
		{false, internalPrefix + "/", http.StatusNotFound},
	} {
		base := startStack(t, testToken, tc.trust)
		req, err := http.NewRequest(http.MethodPost, base+"/sessions", strings.NewReader(`{"recipe":"cpu-high","window":"2s"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+testToken)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		loc := resp.Header.Get("Location")
		if resp.StatusCode != http.StatusAccepted {
			t.Fatalf("trust %v: POST sessions: status %d, want 202", tc.trust, resp.StatusCode)
		}
		if !strings.HasPrefix(loc, tc.prefix) {
			t.Errorf("trust %v: Location %q, want the prefix %q", tc.trust, loc, tc.prefix)
		}
		ref, err := url.Parse(loc)
		if err != nil {
			t.Fatal(err)
		}
		page, err := url.Parse(base + "/")
		if err != nil {
			t.Fatal(err)
		}
		u := page.ResolveReference(ref).String()
		if code, _ := get(t, u, "Bearer "+testToken); code != tc.code {
			t.Errorf("trust %v: GET %s from the public page: status %d, want %d", tc.trust, u, code, tc.code)
		}
		// The CPU profile of a session is process-wide: the next iteration waits for this session to end (409 until then).
		if _, err := waitReport(client{base: base, token: testToken}, "/sessions/"+path.Base(loc)+"/report.json"); err != nil {
			t.Fatal(err)
		}
	}
}

// TestReportInvariants runs one session through the proxy and checks the report of R4 a and the report page of R4 d: the JSON is valid and
// the page loads nothing from another origin (T3).
func TestReportInvariants(t *testing.T) {
	base := startStack(t, testToken, true)
	raw, page, _ := mustSession(t, base, testToken)
	exampletest.Decode(t, raw)
	if externalRE.Match(page) {
		t.Error("the report page loads a resource from another origin")
	}
}

// TestTokenNotLeaked runs a session with a known token and checks that the token is in neither the standard output of the run, nor the
// report files, nor the files of output/ (RFC-0016 §7, §9 T5).
func TestTokenNotLeaked(t *testing.T) {
	secret, err := randomToken()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	dir := t.TempDir()
	if err := recordSession(dir, secret, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), secret) {
		t.Error("the token is in the standard output")
	}
	for _, d := range []string{dir, "output"} {
		entries, err := os.ReadDir(d)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) == 0 {
			t.Fatalf("%s is empty", d)
		}
		for _, e := range entries {
			data, err := os.ReadFile(filepath.Join(d, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(data, []byte(secret)) {
				t.Errorf("the token is in %s", filepath.Join(d, e.Name()))
			}
		}
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
