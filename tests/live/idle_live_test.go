//go:build live

// File idle_live_test.go is T5 of RFC-0007 §9 against a real loopback socket: a server with 50 keep-alive connections that wait for the
// next request gives no io.* finding. Its goroutines are server goroutines in IO wait, which R1 does not count (RFC-0007 §5 R1).
// The file sorts before ioint_live_test.go, and go test runs the tests of a package in file order, so this test runs first: the
// goroutines that the samples leave waiting on their server would otherwise show up in its dump.

package live

import (
	"context"
	"net"
	"net/http"
	"testing"

	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/tests/live/pkg/ctr"
)

// TestIdleServerLive is T5: 50 idle keep-alive connections give no io.* finding, read as a collection reads them.
func TestIdleServerLive(t *testing.T) {
	ctr.Skip(t)
	const connections = 50
	p := testprog.Program{
		Name:   "idle-live",
		Source: "internal/testprog/slowhttp/main.go",
		Run: func(ctx context.Context) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				return
			}
			srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })}
			go func() { _ = srv.Serve(ln) }()
			tr := &http.Transport{MaxIdleConnsPerHost: connections}
			for i := 0; i < connections; i++ {
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+ln.Addr().String(), nil)
				if err != nil {
					break
				}
				if resp, err := tr.RoundTrip(req); err == nil {
					_ = resp.Body.Close()
				}
			}
			<-ctx.Done()
			_ = srv.Close()
		},
	}
	fs := collect(t, p, false, goroutineCapture)
	if len(fs) != 0 {
		t.Errorf("idle server: %+v, want no io.* finding", fs)
	}
}
