// File flight.go holds the flight recorder of the collector: at most one per process, started by NewFlight and kept until its Close
// (RFC-0008 §3, §5 R6; ADR-0006).

package collector

import (
	"bytes"
	"errors"
	"fmt"
	"runtime/trace"
	"sync"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// ErrFlightActive is returned by NewFlight when the process already has a flight recorder, the application's or one of this package
// (RFC-0008 §5 R6). The runtime error is wrapped with it.
var ErrFlightActive = errors.New("gopherscope: flight recorder already active in this process")

// flightMu guards activeFlight, the one recorder this package holds, nil when there is none.
var (
	flightMu     sync.Mutex
	activeFlight *Flight
)

// Flight is a flight recorder started by NewFlight. Its window holds the most recent trace of the process; Snapshot reads it and Close
// stops it.
type Flight struct {
	fr     *trace.FlightRecorder
	closed bool // guarded by flightMu
}

// NewFlight starts a flight recorder with cfg. It fails with ErrFlightActive, wrapping the runtime's error, when the process already has
// a flight recorder: the runtime allows one, and so does this package.
func NewFlight(cfg trace.FlightRecorderConfig) (*Flight, error) {
	flightMu.Lock()
	defer flightMu.Unlock()
	if activeFlight != nil {
		return nil, ErrFlightActive
	}
	fr := trace.NewFlightRecorder(cfg)
	if err := fr.Start(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFlightActive, err)
	}
	f := &Flight{fr: fr}
	activeFlight = f
	return f, nil
}

// Snapshot returns the window of the recorder as a trace Raw without a duration. A recorder that is closed, or that cannot write, gives
// a Raw Skipped with the reason (RFC-0008 §5 R6).
func (f *Flight) Snapshot() Raw {
	r := Raw{Kind: report.KindTrace, TakenAt: time.Now()}
	var buf bytes.Buffer
	if _, err := f.fr.WriteTo(&buf); err != nil {
		r.Skipped = "flight recorder: " + err.Error()
		return r
	}
	r.Data = buf.Bytes()
	return r
}

// Close stops the recorder and frees the process slot. It waits for a snapshot in progress to finish, and calling it again does nothing.
func (f *Flight) Close() error {
	flightMu.Lock()
	defer flightMu.Unlock()
	if f.closed {
		return nil
	}
	f.fr.Stop()
	f.closed = true
	if activeFlight == f {
		activeFlight = nil
	}
	return nil
}

// currentFlight returns the recorder this package holds, or nil when there is none.
func currentFlight() *Flight {
	flightMu.Lock()
	defer flightMu.Unlock()
	return activeFlight
}
