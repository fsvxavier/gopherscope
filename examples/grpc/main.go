// File main.go holds the gRPC example (RFC-0016 §3, §5 R3, ADR-0024 item 3): a gRPC server on the standard health service of
// google.golang.org/grpc, and the GopherScope on a diagnostic port over HTTP in the same process, behind an authorizer (ADR-0011). The
// gRPC module is a dependency of this example only; the root module stays free of it.

// Command grpc serves the gRPC health service and the GopherScope on a diagnostic port in one process. It prints "listening on
// <address>" for the diagnostic port and "grpc on <address>" for the gRPC server, as its first two lines. With -record it runs one
// session over HTTP and gRPC clients, writes the report into a folder, and exits.
package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"sync"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// mount is the public prefix of the GopherScope in this example (RFC-0016 §5 R3).
const mount = "/debug/gopherscope"

// serviceName is the service of the health server that the clients call; SetServingStatus registers it at start.
const serviceName = "api-gateway-v2"

// servicePattern is the expression each Check validates its service name with: the defect compiles it on every call.
const servicePattern = `^[a-z][a-z0-9]*(?:-[a-z0-9]+){0,3}-(?:v[0-9]+|rc[0-9]+|beta|alpha)$`

// serviceRe is the expression of the corrected version, compiled once when the program starts.
var serviceRe = regexp.MustCompile(servicePattern)

// compileService is the defect: it compiles the expression on every Check, so the time goes to regexp.MustCompile, called from this
// function. The finding of the example points here.
func compileService(name string) bool {
	return regexp.MustCompile(servicePattern).MatchString(name)
}

// matchService is the corrected version: it matches with the package variable, so no call compiles anything.
func matchService(name string) bool {
	return serviceRe.MatchString(name)
}

// checkName validates a service name with the defect, or with the corrected version when the example runs with -fixed.
func checkName(name string, fixed bool) bool {
	if fixed {
		return matchService(name)
	}
	return compileService(name)
}

// checker is the health service of the example: the standard health server of google.golang.org/grpc/health, whose Check first validates
// the name it is asked for. An invalid name gets INVALID_ARGUMENT and is not looked up.
type checker struct {
	*health.Server
	fixed bool
}

