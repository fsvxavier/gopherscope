// File main.go holds the fasthttp example (RFC-0016 §3, RFC-0009 §5 R3, ADR-0024): a small service on fasthttp with the GopherScope
// mounted under /debug/gopherscope through the fasthttp adapter, behind a real authorizer (ADR-0011). fasthttp is a dependency of this
// module and of the adapter only, not of the library (ADR-0002).

// Command fasthttp serves a small service with the GopherScope under /debug/gopherscope. It prints "listening on <address>" as its first
// line. With -record it serves on 127.0.0.1, runs one session over HTTP as a client does, writes the report into the directory given,
// and exits.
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
	"path/filepath"
	"syscall"
	"time"

	"github.com/valyala/fasthttp"

	"github.com/fsvxavier/gopherscope"
	gsfasthttp "github.com/fsvxavier/gopherscope/adapters/fasthttp"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// mount is the public prefix of the GopherScope in this example (RFC-0016 §5 R3).
const mount = "/debug/gopherscope"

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

// newService returns the handler of the example and its Scope: the application route, and the GopherScope under mount. fasthttp has no
// router, so the example composes the two by hand: the route of the application first, then the adapter, which answers its own prefix and
// leaves the other paths with the 404 of fasthttp (R5).
func newService(token string) (fasthttp.RequestHandler, *gopherscope.Scope, error) {
	// Step 1: create the Scope, which keeps the sessions; the authorizer decides who may call the API.
	s, err := gopherscope.New(
		gopherscope.WithService("fasthttp-example"),
		gopherscope.WithLang("en-US"),
		gopherscope.WithAuthorizer(authorizer(token)),
	)
	if err != nil {
		return nil, nil, err
	}
	// Step 2: the adapter answers the prefix; the handler of the application answers its own route.
	api := gsfasthttp.Handler(mount, s)
	h := func(ctx *fasthttp.RequestCtx) {
		if string(ctx.Path()) == "/hello" { // the application's own route
			ctx.SetBodyString("hello\n")
			return
		}
		api(ctx)
	}
	// Step 3: the page opens at /debug/gopherscope/; its home page lists the recipes and the form that starts a session.
	return h, s, nil
}

// listen serves with srv on ln in a goroutine and returns the channel that receives the result when the server stops.
func listen(srv *fasthttp.Server, ln net.Listener) <-chan error {
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	return done
}

// call sends one request and returns its status and body. An empty contentType or accept sends no such header.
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

// waitReport asks url for the report until the session has ended. The API answers 409 not_ready before that (RFC-0009 §4.2), and the
// client asks again, as the page does with its refresh (R4).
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

// runSession starts one session of 2 s on the server at base and waits for its end. It returns the report as JSON and the report page
// as HTML: the same HTTP calls that a client makes.
func runSession(base string) (raw, page []byte, err error) {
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

// serve listens on addr and serves until SIGINT or SIGTERM, then closes the Scope.
func serve(addr, token string) error {
	h, s, err := newService(token)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	fmt.Printf("listening on %s\n", ln.Addr())
	srv := &fasthttp.Server{Handler: h}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		_ = srv.Shutdown()
	}()
	return <-listen(srv, ln)
}

// recordSession serves on 127.0.0.1:0, runs one session over HTTP, writes report.json (normalized, RFC-0016 §5 R5) and report.html
// into dir, and stops the server.
func recordSession(dir string) error {
	h, s, err := newService("")
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	fmt.Printf("listening on %s\n", ln.Addr())
	srv := &fasthttp.Server{Handler: h}
	done := listen(srv, ln)
	defer func() {
		_ = srv.Shutdown()
		<-done
	}()
	raw, page, err := runSession("http://" + ln.Addr().String())
	if err != nil {
		return err
	}
	r, err := report.Decode(raw)
	if err != nil {
		return err
	}
	if err := exampletest.Record(dir, r); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "report.html"), page, 0o644)
}

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "address to listen on")
	token := flag.String("token", "", "when set, every request must send it as a bearer token; when empty, only 127.0.0.1 is served")
	record := flag.String("record", "", "run one session over HTTP, write report.json and report.html into this directory, and exit")
	flag.Parse()
	var err error
	if *record != "" {
		err = recordSession(*record)
	} else {
		err = serve(*addr, *token)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
