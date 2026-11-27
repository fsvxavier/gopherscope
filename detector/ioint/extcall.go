// File extcall.go holds the io.slow_external_call rule (RFC-0007 §5 R1, ADR-0013) and the symbol catalogs that the three I/O rules share
// (RFC-0007 §3). The rule reads the goroutine dump: a goroutine parked in the poller under an HTTP or database/sql call is waiting for
// a response, not for a connection.

package ioint

import (
	"context"
	"fmt"
	"math"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// Threshold names of io.slow_external_call (RFC-0007 §5 R1). Their defaults are declared in init, next to the rule.
const (
	thExtGoroutines = "io.extcall_min_goroutines"
	thExtMinutes    = "io.extcall_min_minutes"
)

// Catalog names of RFC-0007 §3. Each one lists the functions that the rules match by frame.
const (
	catNetWait    = "netwait"
	catHTTPClient = "httpclient"
	catHTTPPool   = "httppool"
	catSQLPool    = "sqlpool"
	catSQL        = "sql"
	catHTTPResp   = "httpresp"
)

// init declares the thresholds of the rule and the catalogs of the I/O rules, and registers the rule. The catalogs are fixed by the
// Go 1.27 functions of RFC-0007 §3 (PRJ-12 §2 V9); the database/sql driver list is still open (RFC-0007 §10).
func init() {
	detector.DeclareThreshold(thExtGoroutines, 50, "count", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.DeclareThreshold(thExtMinutes, 1, "minutes", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.DeclareSymbols(catNetWait, detector.SymbolEntry{Exact: "internal/poll.runtime_pollWait"})
	detector.DeclareSymbols(catHTTPClient,
		detector.SymbolEntry{Exact: "net/http.(*Transport).roundTrip"},
		detector.SymbolEntry{Exact: "net/http.(*persistConn).roundTrip"},
	)
	detector.DeclareSymbols(catHTTPPool,
		detector.SymbolEntry{Exact: "net/http.(*Transport).getConn"},
		detector.SymbolEntry{Exact: "net/http.(*Transport).queueForIdleConn"},
	)
	detector.DeclareSymbols(catSQLPool, detector.SymbolEntry{Exact: "database/sql.(*DB).conn"})
	detector.DeclareSymbols(catSQL, detector.SymbolEntry{PkgPrefix: "database/sql"})
	detector.DeclareSymbols(catHTTPResp, detector.SymbolEntry{Exact: "net/http.(*persistConn).roundTrip"})
	detector.Register(extCall{})
}

// extCall is the io.slow_external_call rule. It is stateless: the thresholds come with each call.
type extCall struct{}

// Code returns "io.slow_external_call", the problem code of PRJ-04 §3.4 P-IO-01.
func (extCall) Code() string { return "io.slow_external_call" }

// Needs lists the goroutine profile, whose dump the rule reads. The dump gives the minutes of each wait.
func (extCall) Needs() []report.Kind { return []report.Kind{report.KindGoroutine} }

// Detect applies R1 to the goroutine dump of b. A group fires when its stack has the poller or the response wait of persistConn.roundTrip,
// and a frame of httpclient or sql; a server goroutine that only reads the next request has neither, so it never matches (T5), while a handler
// waiting for an outbound call does. It fires when more than
// extcall_min_goroutines goroutines are in the group, or when they have waited at least extcall_min_minutes. The location is the user frame of the call, so the finding points at the
// line of client.Do or of the query. Confidence is medium: the profile shows the wait, not the latency of the dependency (RFC-0007 §2).
// Example: 60 goroutines in the poller under net/http.(*persistConn).roundTrip give a finding on the call, with waiting_goroutines 60
// above 50; 3 goroutines that waited 2 minutes give a finding with the note "no timeout", because a wait of minutes on a call means no
// deadline. A group with no minutes in the header (MaxWaitMinutes 0) is not read as a wait of minutes (RFC-0006 §10.1, BE-F1-010).
func (extCall) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	d, ok := b.Dump()
	if !ok {
		return nil, detector.NotEvaluable("goroutine dump not collected")
	}
	gv := b.Meta().GoVersion
	poller := matcher(catNetWait, gv)
	respWait := matcher(catHTTPResp, gv)
	httpCli := matcher(catHTTPClient, gv)
	sqlCat := matcher(catSQL, gv)
	minGor, minMin := t.Get(thExtGoroutines), t.Get(thExtMinutes)

	growth, paired := siteGrowth(b, gv)
	var out []report.Finding
	for _, g := range d.Groups() {
		s := analysis.StackSample{Stack: g.Stack}
		// A request on a connection waits for its response in the select of persistConn.roundTrip, while the poller is in the read
		// loop of the connection, another goroutine (RFC-0007 §10.1, 2026-11-26). Either wait counts.
		if !poller(s) && !respWait(s) {
			continue
		}
		subtype := ""
		switch {
		case httpCli(s):
			subtype = "http"
		case sqlCat(s):
			subtype = "database"
		default:
			continue
		}
		byCount := float64(g.Count) > minGor
		byMinutes := g.MaxWaitMinutes > 0 && float64(g.MaxWaitMinutes) >= minMin
		if !byCount && !byMinutes {
			continue
		}
		// The poller and the call are stdlib frames, so the stack always has a site (siteOf is ok).
		loc, att, _ := siteOf(g.Stack)
		// With a pair, a count alone fires only when its site grew; a site missing from the delta grew by 0 (RFC-0007 §5 R1).
		n := growth[loc]
		if paired && byCount && !byMinutes && n <= 0 {
			continue
		}
		ev := []report.Evidence{}
		if byCount {
			ev = append(ev, report.Evidence{Metric: "waiting_goroutines", Value: float64(g.Count), Unit: "count", Threshold: minGor,
				Note: destinationNote(subtype)})
		}
		if paired {
			ev = append(ev, growthEvidence(n))
		}
		if byMinutes {
			ev = append(ev, report.Evidence{Metric: "wait_minutes", Value: float64(g.MaxWaitMinutes), Unit: "count", Threshold: minMin,
				Note: fmt.Sprintf("waiting for %d minutes with no timeout: the call has no deadline", g.MaxWaitMinutes)})
		}
		// Low for a count with no pair and no minutes: 60 goroutines in flight are not yet a slow call (RFC-0007 §5 R1).
		conf := report.ConfidenceLow
		if paired || byMinutes {
			conf = report.ConfidenceMedium
		}
		out = append(out, report.Finding{
			Code:        "io.slow_external_call",
			Subtype:     subtype,
			Severity:    report.SeverityMedium,
			Confidence:  conf,
			Location:    loc,
			Attribution: att,
			Profile:     string(report.KindGoroutine),
			Evidence:    ev,
			Runbook:     "io-slow-external-call",
		})
	}
	return out, nil
}

// siteGrowth returns, by location, how many goroutines of the R1 waits the two portraits of the goroutine profile gained: the delta of
// b, summed over the samples of each site. The bool is true only when a pair with a goroutine value measures it; a single portrait does
// not say growth (PRJ-04 §6), and then the map is nil.
func siteGrowth(b *analysis.Bundle, goVersion string) (map[report.Location]int64, bool) {
	v, ok := b.Delta(report.KindGoroutine)
	if !ok {
		return nil, false
	}
	poller := matcher(catNetWait, goVersion)
	respWait := matcher(catHTTPResp, goVersion)
	httpCli := matcher(catHTTPClient, goVersion)
	sqlCat := matcher(catSQL, goVersion)
	sites, err := v.ByUserFrame("goroutine", v.Match(func(s analysis.StackSample) bool {
		return (poller(s) || respWait(s)) && (httpCli(s) || sqlCat(s))
	}))
	if err != nil { // the profile has no goroutine value: no growth to say
		return nil, false
	}
	out := make(map[report.Location]int64, len(sites))
	for _, st := range sites {
		out[st.Location] += st.Value
	}
	return out, true
}

// growthEvidence says how many goroutines the group gained between the portraits. A group that lost goroutines did not grow.
func growthEvidence(n int64) report.Evidence {
	note := "did not grow between the two portraits"
	if n > 0 {
		note = "grew between the two portraits"
	}
	return report.Evidence{Metric: "growth", Value: float64(n), Unit: "count", Note: note}
}

// destinationNote says where the wait goes, in the words of the evidence: the HTTP call or the database.
func destinationNote(subtype string) string {
	if subtype == "http" {
		return "destination: HTTP (response wait)"
	}
	return "destination: database (response wait)"
}

// matcher returns the matcher of the catalog name for goVersion (RFC-0007 §3; the bounds of RFC-0003 §5 R6 apply).
func matcher(name, goVersion string) analysis.Matcher {
	return detector.Symbols(name).Matcher(goVersion)
}

// siteOf returns the place of a stack that the person should open: its first user frame, or the nearest frame that is not runtime
// (StackSample.Site, ADR-0005), and false when every frame is runtime.
func siteOf(stack []analysis.Frame) (report.Location, report.Attribution, bool) {
	idx := -1
	for i, f := range stack {
		if f.Origin == report.OriginUser {
			idx = i
			break
		}
	}
	loc, att, ok := analysis.StackSample{Stack: stack, UserFrame: idx}.Site()
	return loc, att, ok
}
