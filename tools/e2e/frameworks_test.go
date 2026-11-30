// File frameworks_test.go is the end-to-end test of the eight framework examples (RFC-0009 §9 T7, BE-F2-010). It starts each
// examples/<name> binary built by make examples, drives the same routes over HTTP, and checks that the eight answer alike. It runs
// only with the e2e tag.

//go:build e2e

package e2e

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
)

// examples are the folders of examples/ that serve the GopherScope on a framework (RFC-0016 §3). Each one is built into
// bin/examples/<name> by make examples before this test runs.
var examples = []string{"nethttp", "chi", "gin", "echo", "echov4", "fiber", "fiberv2", "fasthttp"}

// mount is the public prefix of the GopherScope in every example (RFC-0016 §5 R3).
const mount = "/debug/gopherscope"

const (
	startWait = 10 * time.Second       // the listening line must come within this time
	doneWait  = 10 * time.Second       // the session must end within this time
	pollEvery = 200 * time.Millisecond // the state of the session is asked this often
)

// behavior is what one example answers on the routes that must match across the frameworks (RFC-0009 §9 T7).
type behavior struct {
	notFound     string            // body of 404 not_found for an unknown path
	unauthorized string            // body of 403 unauthorized for a request without the token
	contentTypes map[string]string // Content-Type of each route checked
	security     map[string]string // security headers of the home page
}

var (
	mu     sync.Mutex
	ports  = map[string]string{}   // address each example listened on, for TestNoOrphans
	shapes = map[string]behavior{} // what each example answered, for TestSameBehavior
)

// reply is one HTTP answer read in full.
type reply struct {
	status int
	ctype  string
	body   []byte
	header http.Header
}

var client = &http.Client{Timeout: 10 * time.Second}

// call sends one request and reads the whole answer. A non-nil body is sent as JSON; a non-empty token as a bearer credential.
func call(t *testing.T, method, url, token string, body []byte) reply {
	t.Helper()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, url, rd)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("%s %s: read body: %v", method, url, err)
	}
	return reply{status: resp.StatusCode, ctype: resp.Header.Get("Content-Type"), body: b, header: resp.Header}
}

