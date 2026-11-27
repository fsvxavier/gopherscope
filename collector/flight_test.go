// File flight_test.go tests the flight recorder of the collector: one recorder per process, snapshots of its window, and its shutdown
// (RFC-0008 §3, §5 R6, §9 T6; ADR-0006).

package collector

import (
	"bytes"
	"context"
	"errors"
	"runtime"
	"runtime/trace"
	"sync"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/fsvxavier/gopherscope/tracex"
)

// startFlight starts a flight recorder for the test and closes it when the test ends.
func startFlight(t *testing.T) *Flight {
	t.Helper()
	f, err := NewFlight(trace.FlightRecorderConfig{MinAge: 2 * time.Second})
	if err != nil {
		t.Fatalf("NewFlight: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// load runs goroutines that allocate and hand values over a channel for d, so the trace has events to keep. It waits for them to end.
func load(t *testing.T, d time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ch := make(chan []byte)
			go func() {
				for {
					select {
					case ch <- make([]byte, 1024):
					case <-ctx.Done():
						return
					}
				}
			}()
			for {
				select {
				case <-ch:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	wg.Wait()
}

// TestFlight checks that a flight recorder records while enabled, that its snapshot reads as a trace, and that Close stops it and can be
// repeated (RFC-0008 §9 T6).
func TestFlight(t *testing.T) {
	f, err := NewFlight(trace.FlightRecorderConfig{MinAge: 2 * time.Second})
	if err != nil {
		t.Fatalf("NewFlight: %v", err)
	}
	if !f.fr.Enabled() {
		t.Fatal("flight recorder not enabled after NewFlight")
	}
	load(t, time.Second)
	r := f.Snapshot()
	if r.Kind != report.KindTrace || r.Skipped != "" || len(r.Data) == 0 {
		t.Fatalf("Snapshot = kind %q skipped %q with %d bytes, want trace data", r.Kind, r.Skipped, len(r.Data))
	}
	if _, err := tracex.Summarize(context.Background(), bytes.NewReader(r.Data)); err != nil {
		t.Fatalf("tracex.Summarize: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if f.fr.Enabled() {
		t.Fatal("flight recorder still enabled after Close")
	}
	if err := f.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if r := f.Snapshot(); r.Skipped == "" {
		t.Error("Snapshot after Close is not skipped")
	}
	if currentFlight() != nil {
		t.Error("the package still holds the closed recorder")
	}
}

// TestSecondFlightFails checks that a second recorder in the process fails with ErrFlightActive, and that the first one keeps running
// (RFC-0008 §5 R6, §9 T6).
func TestSecondFlightFails(t *testing.T) {
	first := startFlight(t)
	_, err := NewFlight(trace.FlightRecorderConfig{})
	if !errors.Is(err, ErrFlightActive) {
		t.Fatalf("second NewFlight: err = %v, want ErrFlightActive", err)
	}
	if !first.fr.Enabled() {
		t.Error("the first recorder stopped after the second failed")
	}
}

// TestFlightSkipsWithoutStart checks that a recorder the runtime refuses (here, one already started by the application) fails
// NewFlight with ErrFlightActive and leaves the package without a recorder (RFC-0008 §5 R6).
func TestFlightSkipsWithoutStart(t *testing.T) {
	outside := trace.NewFlightRecorder(trace.FlightRecorderConfig{})
	if err := outside.Start(); err != nil {
		t.Fatalf("outside Start: %v", err)
	}
	defer outside.Stop()
	_, err := NewFlight(trace.FlightRecorderConfig{})
	if !errors.Is(err, ErrFlightActive) {
		t.Fatalf("NewFlight with a runtime recorder running: err = %v, want ErrFlightActive", err)
	}
	if currentFlight() != nil {
		t.Fatal("a failed NewFlight left a recorder in the package")
	}
}
