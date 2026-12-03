// File top.go builds the profile sections of RFC-0010 §3 (section 4): for each profile, the first functions by their own
// value and by their cumulative value, each with its share of the total and its origin, as go tool pprof -top and
// -top -cum show them (R5). The numbers are the measured values, formatted in the language of the page (RFC-0015 §5 R3).

package html

import (
	"github.com/fsvxavier/gopherscope/report"
)

// topRowsN is how many functions each top table lists (RFC-0010 §5 R5, DER-02 §4).
const topRowsN = 20

// cutRows is how many rows of each top table a reduced page keeps (RFC-0010 §5 R9).
const cutRows = 5

// TopRow is one row of a top table: the function, its origin (user, dependency, stdlib or runtime), its measured value and
// its share of the total of the default sample type, both already formatted.
type TopRow struct {
	Function string
	Origin   string
	Value    string
	Share    string
}

// profileView is one profile section of the page: its kind, the unit and the total of the default sample type, whether the
// profile is a delta (RFC-0010 §4), its two top tables, and its flame graph (RFC-0010 §5 R4), nil when the profile has none.
type profileView struct {
	Kind, Unit, Total string
	Delta             bool
	Flat, Cum         []TopRow
	Flame             *flameData
}

// defaultSample returns the sample type that analysis ranks by, which is the last one of ps (analysis/profiles.go), and
// its total. It reports false when the profile has no sample type.
func defaultSample(ps report.ProfileSummary) (report.SampleType, int64, bool) {
	if len(ps.SampleTypes) == 0 {
		return report.SampleType{}, 0, false
	}
	def := ps.SampleTypes[len(ps.SampleTypes)-1]
	// The analysis keys Totals by name; a key of name and unit, as the SampleType doc says, is read too.
	total, ok := ps.Totals[def.Name]
	if !ok {
		total = ps.Totals[def.Name+"/"+def.Unit]
	}
	return def, total, true
}

// topRows returns the flat and the cumulative table of ps in lang, with the values of the default sample type. A profile with
// no sample type has no rows.
func topRows(lang string, ps report.ProfileSummary) (flat, cum []TopRow) {
	def, total, ok := defaultSample(ps)
	if !ok {
		return nil, nil
	}
	return tableRows(lang, def.Unit, total, ps.TopFlat), tableRows(lang, def.Unit, total, ps.TopCum)
}

// tableRows formats the rows of one top table. The share is the value over the total, as the ratio report.FormatPercent takes;
// a total of zero gives a share of zero, so an empty profile does not divide by zero.
func tableRows(lang, unit string, total int64, rows []report.FuncStat) []TopRow {
	rows = rows[:min(len(rows), topRowsN)]
	out := make([]TopRow, 0, len(rows))
	for _, r := range rows {
		var share float64
		if total > 0 {
			share = float64(r.Value) / float64(total)
		}
		out = append(out, TopRow{
			Function: r.Function,
			Origin:   string(r.Origin),
			Value:    measured(lang, report.Evidence{Value: float64(r.Value), Unit: unit}),
			Share:    report.FormatPercent(lang, share),
		})
	}
	return out
}

// profileViews builds the profile sections of ps in lang, in the order of ps. With cut, each table keeps cutRows rows, which is
// how a reduced page is made (RFC-0010 §5 R9).
func profileViews(lang string, ps []report.ProfileSummary, cut bool) []profileView {
	var out []profileView
	for _, p := range ps {
		flat, cum := topRows(lang, p)
		if cut {
			flat, cum = limitRows(flat), limitRows(cum)
		}
		v := profileView{Kind: string(p.Kind), Delta: p.IsDelta, Flat: flat, Cum: cum}
		if def, total, ok := defaultSample(p); ok {
			v.Unit = def.Unit
			v.Total = measured(lang, report.Evidence{Value: float64(total), Unit: def.Unit})
		}
		out = append(out, v)
	}
	return out
}

// limitRows keeps the first cutRows rows of a table.
func limitRows(rows []TopRow) []TopRow {
	if len(rows) > cutRows {
		return rows[:cutRows]
	}
	return rows
}
