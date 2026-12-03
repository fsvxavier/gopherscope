//go:build integration

// File idle_integration_test.go is T5 of RFC-0007 §9 (PRJ-08 §3, third layer): an HTTP server with 50 keep-alive connections that wait for
// the next request gives no io.* finding. Its goroutines are server goroutines in IO wait, which R1 does not count (RFC-0007 §5 R1).

package iolive

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime/pprof"
	"sync"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// connections is the number of keep-alive connections that stay open and idle, above io.extcall_min_goroutines.
const connections = 50

// TestIdleServerLive is T5: 50 idle keep-alive connections of an httptest server give no io.* finding, on a goroutine profile and dump
// read as a collection reads them.
func TestIdleServerLive(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }))
	defer srv.Close()
	client := srv.Client()
	client.Transport = &http.Transport{MaxIdleConnsPerHost: connections}
	var wg sync.WaitGroup
	for i := 0; i < connections; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := client.Get(srv.URL)
			if err == nil {
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
			}
		}()
	}
	wg.Wait()
	time.Sleep(200 * time.Millisecond)

	var pb, text bytes.Buffer
	prof := pprof.Lookup("goroutine")
	if err := prof.WriteTo(&pb, 0); err != nil {
		t.Fatalf("goroutine profile: %v", err)
	}
	if err := prof.WriteTo(&text, 2); err != nil {
		t.Fatalf("goroutine dump: %v", err)
	}
	in := analysis.Input{Kind: report.KindGoroutine, Name: "goroutine", Data: pb.Bytes(), Text: text.Bytes(), TakenAt: time.Now()}
	b := Bundle(t, []analysis.Input{in})
	for _, d := range detector.Default() {
		if !ioCodes[d.Code()] {
			continue
		}
		fs, err := d.Detect(context.Background(), b, detector.DefaultThresholds())
		if errors.Is(err, detector.ErrNotEvaluable) {
			continue // io.n_plus_one reads the CPU profile, which this test does not take
		}
		if err != nil {
			t.Fatalf("%s: Detect: %v", d.Code(), err)
		}
		if len(fs) != 0 {
			t.Errorf("%s on an idle server: %+v, want none", d.Code(), fs)
		}
	}
}
