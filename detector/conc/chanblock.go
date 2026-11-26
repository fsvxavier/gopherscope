// File chanblock.go holds the rule conc.channel_block (RFC-0006 §5 R5): the time the goroutines stay parked in a channel send, a receive or
// a select, charged to the line of the operation. The subtype says which side waits, because the fix is on the other side.

package conc

import (
	"context"
	"math"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// thChanRatio is the threshold of R5: seconds of blocking per second of the window, above which a site fires (ADR-0013, default 1,0).
const thChanRatio = "conc.chan_wait_ratio"

// The catalogs of the channel operations, by the leaf of the sample (RFC-0006 §5 R5). A catalog names the exact runtime functions, because
// a SymbolEntry has no prefix on a function name: chansend1 and chansend are the two forms of a send, and so on for a receive.
const (
	catChanSend = "conc.chansend"
	catChanRecv = "conc.chanrecv"
	catSelect   = "conc.selectgo"
)

// Subtypes of conc.channel_block (RFC-0006 §5 R5): the side that waits.
const (
	subSend   = "send"
	subRecv   = "recv"
	subSelect = "select"
)

// channelBlock is the rule conc.channel_block (RFC-0006 §5 R5). It implements detector.Detector.
type channelBlock struct{}

// init declares the threshold of R5 and the catalogs of the channel operations, and registers the rule.
func init() {
	detector.DeclareThreshold(thChanRatio, 1.0, "ratio", detector.Domain{Min: 0, Max: math.Inf(1)})
	detector.DeclareSymbols(catChanSend,
		detector.SymbolEntry{Exact: "runtime.chansend1"},
		detector.SymbolEntry{Exact: "runtime.chansend"},
	)
	detector.DeclareSymbols(catChanRecv,
		detector.SymbolEntry{Exact: "runtime.chanrecv1"},
		detector.SymbolEntry{Exact: "runtime.chanrecv2"},
		detector.SymbolEntry{Exact: "runtime.chanrecv"},
	)
	detector.DeclareSymbols(catSelect, detector.SymbolEntry{Exact: "runtime.selectgo"})
	detector.Register(channelBlock{})
}

// Code returns "conc.channel_block", the problem code of PRJ-04 §3 P-CON-04.
func (channelBlock) Code() string { return "conc.channel_block" }

// Needs lists the block profile, which the rule reads as a delta.
func (channelBlock) Needs() []report.Kind { return []report.Kind{report.KindBlock} }

// Detect applies R5 to the block delta of b. A send fires with confidence medium; a receive and a select fire with confidence low. A
// receive is raised to medium when a send in the same session also fires, because then the receive is the other side of the same stall.
// The severity is medium for a send and low for the others: a receive in a worker loop is the expected wait of an idle pool.
// Example: 15 s of blocked sends at the line of Produce in a window of 10 s is a ratio of 1.5, above 1.0, so it fires as subtype send.
func (channelBlock) Detect(_ context.Context, b *analysis.Bundle, t detector.Thresholds) ([]report.Finding, error) {
	d, span, acc, err := window(b, report.KindBlock, "block delta not available")
	if err != nil {
		return nil, err
	}
	goVersion := b.Meta().GoVersion
	thr := t.Get(thChanRatio)
	sends, err := fireChannel(d, goVersion, catChanSend, subSend, span, thr, report.SeverityMedium, report.ConfidenceMedium, acc)
	if err != nil {
		return nil, err
	}
	recvConf := report.ConfidenceLow
	if len(sends) > 0 {
		recvConf = report.ConfidenceMedium
	}
	out := sends
	for _, x := range []struct {
		cat, subtype string
		conf         report.Confidence
	}{{catChanRecv, subRecv, recvConf}, {catSelect, subSelect, report.ConfidenceLow}} {
		fs, err := fireChannel(d, goVersion, x.cat, x.subtype, span, thr, report.SeverityLow, x.conf, acc)
		if err != nil {
			return nil, err
		}
		out = append(out, fs...)
	}
	return out, nil
}

// fireChannel returns one finding per site of the catalog cat whose blocked time over span is above thr. The site is the user frame of
// the operation, so the finding is on the line of the send, the receive or the select. Over an accumulated window (acc) the severity is
// at most low and the confidence is low (RFC-0006 §6, §10.1). It fails when the block profile has no delay value, so that the
// rule is not evaluated instead of reporting nothing (review B3 of PR #25).
func fireChannel(d *analysis.ProfileView, goVersion, cat, subtype string, span time.Duration, thr float64,
	sev report.Severity, conf report.Confidence, acc bool) ([]report.Finding, error) {
	sites, err := d.ByUserFrame(valueDelay, d.Match(leafNamed(cat, goVersion)))
	if err != nil {
		return nil, err
	}
	if acc {
		sev, conf = capped(sev), report.ConfidenceLow
	}
	var out []report.Finding
	for _, s := range sites {
		ratio := float64(s.Value) / float64(span)
		if ratio <= thr {
			continue
		}
		ratioEv := report.Evidence{Metric: "wait_ratio", Value: ratio, Unit: "ratio", Threshold: thr, WindowNS: int64(span)}
		if acc {
			ratioEv.Note = accumulatedNote
		}
		out = append(out, report.Finding{
			Code:        "conc.channel_block",
			Subtype:     subtype,
			Severity:    sev,
			Confidence:  conf,
			Location:    s.Location,
			Attribution: s.Attribution,
			Profile:     string(report.KindBlock),
			Evidence: []report.Evidence{
				{Metric: valueDelay, Value: float64(s.Value), Unit: "nanoseconds", WindowNS: int64(span)},
				ratioEv,
			},
			Runbook: "conc-channel-block",
		})
	}
	return out, nil
}

// capped returns sev, or low when sev is above it: the severity an accumulated window may give (RFC-0006 §6).
func capped(sev report.Severity) report.Severity {
	if sev.Rank() > report.SeverityLow.Rank() {
		return report.SeverityLow
	}
	return sev
}
