// File gopherscope_maskcancel_test.go checks that the raw profiles of a session that ends in error or cancellation are masked like the
// ones of a session that finishes: a download serves them for any final state (RFC-0012 §5 R5, RFC-0009 §4.2).

package gopherscope

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime/pprof"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
)

// TestMaskOnCanceledSession (R5): a session cancelled during its window returns the profiles already taken; none carries the value of a
// sensitive label.
func TestMaskOnCanceledSession(t *testing.T) {
	const secret = "secret-canceled-77"
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		pprof.Do(context.Background(), pprof.Labels("user_id", secret), func(context.Context) {
			for {
				select {
				case <-stop:
					return
				default:
					spin()
				}
			}
		})
	}()
	s, err := New()
	if err != nil {
		t.Fatal(err)
	}
	rc, _ := collector.Named("cpu-high")
	rc.Window = 3 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_, raws, err := s.session(ctx, rc, sessionMeta{trigger: report.TriggerManual, parent: ctx})
	close(stop)
	<-done
	if err == nil {
		t.Fatalf("session: want the cancellation error")
	}
	var checked int
	for _, raw := range raws {
		if raw.Kind == report.KindTrace || len(raw.Data) == 0 {
			continue
		}
		plain := raw.Data
		if zr, err := gzip.NewReader(bytes.NewReader(raw.Data)); err == nil {
			if plain, err = io.ReadAll(zr); err != nil {
				t.Fatal(err)
			}
		}
		checked++
		if bytes.Contains(plain, []byte(secret)) {
			t.Errorf("raw profile %s of a cancelled session carries the value of user_id", raw.Kind)
		}
	}
	if checked == 0 {
		t.Fatal("no raw profile came back from the canceled session; the mask was not checked")
	}
	t.Logf("raw profiles checked: %d", checked)
}

// TestActorNotFromRequest (R1, §8): the actor is what the authorizer names with WithActor, never a header or a context value the client
// sends; an authorizer that names nobody leaves the actor empty, and a name set inside one call does not leak into the next request.
func TestActorNotFromRequest(t *testing.T) {
	var name string
	s, err := New(WithAuthorizer(func(r *http.Request) error {
		if name != "" {
			WithActor(r.Context(), name)
		}
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Actor", "root")
	req.Header.Set("X-Forwarded-User", "root")
	if actor, err := s.authorize(req); err != nil || actor != "" {
		t.Errorf("authorize with forged headers = %q, %v; want an empty actor", actor, err)
	}
	name = "ana"
	if actor, _ := s.authorize(httptest.NewRequest(http.MethodGet, "/", nil)); actor != "ana" {
		t.Errorf("actor = %q, want ana", actor)
	}
	name = ""
	if actor, _ := s.authorize(httptest.NewRequest(http.MethodGet, "/", nil)); actor != "" {
		t.Errorf("actor = %q after a request with no name, want empty (no state kept between requests)", actor)
	}
}

// TestOversizedRawDropped (R9): a raw profile above max_profile_bytes is dropped before it is parsed or stored, so neither the
// analysis nor a download reads it.
func TestOversizedRawDropped(t *testing.T) {
	s, err := New(WithMaxProfileBytes(1))
	if err != nil {
		t.Fatal(err)
	}
	raws := []collector.Raw{{Kind: report.KindHeap, Data: []byte("more than one byte")}}
	s.maskRaws(raws)
	if raws[0].Data != nil || raws[0].Skipped != "profile larger than max_profile_bytes" {
		t.Fatalf("raw = %q, skipped %q; want no data and the size reason", raws[0].Data, raws[0].Skipped)
	}
}