// newToken returns a random bearer token, so that no run reuses a secret (ADR-0011).
func newToken(t *testing.T) string {
	t.Helper()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

// start runs bin/examples/<name> on a free loopback port with the token and returns the base URL of the server. The process is
// killed and waited for when the test ends, even if the test fails (no orphans, TestNoOrphans).
func start(t *testing.T, name, token string) string {
	t.Helper()
	bin := filepath.Join("..", "..", "bin", "examples", name)
	if _, err := os.Stat(bin); err != nil {
		t.Fatalf("%s: %v; run make examples before the e2e tests", bin, err)
	}
	cmd := exec.Command(bin, "-addr", "127.0.0.1:0", "-token", token)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = io.Discard // exec copies it in its own goroutine, so a full pipe cannot block the child
	if err := cmd.Start(); err != nil {
		t.Fatalf("%s: start: %v", name, err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	br := bufio.NewReader(stdout)
	first := make(chan string, 1)
	go func() {
		line, _ := br.ReadString('\n')
		first <- line
	}()
	var line string
	select {
	case line = <-first:
	case <-time.After(startWait):
		t.Fatalf("%s: no listening line within %s", name, startWait)
	}
	// Keep draining the child's stdout, so that a full pipe never blocks it in the middle of a test.
	go func() { _, _ = io.Copy(io.Discard, br) }()
	addr, ok := strings.CutPrefix(strings.TrimSpace(line), "listening on ")
	if !ok {
		t.Fatalf("%s: first line is %q, want \"listening on <address>\"", name, line)
	}
	mu.Lock()
	ports[name] = addr
	mu.Unlock()
	return "http://" + addr
}

// waitDone asks the state of the session until it ends, and fails when it ends in a state other than done.
func waitDone(t *testing.T, root, id, token string) {
	t.Helper()
	deadline := time.Now().Add(doneWait)
	for {
		r := call(t, http.MethodGet, root+"/sessions/"+id, token, nil)
		if r.status != http.StatusOK {
			t.Fatalf("GET session %s: status %d, body %s", id, r.status, r.body)
		}
		var s struct {
			State report.State `json:"state"`
		}
		if err := json.Unmarshal(r.body, &s); err != nil {
			t.Fatalf("GET session %s: %v", id, err)
		}
		switch s.State {
		case report.StateDone:
			return
		case report.StateFailed, report.StateCanceled:
			t.Fatalf("session %s ended as %s: %s", id, s.State, r.body)
		}
		if time.Now().After(deadline) {
			t.Fatalf("session %s still %s after %s", id, s.State, doneWait)
		}
		time.Sleep(pollEvery)
	}
}

// observe stores what one example answered, for TestSameBehavior.
func observe(name string, b behavior) {
	mu.Lock()
	shapes[name] = b
	mu.Unlock()
}

// errorCode reads the code of the error shape of §6 from a body.
func errorCode(t *testing.T, body []byte) string {
	t.Helper()
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		t.Fatalf("body is not the error shape: %v: %s", err, body)
	}
	return e.Error.Code
}

// TestFrameworks runs the same flow on each example: the authorizer, the home page, a session of the cpu-high recipe with a one-second
// window, its report in HTML and JSON, its CPU profile, and an unknown path. The examples run in parallel (t.Parallel).
// externalURL matches an attribute that loads a resource from an absolute or protocol-relative URL (the rule of render/html T2).
var externalURL = regexp.MustCompile(`(?i)\b(src|href|action|poster|data|srcset)\s*=\s*["']?\s*(https?:)?//`)

func TestFrameworks(t *testing.T) {
	for _, name := range examples {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			token := newToken(t)
			root := start(t, name, token) + mount

			// Step 1: the authorizer is closed by default, so a request without the token gets 403 (ADR-0011).
			denied := call(t, http.MethodGet, root+"/", "", nil)
			if denied.status != http.StatusForbidden {
				t.Fatalf("GET / without token: status %d, want 403", denied.status)
			}

			// Step 2: with the token, the home page is the HTML form that starts a session.
			home := call(t, http.MethodGet, root+"/", token, nil)
			if home.status != http.StatusOK || !bytes.Contains(home.body, []byte("<form")) {
				t.Fatalf("GET / with token: status %d, want 200 with a form", home.status)
			}

			// Step 3: a session of the cpu-high recipe is accepted with 202 and its id.
			created := call(t, http.MethodPost, root+"/sessions", token, []byte(`{"recipe":"cpu-high","window":"1s"}`))
			if created.status != http.StatusAccepted {
				t.Fatalf("POST /sessions: status %d, want 202: %s", created.status, created.body)
			}
			var c struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(created.body, &c); err != nil || c.ID == "" {
				t.Fatalf("POST /sessions: no id in %s", created.body)
			}

			// Step 4: the session ends in done.
			waitDone(t, root, c.ID, token)

			// Step 5: the report is the HTML page with the findings, and the JSON report passes its validation.
			page := call(t, http.MethodGet, root+"/sessions/"+c.ID+"/report", token, nil)
			if page.status != http.StatusOK || !bytes.Contains(page.body, []byte(`id="gs-findings"`)) {
				t.Fatalf("GET report: status %d, want 200 with id=\"gs-findings\"", page.status)
			}
			// The page loads nothing from outside the process (ADR-0009, gate of F2).
			if m := externalURL.Find(page.body); m != nil {
				t.Fatalf("GET report: the page refers to an external resource: %s", m)
			}
			js := call(t, http.MethodGet, root+"/sessions/"+c.ID+"/report.json", token, nil)
			if js.status != http.StatusOK {
				t.Fatalf("GET report.json: status %d, want 200", js.status)
			}
			rep, err := report.Decode(js.body)
			if err != nil {
				t.Fatalf("report.json: %v", err)
			}
			if err := rep.Validate(); err != nil {
				t.Fatalf("report.json fails Validate: %v", err)
			}

			// Step 6: the CPU profile is the input of go tool pprof, and the analysis reads it.
			prof := call(t, http.MethodGet, root+"/sessions/"+c.ID+"/profiles/cpu", token, nil)
			if prof.status != http.StatusOK {
				t.Fatalf("GET profiles/cpu: status %d, want 200", prof.status)
			}
			if _, err := analysis.Load([]analysis.Input{{Kind: report.KindCPU, Name: "cpu", Data: prof.body}}, analysis.Meta{}, analysis.Options{}); err != nil {
				t.Fatalf("analysis does not read profiles/cpu: %v", err)
			}

			// Step 7: an unknown path is 404 not_found, in the error shape of §6.
			missing := call(t, http.MethodGet, root+"/nao-existe", token, nil)
			if missing.status != http.StatusNotFound || errorCode(t, missing.body) != "not_found" {
				t.Fatalf("GET /nao-existe: status %d, want 404 not_found: %s", missing.status, missing.body)
			}

			observe(name, behavior{
				notFound:     string(missing.body),
				unauthorized: string(denied.body),
				contentTypes: map[string]string{
					"home":        home.ctype,
					"create":      created.ctype,
					"session":     call(t, http.MethodGet, root+"/sessions/"+c.ID, token, nil).ctype,
					"report":      page.ctype,
					"report.json": js.ctype,
					"profile":     prof.ctype,
				},
				security: map[string]string{
					"X-Content-Type-Options":  home.header.Get("X-Content-Type-Options"),
					"Referrer-Policy":         home.header.Get("Referrer-Policy"),
					"Content-Security-Policy": home.header.Get("Content-Security-Policy"),
				},
			})
		})
	}
}

