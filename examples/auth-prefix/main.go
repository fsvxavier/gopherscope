// File main.go holds the example of token authorization and of a prefix behind a reverse proxy (ADR-0011, RFC-0009 §5 R3, RFC-0016 §7).
// The GopherScope listens on an internal address under internalPrefix; a reverse proxy publishes it under publicPrefix and sends
// X-Forwarded-Prefix, which the API reads only because WithTrustProxy is set on it.

// Command auth-prefix serves the GopherScope behind a reverse proxy at /svc/gs, with a bearer token (ADR-0011, RFC-0016 §5 R3). The
// first line it prints is "listening on <address>" of the public proxy; the second is "internal on <address>". With -record it runs one
// session through the proxy, as a client does, writes report.json and report.html into the directory given, and exits.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// internalPrefix is where the GopherScope is mounted on the internal listener, which only the proxy reaches.
const internalPrefix = "/internal/gs"

// publicPrefix is the path the proxy publishes. It is the prefix that the links of the API must carry for a client behind the proxy.
const publicPrefix = "/svc/gs"

// authorizer lets a request through with the bearer token when one is set. Without a token it serves only the loopback address 127.0.0.1
// (RFC-0016 §5 R3, ADR-0011). Behind the proxy of this example every request comes from 127.0.0.1, so the loopback rule alone does not
// close the public port: serve refuses to listen on a non-loopback address without -token, and that guard keeps the endpoint closed.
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

// newBackend returns the handler of the GopherScope mounted at internalPrefix, and its Scope. With trustProxy, WithTrustProxy lets the API
// read X-Forwarded-Prefix, which the proxy of this example sends, so its Location headers carry publicPrefix. Without it, the Location
// headers carry internalPrefix, which the public path does not reach (RFC-0009 §5 R3).
func newBackend(token string, trustProxy bool) (http.Handler, *gopherscope.Scope, error) {
	opts := []gopherscope.Option{
		gopherscope.WithService("auth-prefix-example"),
		gopherscope.WithLang("en-US"),
		gopherscope.WithAuthorizer(authorizer(token)),
	}
	if trustProxy {
		opts = append(opts, gopherscope.WithTrustProxy()) // explicit: only the proxy in front of this handler sets the header
	}
	s, err := gopherscope.New(opts...)
	if err != nil {
		return nil, nil, err
	}
	// The mux serves only the internal prefix, as before: HandlerAt passes a path outside the mount through unchanged. HandlerAt cuts the
	// mount off, and the links take their prefix from X-Forwarded-Prefix when it is trusted, and from the mount otherwise (RFC-0009 §5 R3).
	mux := http.NewServeMux()
	mux.Handle(internalPrefix+"/", s.HandlerAt(internalPrefix))
	return mux, s, nil
}

// newProxy returns the public handler: it sends publicPrefix to target under internalPrefix, and sets X-Forwarded-Prefix to publicPrefix.
// Set replaces any value the client sent, so a client cannot choose the prefix of the links (RFC-0009 §5 R3).
func newProxy(target *url.URL) http.Handler {
	rp := &httputil.ReverseProxy{Rewrite: func(pr *httputil.ProxyRequest) {
		pr.SetURL(target)
		pr.Out.URL.Path = internalPrefix + strings.TrimPrefix(pr.In.URL.Path, publicPrefix)
		pr.Out.URL.RawPath = ""
		pr.Out.Header.Set("X-Forwarded-Prefix", publicPrefix)
	}}
	mux := http.NewServeMux()
	mux.Handle(publicPrefix+"/", rp)
	return mux
}

// randomToken returns a random bearer token of 128 bits, in hexadecimal. -record uses it when no -token is given, so that the run is
// authorized and its token is never printed (RFC-0016 §7).
func randomToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// isLoopback reports whether addr, as host:port, names the loopback interface.
func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// stack is the backend and the proxy listening: the internal listener, reached only by the proxy, and the public one.
type stack struct {
	internal, public net.Listener
	servers          []*http.Server
	scope            *gopherscope.Scope
}

// listen builds the backend and the proxy and listens on 127.0.0.1:0 for the backend and on publicAddr for the proxy. Serving starts in the
// background; close stops it.
func listen(publicAddr, token string) (*stack, error) {
	backend, s, err := newBackend(token, true)
	if err != nil {
		return nil, err
	}
	internal, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = s.Close()
		return nil, err
	}
	public, err := net.Listen("tcp", publicAddr)
	if err != nil {
		_ = internal.Close()
		_ = s.Close()
		return nil, err
	}
	target := &url.URL{Scheme: "http", Host: internal.Addr().String()}
	st := &stack{internal: internal, public: public, scope: s}
	for _, h := range []http.Handler{backend, newProxy(target)} {
		srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second}
		st.servers = append(st.servers, srv)
	}
	go func() { _ = st.servers[0].Serve(internal) }()
	go func() { _ = st.servers[1].Serve(public) }()
	return st, nil
}

