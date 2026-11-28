// File main.go holds the worker example (RFC-0016 §3, §5 R3 and R5, ADR-0024 item 2): a service with no HTTP route of its own. Its work
// loop takes jobs until the program stops, and the GopherScope is on a diagnostic port behind an authorizer (ADR-0011). With -report it
// writes report.json and logs one line per problem with log/slog.

// Command worker runs a work loop with the GopherScope on a diagnostic port. It prints "listening on <address>" as its first line.
// With -report it runs one session of the loop, writes the report into the file given and logs one line per problem, then exits. With
// -record it runs the same session into a folder, with the normalized files of the examples.
package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"sync"
	"syscall"
	"time"

	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tools/examples/exampletest"
)

// mount is the public prefix of the GopherScope in this example (RFC-0016 §5 R3).
const mount = "/debug/gopherscope"

// workers is the number of goroutines that take jobs from the loop; the producer is one more.
const workers = 4

// items are the names the producer sends to the loop, in turn.
var items = []string{"api-gateway-v2", "billing-rc1", "search-beta", "worker-alpha", "reports-v10"}

// rulePattern is the expression each job checks its item against: the defect compiles it on every job.
const rulePattern = `^[a-z][a-z0-9]*(?:-[a-z0-9]+){0,3}-(?:v[0-9]+|rc[0-9]+|beta|alpha)$`

// ruleRe is the expression of the corrected version, compiled once when the program starts.
var ruleRe = regexp.MustCompile(rulePattern)

// compileRule is the defect: it compiles the expression on every job, so the time goes to regexp.MustCompile, called from this function.
// The finding of the example points here.
func compileRule(item string) bool {
	return regexp.MustCompile(rulePattern).MatchString(item)
}

// matchRule is the corrected version: it matches with the package variable, so no job compiles anything.
func matchRule(item string) bool {
	return ruleRe.MatchString(item)
}

// check handles one job with the defect, or with the corrected version when the example runs with -fixed.
func check(item string, fixed bool) bool {
	if fixed {
		return matchRule(item)
	}
	return compileRule(item)
}

// work runs the loop of one worker: it takes the items in turn and checks each one, until ctx ends, and then returns, so that the caller
// can wait for it (go-context-lifecycle: the loop stops on ctx). It polls ctx and never parks on a channel, so the workers stay busy and
// the block profile does not see them.
func work(ctx context.Context, fixed bool) {
	for i := 0; ctx.Err() == nil; i++ {
		_ = check(items[i%len(items)], fixed)
	}
}

// startLoop starts the workers until ctx ends. The returned function waits until all of them have returned; the caller cancels ctx
// first, so no goroutine outlives the session it serves (ADR-0006).
func startLoop(ctx context.Context, fixed bool) (wait func()) {
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() { defer wg.Done(); work(ctx, fixed) }()
	}
	return wg.Wait
}

// collect runs one session of two seconds on the loop and returns its report: the same call that -report and -record make.
func collect(s *gopherscope.Scope, fixed bool) (*report.Report, error) {
	ctx, cancel := context.WithCancel(context.Background())
	wait := startLoop(ctx, fixed)
	r, err := s.Run(ctx, collector.Recipe{Name: "worker", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
	cancel()
	wait()
	return r, err
}

// scenario runs one session of the loop with its own Scope and returns its report. The test of the example calls it too.
func scenario(fixed bool) (*report.Report, error) {
	s, err := gopherscope.New(gopherscope.WithService("worker-example"), gopherscope.WithLang("en-US"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = s.Close() }()
	return collect(s, fixed)
}

// writeReport writes r as JSON into file and logs one line per problem with log/slog (ADR-0024 item 2): the service reads the file or the
// log, and needs no page.
func writeReport(file string, r *report.Report, log *slog.Logger) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(file, append(data, '\n'), 0o644); err != nil {
		return err
	}
	for _, f := range r.Findings {
		log.Warn("problem", "code", f.Code, "function", f.Location.Function, "file", f.Location.File, "line", f.Location.Line)
	}
	return nil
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

// newDiag returns the diagnostic handler of the worker and its Scope: the GopherScope under mount, behind the authorizer of the token.
func newDiag(token string) (http.Handler, *gopherscope.Scope, error) {
	// Step 1: create the Scope; the authorizer decides who may call the API. Without a token, only 127.0.0.1 is served.
	s, err := gopherscope.New(
		gopherscope.WithService("worker-example"),
		gopherscope.WithLang("en-US"),
		gopherscope.WithAuthorizer(authorizer(token)),
	)
	if err != nil {
		return nil, nil, err
	}
	mux := http.NewServeMux()
	// Step 2: mount the API under the prefix; the same prefix goes to HandlerAt.
	mux.Handle(mount+"/", s.HandlerAt(mount))
	// Step 3: the page opens at /debug/gopherscope/; its home page lists the recipes and the form that starts a session.
	return mux, s, nil
}

// serve listens on addr for the diagnostic port and runs the loop until SIGINT or SIGTERM. Shutdown closes the server, cancels the loop,
// waits for the workers to return and then closes the Scope.
func serve(addr, token string, fixed bool) error {
	h, s, err := newDiag(token)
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
	loopCtx, cancelLoop := context.WithCancel(ctx)
	defer cancelLoop()
	wait := startLoop(loopCtx, fixed)
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	select {
	case err = <-served: // the listener failed before a signal
	case <-ctx.Done():
		_ = srv.Shutdown(context.Background())
		err = <-served
	}
	cancelLoop()
	wait()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// newLogger logs the problems of -report to stderr, one line each. The time is left out, so the recorded output does not change with
// the clock (RFC-0016 §5 R5).
func newLogger() *slog.Logger {
	opts := &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey {
			return slog.Attr{}
		}
		return a
	}}
	return slog.New(slog.NewTextHandler(os.Stderr, opts))
}

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "diagnostic address to listen on")
	token := flag.String("token", "", "when set, every request must send it as a bearer token; when empty, only 127.0.0.1 is served")
	reportFile := flag.String("report", "", "run one session of the loop, write report.json into this file, log one line per problem, and exit")
	record := flag.String("record", "", "run one session of the loop, write report.json and report.html into this folder, and exit")
	fixed := flag.Bool("fixed", false, "run the corrected check of each job, which compiles no regular expression on a job")
	flag.Parse()
	var err error
	switch {
	case *reportFile != "":
		var r *report.Report
		if r, err = scenario(*fixed); err == nil {
			err = writeReport(*reportFile, r, newLogger())
		}
	case *record != "":
		var r *report.Report
		if r, err = scenario(*fixed); err == nil {
			err = exampletest.Record(*record, r)
		}
	default:
		err = serve(*addr, *token, *fixed)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