// TestSameBehavior checks that the eight examples answer the shared routes alike: the error body, the content types and the security
// headers. It runs after TestFrameworks, which stores what each example answered.
func TestSameBehavior(t *testing.T) {
	mu.Lock()
	defer mu.Unlock()
	if len(shapes) != len(examples) {
		t.Fatalf("%d examples observed, want %d: TestFrameworks did not finish them all", len(shapes), len(examples))
	}
	want := shapes[examples[0]]
	for _, name := range examples[1:] {
		if got := shapes[name]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s answers differently from %s:\n got  %+v\n want %+v", name, examples[0], got, want)
		}
	}
}

// TestNoOrphans checks that no example still listens after the suite: every process was killed when its test ended.
func TestNoOrphans(t *testing.T) {
	mu.Lock()
	defer mu.Unlock()
	if len(ports) != len(examples) {
		t.Fatalf("%d examples started, want %d", len(ports), len(examples))
	}
	for name, addr := range ports {
		conn, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			_ = conn.Close()
			t.Errorf("%s still listens on %s after the suite", name, addr)
		}
	}
}

// codeBlock matches the marker that names the example of the Go block that follows it in docs/integration.md.
var codeBlock = regexp.MustCompile(`^<!-- example: ([a-z0-9]+(?:-[a-z0-9]+)*) -->$`)

// exampleBlocks returns the ```go blocks of the markdown, keyed by the example named in the marker that precedes each one.
func exampleBlocks(md string) map[string][]string {
	out := map[string][]string{}
	var name string
	var cur []string
	inBlock := false
	for _, line := range strings.Split(md, "\n") {
		if inBlock {
			if strings.TrimSpace(line) == "```" {
				out[name] = append(out[name], strings.Join(cur, "\n"))
				inBlock, name, cur = false, "", nil
				continue
			}
			cur = append(cur, line)
			continue
		}
		if m := codeBlock.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			name = m[1]
			continue
		}
		if name != "" && strings.TrimSpace(line) == "```go" {
			inBlock = true
		}
	}
	return out
}

// nonBlank returns the trimmed lines of s that are not empty.
func nonBlank(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// isSubsequence reports whether needle's lines appear in hay in the same order, not necessarily next to each other.
func isSubsequence(needle, hay []string) bool {
	i := 0
	for _, line := range hay {
		if i < len(needle) && line == needle[i] {
			i++
		}
	}
	return i == len(needle)
}

// TestDocsMatchExamples checks that every ```go block of docs/integration.md, marked with <!-- example: <name> -->, is an in-order
// part of examples/<name>/main.go, so that the guide never shows code that differs from the example.
func TestDocsMatchExamples(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "integration.md"))
	if err != nil {
		t.Fatal(err)
	}
	blocks := exampleBlocks(string(doc))
	for _, name := range examples {
		snippets := blocks[name]
		if len(snippets) == 0 {
			t.Errorf("docs/integration.md has no <!-- example: %s --> block", name)
			continue
		}
		src, err := os.ReadFile(filepath.Join("..", "..", "examples", name, "main.go"))
		if err != nil {
			t.Fatal(err)
		}
		for i, snip := range snippets {
			if !isSubsequence(nonBlank(snip), nonBlank(string(src))) {
				t.Errorf("docs/integration.md block %d of %s is not in examples/%s/main.go", i+1, name, name)
			}
		}
	}
}

// TestDocsMatchOTel checks that the Go block of docs/opentelemetry.md marked <!-- example: otel --> is an in-order part of
// examples/otel/main.go, so that the OpenTelemetry guide never shows code that differs from the example (BE-F3-011).
func TestDocsMatchOTel(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "opentelemetry.md"))
	if err != nil {
		t.Fatal(err)
	}
	snippets := exampleBlocks(string(doc))["otel"]
	if len(snippets) == 0 {
		t.Fatal("docs/opentelemetry.md has no <!-- example: otel --> block")
	}
	src, err := os.ReadFile(filepath.Join("..", "..", "examples", "otel", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	for i, snip := range snippets {
		if !isSubsequence(nonBlank(snip), nonBlank(string(src))) {
			t.Errorf("docs/opentelemetry.md block %d is not in examples/otel/main.go", i+1)
		}
	}
}
