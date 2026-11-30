// File compare.go puts the comparison of two sessions into the page (RFC-0010 §5 R8): Compare marks a report against its
// reference with the tolerance of report.compare_tolerance, and the view of the page shows the marks on the cards, the
// difference in the summary and the resolved problems in their own section. The threshold lives here, not in report,
// because detector imports report.

package html

import (
	"slices"
	"time"

	"github.com/fsvxavier/gopherscope/detector"
	"github.com/fsvxavier/gopherscope/report"
)

// compareToleranceName is the threshold of the relative variation that is still no mark (RFC-0010 §5 R8).
const compareToleranceName = "report.compare_tolerance"

// defaultCompareTolerance is 10%: a variation up to it is no mark, and a variation above it is worse or better (ADR-0013).
const defaultCompareTolerance = 0.10

// init declares the tolerance, so the appendix lists it and a session can change it.
func init() {
	detector.DeclareThreshold(compareToleranceName, defaultCompareTolerance, "ratio", detector.Domain{Min: 0, Max: 1})
}

// Compare marks head against base and returns the marked copy of head with its Diff (RFC-0010 §5 R8). The tolerance is the
// one head carries, or the default. The arguments are not changed; a nil base gives the copy with no mark and a nil Diff.
func Compare(base, head *report.Report) (*report.Report, *report.Diff) {
	tol := defaultCompareTolerance
	if v, ok := head.Thresholds[compareToleranceName]; ok {
		tol = v
	}
	return report.Compare(base, head, tol)
}

// compareView is the part of the page that comes from a comparison: the mark of each card is on the card itself.
type compareView struct {
	Base, Head sessionRef
	Counts     []countRow
	Missing    []string
	Resolved   []resolvedRow
}

// sessionRef identifies a session in the comparison: its ID, its start and its recipe.
type sessionRef struct{ ID, Date, Recipe string }

// resolvedRow is a problem of the base that the head no longer has, in the resolved section.
type resolvedRow struct {
	Code, Title, Function, Where string
	Severity, SevLabel, SevIcon  string
}

// markIcon is drawn next to the mark text, so a mark does not depend on color alone (RFC-0010 R3).
var markIcon = map[report.Mark]string{
	report.MarkNew:      "✚",
	report.MarkWorse:    "▲",
	report.MarkBetter:   "▼",
	report.MarkResolved: "✔",
}

// markLabel is the text of a mark in lang.
func markLabel(lang string, m report.Mark) string {
	return T(lang, "compare."+string(m))
}

// compareData builds the comparison view of the page from the Diff of the marked head and from its base. The cards already
// carry their marks; this view carries the counts, the identification of both sessions and the resolved problems.
func compareData(lang string, base, head *report.Report, d *report.Diff) *compareView {
	v := &compareView{Base: sessionOf(base), Head: sessionOf(head)}
	for _, m := range []report.Mark{report.MarkNew, report.MarkWorse, report.MarkBetter, report.MarkResolved} {
		v.Counts = append(v.Counts, countRow{Severity: string(m), Label: markLabel(lang, m), N: int64(d.Counts[m])})
	}
	for _, k := range d.MissingProfiles {
		v.Missing = append(v.Missing, string(k))
	}
	for _, f := range d.Resolved {
		v.Resolved = append(v.Resolved, resolvedRow{
			Code:     f.Code,
			Title:    f.Title,
			Function: f.Location.Function,
			Where:    where(f.Location.File, f.Location.Line),
			Severity: string(f.Severity),
			SevLabel: T(lang, "severity."+string(f.Severity)),
			SevIcon:  severityIcon[f.Severity],
		})
	}
	return v
}

// sessionOf identifies the session of r by its ID, its start in UTC and its recipe.
func sessionOf(r *report.Report) sessionRef {
	return sessionRef{ID: r.Session.ID, Date: r.Session.StartedAt.UTC().Format(time.RFC3339), Recipe: r.Session.Recipe}
}

// previousValue is the value of the first evidence of f in base, measured for lang, so a card can show it beside the current
// value. It is empty when base has no finding with the same key and metric (RFC-0010 §5 R8).
func previousValue(lang string, base *report.Report, f report.Finding) string {
	if base == nil || len(f.Evidence) == 0 {
		return ""
	}
	for _, b := range base.Findings {
		if report.Key(b) != report.Key(f) {
			continue
		}
		if i := slices.IndexFunc(b.Evidence, func(e report.Evidence) bool { return e.Metric == f.Evidence[0].Metric }); i >= 0 {
			return measured(lang, b.Evidence[i])
		}
	}
	return ""
}
