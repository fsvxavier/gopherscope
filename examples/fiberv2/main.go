// File main.go holds the fiber v2 example (RFC-0016 §3, RFC-0009 §5 R3, ADR-0024): a small service on fiber v2 with the GopherScope mounted
// under /debug/gopherscope through the fiber adapter, behind a real authorizer (ADR-0011). fiber v2 is a dependency of this module and of
// the adapter only, not of the library (ADR-0002).

// Command fiberv2 serves a small service with the GopherScope under /debug/gopherscope. It prints "listening on <address>" as its first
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
	"regexp"
	"sync"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/fsvxavier/gopherscope"
	gsfiberv2 "github.com/fsvxavier/gopherscope/adapters/fiberv2"
	"github.com/fsvxavier/gopherscope/exporters/pdf"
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

// newService returns the app of the example and its Scope: the application route, and the GopherScope under mount. The app prints no
// banner, so the first line of the process is the listening line (R3).
func newService(token string, fixed bool) (*fiber.App, *gopherscope.Scope, error) {
	// Step 1: create the Scope, which keeps the sessions; the authorizer decides who may call the API.
	s, err := gopherscope.New(
		gopherscope.WithService("fiberv2-example"),
		gopherscope.WithLang("en-US"),
		gopherscope.WithAuthorizer(authorizer(token)),
		gopherscope.WithExporter(pdf.New()), // the PDF format of report.pdf (RFC-0011 §6); the DOCX and CSV are default
	)
	if err != nil {
		return nil, nil, err
	}
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Get("/hello", func(c *fiber.Ctx) error { return c.SendString("hello\n") })                        // the application's own route
	app.Get("/slug", func(c *fiber.Ctx) error { return c.SendString(checkSlug(c.Query("name"), fixed)) }) // the route with the planted defect (see checkSlug)
	// Step 2: mount the API under the prefix with the adapter; it registers the prefix and its wildcard.
	gsfiberv2.Mount(app, mount, s)
	// Step 3: the page opens at /debug/gopherscope/; its home page lists the recipes and the form that starts a session.
	return app, s, nil
}

// listen serves app on ln in a goroutine and returns the channel that receives the result when the app stops. The banner of fiber is
// off, so the first line of the process stays the listening line (R3).
func listen(app *fiber.App, ln net.Listener) <-chan error {
	done := make(chan error, 1)
	go func() { done <- app.Listener(ln) }()
	return done
}

// slugPattern is the expression of the route /slug: the planted defect compiles it on every request (RFC-0004 §5 R3, cpu.regex_compile).
const slugPattern = `^[a-z][a-z0-9]*(?:-[a-z0-9]+){0,3}-(?:v[0-9]+|rc[0-9]+|beta|alpha)$`

// slugRe is the expression of the corrected version, compiled once when the program starts.
var slugRe = regexp.MustCompile(slugPattern)

// compileSlug is the defect: it compiles the expression on every request, so the time goes to regexp.MustCompile, called from this
// function. The finding of the example points here.
func compileSlug(name string) bool {
	return regexp.MustCompile(slugPattern).MatchString(name)
}

// matchSlug is the corrected version: it matches with the package variable, so no request compiles anything.
func matchSlug(name string) bool {
	return slugRe.MatchString(name)
}

// checkSlug answers the route /slug with the defect, or with the corrected version when the example runs with -fixed.
func checkSlug(name string, fixed bool) string {
	var ok bool
	if fixed {
		ok = matchSlug(name)
	} else {
		ok = compileSlug(name)
	}
	if ok {
		return "valid\n"
	}
	return "invalid\n"
}

// load sends requests to url until stop is closed, so that the window of a session sees the work of the route (RFC-0016 §5 R4).
func load(url string, stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		default:
		}
		_, _, _ = call(http.MethodGet, url, "", "", nil)
	}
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
	stop := make(chan struct{})
	var clients sync.WaitGroup
	defer func() { // the clients stop and drop their keep-alive connections, so the server can shut down (fiber v2 waits for them)
		close(stop)
		clients.Wait()
		http.DefaultClient.CloseIdleConnections()
	}()
	for range 4 { // four clients keep the route busy while the session lasts
		clients.Add(1)
		go func() { defer clients.Done(); load(base+"/slug?name=api-gateway-v2", stop) }()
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

// serve listens on addr and serves until SIGINT or SIGTERM, then closes the Scope.
func serve(addr, token string, fixed bool) error {
	app, s, err := newService(token, fixed)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	fmt.Printf("listening on %s\n", ln.Addr())
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		_ = app.Shutdown()
	}()
	return <-listen(app, ln)
}

// recordSession serves on 127.0.0.1:0, runs one session over HTTP, writes report.json (normalized, RFC-0016 §5 R5) and report.html
// into dir, and stops the server.
func recordSession(dir string, fixed bool) error {
	app, s, err := newService("", fixed)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	fmt.Printf("listening on %s\n", ln.Addr())
	done := listen(app, ln)
	defer func() {
		_ = app.Shutdown()
		<-done
	}()
	raw, _, err := runSession("http://" + ln.Addr().String())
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
	return nil
}

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "address to listen on")
	token := flag.String("token", "", "when set, every request must send it as a bearer token; when empty, only 127.0.0.1 is served")
	record := flag.String("record", "", "run one session over HTTP, write report.json and report.html into this directory, and exit")
	fixed := flag.Bool("fixed", false, "serve the corrected route /slug, which compiles no regular expression on a request")
	flag.Parse()
	var err error
	if *record != "" {
		err = recordSession(*record, *fixed)
	} else {
		err = serve(*addr, *token, *fixed)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
