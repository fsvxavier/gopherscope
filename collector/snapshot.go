// File snapshot.go reads the snapshot profiles (retratos) of the runtime: heap, allocs, goroutine, goroutineleak and threadcreate (RFC-0002 §5 R2, R3).

package collector

import (
	"bytes"
	"runtime"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// snapshot reads one snapshot profile of kind at this instant. A kind that is not a snapshot, or a profile the runtime does not
// have, is returned with Skipped set and no data, so a missing goroutineleak profile (Go 1.26 without its experiment) never panics
// (ADR-0008). The heap profile reflects the last completed collection (PRJ-12 §2 V2; runtime/mprof.go, mProf_PostSweep): without
// forceGC, memory freed since then still counts as in use and an allocation not yet published by a collection is absent. With
// forceGC, runtime.GC runs before a heap read, so the profile reflects the present state (RFC-0002 §5 R2). goroutine also gets the debug=2 dump in Text (RFC-0006 §5 R3).
func snapshot(kind Kind, forceGC bool) Raw {
	r := Raw{Kind: kind, TakenAt: time.Now()}
	switch kind {
	case report.KindHeap, report.KindAllocs, report.KindGoroutine, report.KindGoroutineLeak, report.KindThreadCreate:
	default:
		r.Skipped = "not a snapshot profile"
		return r
	}
	p := lookup(string(kind))
	if p == nil {
		r.Skipped = "profile " + string(kind) + " not available in this runtime"
		return r
	}
	if forceGC && kind == report.KindHeap {
		runtime.GC()
	}
	var buf bytes.Buffer
	if err := write(p, &buf, 0); err != nil {
		r.Skipped = "profile " + string(kind) + ": " + err.Error()
		return r
	}
	r.Data = buf.Bytes()
	if kind == report.KindGoroutine {
		var text bytes.Buffer
		if err := write(p, &text, 2); err != nil {
			r.Data = nil
			r.Skipped = "profile goroutine text: " + err.Error()
			return r
		}
		r.Text = text.Bytes()
	}
	return r
}