// announce prints the two addresses, the public one first, as the README expects them.
func (st *stack) announce(out io.Writer) error {
	if _, err := fmt.Fprintf(out, "listening on %s\n", st.public.Addr()); err != nil {
		return err
	}
	_, err := fmt.Fprintf(out, "internal on %s\n", st.internal.Addr())
	return err
}

// close stops both servers and closes the Scope.
func (st *stack) close() {
	for _, srv := range st.servers {
		_ = srv.Shutdown(context.Background())
	}
	_ = st.scope.Close()
}

// client sends requests to one base URL with the bearer token.
type client struct {
	base, token string
}

// do sends one request to path under the base and returns its status and body. An empty contentType or accept sends no such header.
func (c client) do(method, path, contentType, accept string, body []byte) (int, []byte, error) {
	req, err := http.NewRequest(method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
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

// waitReport asks for the report of a session until the session has ended. The API answers 409 not_ready before that (RFC-0009 §4.2),
// and the client asks again, as the page does with its refresh.
func waitReport(c client, path string) ([]byte, error) {
	for range 200 {
		code, data, err := c.do(http.MethodGet, path, "", "application/json", nil)
		if err != nil {
			return nil, err
		}
		switch code {
		case http.StatusOK:
			return data, nil
		case http.StatusConflict:
			time.Sleep(100 * time.Millisecond)
		default:
			return nil, fmt.Errorf("GET %s: status %d", path, code)
		}
	}
	return nil, fmt.Errorf("GET %s: the session did not end", path)
}

// runSession starts one session of 2 s through the proxy at c.base and waits for its end. It returns the report as JSON, the report page as
// HTML and the path of that page, for the links the page carries. These are the HTTP calls that a client makes.
func runSession(c client) (raw, page []byte, reportPath string, err error) {
	body := []byte(`{"recipe":"cpu-high","window":"2s"}`)
	code, data, err := c.do(http.MethodPost, "/sessions", "application/json", "application/json", body)
	if err != nil {
		return nil, nil, "", err
	}
	if code != http.StatusAccepted {
		return nil, nil, "", fmt.Errorf("POST sessions: status %d", code)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &created); err != nil {
		return nil, nil, "", err
	}
	path := "/sessions/" + created.ID
	if raw, err = waitReport(c, path+"/report.json"); err != nil {
		return nil, nil, "", err
	}
	code, page, err = c.do(http.MethodGet, path+"/report", "", "text/html", nil)
	if err != nil {
		return nil, nil, "", err
	}
	if code != http.StatusOK {
		return nil, nil, "", fmt.Errorf("GET report: status %d", code)
	}
	return raw, page, path + "/report", nil
}

// serve listens on publicAddr and serves until SIGINT or SIGTERM, then closes the servers and the Scope. Without a token the public address
// must be loopback, because the API then serves only 127.0.0.1 and the proxy adds no client address (ADR-0011).
func serve(publicAddr, token string, out io.Writer) error {
	if token == "" && !isLoopback(publicAddr) {
		return errors.New("without -token, -addr must be a loopback address")
	}
	st, err := listen(publicAddr, token)
	if err != nil {
		return err
	}
	if err := st.announce(out); err != nil {
		st.close()
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	st.close()
	return nil
}

// recordSession serves on 127.0.0.1:0 with token (a random one when empty), runs one session through the proxy, writes report.json
// (normalized, RFC-0016 §5 R5) and report.html into dir, and stops the servers. It prints the addresses to out, never the token.
func recordSession(dir, token string, out io.Writer) error {
	if token == "" {
		t, err := randomToken()
		if err != nil {
			return err
		}
		token = t
	}
	st, err := listen("127.0.0.1:0", token)
	if err != nil {
		return err
	}
	defer st.close()
	if err := st.announce(out); err != nil {
		st.close()
		return err
	}
	raw, _, _, err := runSession(client{base: "http://" + st.public.Addr().String() + publicPrefix, token: token})
	if err != nil {
		return err
	}
	r, err := report.Decode(raw)
	if err != nil {
		return err
	}
	// exampletest.Record writes report.html from the normalized report, so the page never carries the machine name (RFC-0016 §10.1).
	return exampletest.Record(dir, r)
}

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "address of the public proxy; without -token it must be a loopback address")
	token := flag.String("token", "", "when set, every request must send it as a bearer token; when empty, only 127.0.0.1 is served")
	record := flag.String("record", "", "run one session through the proxy, write report.json and report.html into this directory, and exit")
	flag.Parse()
	var err error
	if *record != "" {
		err = recordSession(*record, *token, os.Stdout)
	} else {
		err = serve(*addr, *token, os.Stdout)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
