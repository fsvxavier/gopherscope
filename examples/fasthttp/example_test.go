// File example_test.go holds the invariants of the fasthttp example (RFC-0016 §5 R3, R4 a and d) and runs the commands of its README.

package main

import (
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/valyala/fasthttp"

	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// externalRE finds a script, a stylesheet or an import that loads from another origin (ADR-0009, RFC-0016 R4 d).
var externalRE = regexp.MustCompile(`(src|href)="https?://|@import[^;]*https?://`)

// serveTest serves h on 127.0.0.1 for the test and returns the base URL; the server is shut down when the test ends.
func serveTest(t *testing.T, h fasthttp.RequestHandler) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &fasthttp.Server{Handler: h}
	done := listen(srv, ln)
	t.Cleanup(func() {
		_ = srv.Shutdown()
		<-done
	})
	return "http://" + ln.Addr().String()
}

// TestSession runs one session over HTTP on the example and checks what it serves: the report is valid (R4 a), and the report page
// loads nothing from another origin (R4 d).
func TestSession(t *testing.T) {
	h, s, err := newService("")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	raw, page, err := runSession(serveTest(t, h))
	if err != nil {
		t.Fatal(err)
	}
	exampletest.Decode(t, raw)
	if externalRE.Match(page) {
		t.Error("the report page loads a resource from another origin")
	}
}

// TestToken checks the token of R3: with a token, a request without it is refused, and a request with it is served.
func TestToken(t *testing.T) {
	h, s, err := newService("s3cret")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	base := serveTest(t, h)
	for header, want := range map[string]int{"": http.StatusForbidden, "Bearer s3cret": http.StatusOK} {
		req, err := http.NewRequest(http.MethodGet, base+mount+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("Authorization %q: status %d, want %d (%s)", header, resp.StatusCode, want, strings.TrimSpace(string(body)))
		}
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}
