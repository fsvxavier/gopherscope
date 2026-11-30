// File security_test.go holds the negative proofs of the authorization and of the limits (RFC-0012 §5 R1, R2, R4; ADR-0011): a refused
// request does no work and learns nothing about the state of the API, an authorizer that panics never opens a route, and two starts at
// once never both pass the checks.

package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/fsvxavier/gopherscope/collector"
)

// TestDeniedLearnsNothing: while a session runs, a refused DELETE does not cancel it and a refused POST answers 403 with the same body as
// any other refusal, not 409 busy: the state of the API is not shown to someone the authorizer refuses.
func TestDeniedLearnsNothing(t *testing.T) {
	svc := newFake(Result{})
	var allow atomic.Bool
	allow.Store(true)
	cfg := testCfg()
	cfg.Authorize = func(*http.Request) (string, error) {
		if allow.Load() {
			return "", nil
		}
		return "", errors.New("user bob lacks role sre")
	}
	h := New(svc, cfg)
	if rec := post(h, `{"recipe":"cpu-high","window":"1s"}`); rec.Code != http.StatusAccepted {
		t.Fatalf("start: status %d, want 202", rec.Code)
	}
	ctx := <-svc.ctxs
	allow.Store(false)

	rec := post(h, `{"recipe":"cpu-high","window":"1s"}`)
	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "busy") || strings.Contains(rec.Body.String(), "bob") {
		t.Errorf("refused POST while busy: status %d body %q, want 403 with the generic body", rec.Code, rec.Body.String())
	}
	del := httptest.NewRecorder()
	h.ServeHTTP(del, httptest.NewRequest(http.MethodDelete, "/sessions/anything", nil))
	if del.Code != http.StatusForbidden {
		t.Errorf("refused DELETE: status %d, want 403", del.Code)
	}
	if ctx.Err() != nil {
		t.Errorf("a refused request cancelled the running session")
	}
	close(svc.release)
}

// TestAuthorizerPanicFailsClosed: an authorizer that panics gives no response past the check and the Service is not called. net/http
// recovers the panic of a real server and closes the connection; here the test recovers it.
func TestAuthorizerPanicFailsClosed(t *testing.T) {
	var calls atomic.Int32
	svc := fakeSvc{fn: func(context.Context, collector.Recipe, Meta) Result { calls.Add(1); return Result{} }}
	cfg := testCfg()
	cfg.Authorize = func(*http.Request) (string, error) { panic("authorizer broke") }
	h := New(svc, cfg)
	rec := httptest.NewRecorder()
	func() {
		defer func() { _ = recover() }()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/sessions", strings.NewReader(`{"recipe":"cpu-high","window":"1s"}`)))
	}()
	// A recorder reports 200 when nothing was written, so the check is on the body and on the Service.
	if rec.Body.Len() != 0 || calls.Load() != 0 {
		t.Errorf("authorizer panic: body %q, service calls %d, want nothing written and no call", rec.Body.String(), calls.Load())
	}
}

// TestConcurrentStartsOnePasses (R4): many POSTs at once start exactly one session; the others get 409 and the Service runs once.
func TestConcurrentStartsOnePasses(t *testing.T) {
	svc := newFake(Result{})
	h := New(svc, testCfg())
	const n = 16
	var wg sync.WaitGroup
	var accepted, conflict atomic.Int32
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch post(h, `{"recipe":"cpu-high","window":"1s"}`).Code {
			case http.StatusAccepted:
				accepted.Add(1)
			case http.StatusConflict:
				conflict.Add(1)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 1 || conflict.Load() != n-1 {
		t.Errorf("accepted %d, conflict %d of %d concurrent starts, want 1 and %d", accepted.Load(), conflict.Load(), n, n-1)
	}
	close(svc.release)
}