// Check validates the service name of req, then answers it with the standard health server.
func (c checker) Check(ctx context.Context, req *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {
	if name := req.GetService(); name != "" && !checkName(name, c.fixed) {
		return nil, status.Error(codes.InvalidArgument, "service name not valid")
	}
	return c.Server.Check(ctx, req)
}

// authorizer lets a request through with the bearer token when one is set. Without a token it serves only the loopback address
// 127.0.0.1 (RFC-0016 §5 R3, ADR-0011), so no endpoint is open to the network by default.
func authorizer(token string) gopherscope.Authorizer {
	return func(r *http.Request) error {
		if token != "" {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 { // constant time: the token is a secret
				return errors.New("missing or wrong bearer token")
			}
			return nil
		}
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || host != "127.0.0.1" {
			return errors.New("not from 127.0.0.1 and no token set")
		}
		return nil
	}
}

// newService returns the diagnostic handler, the Scope and the gRPC server of the example: the GopherScope under mount, and the health
// service with the checker. The steps of the README are the comments below.
func newService(token string, fixed bool) (http.Handler, *gopherscope.Scope, *grpc.Server, error) {
	// Step 1: create the Scope; the authorizer decides who may call the API. Without a token, only 127.0.0.1 is served.
	s, err := gopherscope.New(
		gopherscope.WithService("grpc-example"),
		gopherscope.WithLang("en-US"),
		gopherscope.WithAuthorizer(authorizer(token)),
	)
	if err != nil {
		return nil, nil, nil, err
	}
	// Step 2: serve gRPC. The health service answers Check for the service name, and the checker validates the name first.
	hs := health.NewServer()
	hs.SetServingStatus(serviceName, healthpb.HealthCheckResponse_SERVING)
	gs := grpc.NewServer()
	healthpb.RegisterHealthServer(gs, checker{Server: hs, fixed: fixed})
	// Step 3: mount the API under the prefix on the diagnostic port; the page opens at /debug/gopherscope/.
	mux := http.NewServeMux()
	mux.Handle(mount+"/", s.HandlerAt(mount))
	return mux, s, gs, nil
}

// load calls Check on the health service at addr until stop is closed, so that the window of a session sees the work of the service
// (RFC-0016 §5 R4). Each call has its own deadline.
func load(addr string, stop <-chan struct{}) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	client := healthpb.NewHealthClient(conn)
	for {
		select {
		case <-stop:
			return
		default:
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_, _ = client.Check(ctx, &healthpb.HealthCheckRequest{Service: serviceName})
		cancel()
	}
}

// call sends one request to the diagnostic port and returns its status and body. An empty contentType or accept sends no such header.
func call(method, url, contentType, accept string, body []byte) (int, []byte, error) {
	req, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	return resp.StatusCode, data, err
}

// waitReport asks url for the report until the session has ended. The API answers 409 not_ready before that (RFC-0009 §4.2).
func waitReport(url string) ([]byte, error) {
	for range 200 {
		code, data, err := call(http.MethodGet, url, "", "application/json", nil)
		if err != nil {
			return nil, err
		}
		switch code {
		case http.StatusOK:
			return data, nil
		case http.StatusConflict:
			time.Sleep(100 * time.Millisecond)
		default:
			return nil, fmt.Errorf("GET %s: status %d", url, code)
		}
	}
	return nil, fmt.Errorf("GET %s: the session did not end", url)
}

// runSession starts one session of 2 s on the diagnostic port at base and waits for its end, while four gRPC clients call the health
// service at grpcAddr. It returns the report as JSON and the report page as HTML: the same HTTP calls that a client makes.
func runSession(base, grpcAddr string) (raw, page []byte, err error) {
	stop := make(chan struct{})
	var clients sync.WaitGroup
	defer func() { // the clients close their connections before the caller stops the gRPC server
		close(stop)
		clients.Wait()
		http.DefaultClient.CloseIdleConnections()
	}()
	for range 4 { // four clients keep the service busy while the session lasts
		clients.Add(1)
		go func() { defer clients.Done(); load(grpcAddr, stop) }()
	}
	body := []byte(`{"recipe":"cpu-high","window":"2s"}`)
	code, data, err := call(http.MethodPost, base+mount+"/sessions", "application/json", "application/json", body)
	if err != nil {
		return nil, nil, err
	}
	if code != http.StatusAccepted {
		return nil, nil, fmt.Errorf("POST sessions: status %d", code)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &created); err != nil {
		return nil, nil, err
	}
	session := base + mount + "/sessions/" + created.ID
	if raw, err = waitReport(session + "/report.json"); err != nil {
		return nil, nil, err
	}
	code, page, err = call(http.MethodGet, session+"/report", "", "text/html", nil)
	if err != nil {
		return nil, nil, err
	}
	if code != http.StatusOK {
		return nil, nil, fmt.Errorf("GET report: status %d", code)
	}
	return raw, page, nil
}

// serve listens on addr for the diagnostic port and on grpcAddr for gRPC, and serves until SIGINT or SIGTERM. Then it stops both, and
// closes the Scope.
func serve(grpcAddr, addr, token string, fixed bool) error {
	h, s, gs, err := newService(token, fixed)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	gln, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		_ = ln.Close()
		return err
	}
	fmt.Printf("listening on %s\n", ln.Addr())
	fmt.Printf("grpc on %s\n", gln.Addr())
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second}
	served := make(chan error, 2)
	go func() { served <- srv.Serve(ln) }()
	go func() { served <- gs.Serve(gln) }()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var errs []error
	select {
	case e := <-served: // one server failed before a signal
		errs = append(errs, e)
	case <-ctx.Done():
	}
	_ = srv.Shutdown(context.Background())
	gs.GracefulStop()
	for len(errs) < 2 {
		errs = append(errs, <-served)
	}
	for _, e := range errs {
		if e != nil && !errors.Is(e, http.ErrServerClosed) {
			return e
		}
	}
	return nil
}

// recordSession serves on 127.0.0.1 with random ports, runs one session over HTTP while gRPC clients call the service, writes
// report.json (normalized, RFC-0016 §5 R5) and report.html into dir, and stops both servers.
func recordSession(dir string, fixed bool) error {
	h, s, gs, err := newService("", fixed)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	gln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = ln.Close()
		return err
	}
	fmt.Printf("listening on %s\n", ln.Addr())
	fmt.Printf("grpc on %s\n", gln.Addr())
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	go func() { _ = gs.Serve(gln) }()
	defer func() { _ = srv.Close() }()
	defer gs.Stop()
	raw, _, err := runSession("http://"+ln.Addr().String(), gln.Addr().String())
	if err != nil {
		return err
	}
	r, err := report.Decode(raw)
	if err != nil {
		return err
	}
	return exampletest.Record(dir, r)
}

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "diagnostic address to listen on")
	grpcAddr := flag.String("grpc-addr", "127.0.0.1:0", "gRPC address to listen on")
	token := flag.String("token", "", "when set, every request to the diagnostic port must send it as a bearer token; when empty, only 127.0.0.1 is served")
	record := flag.String("record", "", "run one session over HTTP and gRPC, write report.json and report.html into this folder, and exit")
	fixed := flag.Bool("fixed", false, "serve the corrected check of the service name, which compiles no regular expression on a call")
	flag.Parse()
	var err error
	if *record != "" {
		err = recordSession(*record, *fixed)
	} else {
		err = serve(*grpcAddr, *addr, *token, *fixed)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
