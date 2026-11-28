// File example_test.go holds the invariants of the gRPC example (RFC-0016 §5 R3 and R4, ADR-0024 item 3) and runs the commands of its README.

package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// externalRE finds a script, a stylesheet or an import that loads from another origin (ADR-0009, RFC-0016 R4 d).
var externalRE = regexp.MustCompile(`(src|href)="https?://|@import[^;]*https?://`)

// serveGRPC listens on 127.0.0.1 with a random port, serves the gRPC server of h on it, and stops it when the test ends.
func serveGRPC(t *testing.T, gs *grpc.Server) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = gs.Serve(ln) }()
	t.Cleanup(gs.Stop)
	return ln.Addr().String()
}

// TestReportInvariants runs one session over HTTP and gRPC and checks that the report is valid (R4 a), that the defect is found in
// compileService on its line of main.go (R4 b), and that the report page loads nothing from another origin (R4 d).
func TestReportInvariants(t *testing.T) {
	h, s, gs, err := newService("", false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	srv := httptest.NewServer(h)
	defer srv.Close()
	raw, page, err := runSession(srv.URL, serveGRPC(t, gs))
	if err != nil {
		t.Fatal(err)
	}
	got := exampletest.Decode(t, raw)
	if !exampletest.HasFinding(got, "cpu.regex_compile", "compileService", "main.go") {
		t.Error("the defect of the health check gives no cpu.regex_compile in compileService")
	}
	if externalRE.Match(page) {
		t.Error("the report page loads a resource from another origin")
	}
}

// TestFixedClean runs one session on the corrected check (-fixed): the report has no finding in main.go, whatever its code (PRJ-08 §3).
func TestFixedClean(t *testing.T) {
	h, s, gs, err := newService("", true)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	srv := httptest.NewServer(h)
	defer srv.Close()
	raw, _, err := runSession(srv.URL, serveGRPC(t, gs))
	if err != nil {
		t.Fatal(err)
	}
	got := exampletest.Decode(t, raw)
	for _, f := range got.Findings {
		if strings.HasSuffix(f.Location.File, "main.go") {
			t.Errorf("-fixed gives %s in %s", f.Code, exampletest.Where(f))
		}
	}
}

// TestCheckValidatesName calls the health service over gRPC: the registered name is SERVING, an invalid name gets INVALID_ARGUMENT
// and an unknown valid name gets NOT_FOUND from the standard health server.
func TestCheckValidatesName(t *testing.T) {
	_, s, gs, err := newService("", false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	addr := serveGRPC(t, gs)
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	client := healthpb.NewHealthClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cases := map[string]codes.Code{serviceName: codes.OK, "Not_Valid!": codes.InvalidArgument, "unknown-v1": codes.NotFound}
	for name, want := range cases {
		resp, err := client.Check(ctx, &healthpb.HealthCheckRequest{Service: name})
		if got := status.Code(err); got != want {
			t.Errorf("Check(%q) code %v, want %v (resp %v)", name, got, want, resp)
		}
	}
}

// TestForbiddenWithoutToken checks R3 and ADR-0011 on the diagnostic port: with a token, a request without it gets 403, and a request
// with it gets 200.
func TestForbiddenWithoutToken(t *testing.T) {
	h, s, gs, err := newService("s3cret", false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	defer gs.Stop()
	srv := httptest.NewServer(h)
	defer srv.Close()
	for header, want := range map[string]int{"": http.StatusForbidden, "Bearer s3cret": http.StatusOK} {
		req, err := http.NewRequest(http.MethodGet, srv.URL+mount+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("Authorization %q: status %d, want %d", header, resp.StatusCode, want)
		}
	}
}

// TestReadmeCommands runs the verifiable commands of README.md.
func TestReadmeCommands(t *testing.T) {
	exampletest.RunReadme(t)
}

// TestAuthorizerLoopbackWithoutToken checks the branch without a token: only 127.0.0.1 passes (RFC-0016 §5 R3, ADR-0011; PR #62
// review B1).
func TestAuthorizerLoopbackWithoutToken(t *testing.T) {
	auth := authorizer("")
	for addr, ok := range map[string]bool{"127.0.0.1:5000": true, "10.0.0.5:5000": false, "[::1]:5000": false, "bad": false} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = addr
		if err := auth(r); (err == nil) != ok {
			t.Errorf("authorizer(\"\") with RemoteAddr %q: err = %v, want pass = %v", addr, err, ok)
		}
	}
}
