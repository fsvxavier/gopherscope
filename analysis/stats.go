// File stats.go holds the aggregations of ProfileView: the total of a value and the top functions by flat and cumulative value.

package analysis

import (
	"cmp"
	"slices"
	"strings"

	"github.com/fsvxavier/gopherscope/report"
)

// Total returns the sum of the value named value over all samples, or 0 when the profile has no value with that name.
// Values are located by name, never by position (RFC-0003 §3).
func (v *ProfileView) Total(value string) int64 {
	i, ok := v.index[value]
	if !ok {
		return 0
	}
	var sum int64
	for _, s := range v.samples {
		sum += s.Values[i]
	}
	return sum
}

// TopFlat returns at most n functions with the largest flat value of the value named value: the function that is the leaf
// of each sample. The order is by value descending, then by function name ascending (RFC-0003 §5 R10). Samples whose value is 0
// are skipped, as go tool pprof skips them, so a function that appears only in them is left out; an unknown value name gives nil.
func (v *ProfileView) TopFlat(value string, n int) []report.FuncStat {
	return v.top(value, n, false)
}

// TopCum returns at most n functions with the largest cumulative value of the value named value: the sum of the samples in
// which the function appears anywhere in the stack, counted once per sample, so recursion does not inflate it (RFC-0003 §3).
// The order and the omissions are those of TopFlat.
func (v *ProfileView) TopCum(value string, n int) []report.FuncStat {
	return v.top(value, n, true)
}

// top sums the value per function, flat or cumulative, and returns the first n rows in the order of TopFlat.
func (v *ProfileView) top(value string, n int, cum bool) []report.FuncStat {
	i, ok := v.index[value]
	if !ok {
		return nil
	}
	sums := make(map[string]int64)
	for _, s := range v.samples {
		if len(s.Stack) == 0 || s.Values[i] == 0 {
			continue
		}
		if !cum {
			sums[s.Stack[0].Function] += s.Values[i]
			continue
		}
		seen := make(map[string]bool, len(s.Stack))
		for _, f := range s.Stack {
			if !seen[f.Function] {
				seen[f.Function] = true
				sums[f.Function] += s.Values[i]
			}
		}
	}
	rows := make([]report.FuncStat, 0, len(sums))
	for fn, val := range sums {
		rows = append(rows, report.FuncStat{Function: fn, Value: val})
	}
	slices.SortFunc(rows, func(a, b report.FuncStat) int {
		return cmp.Or(cmp.Compare(b.Value, a.Value), strings.Compare(a.Function, b.Function))
	})
	if n < 0 {
		n = 0
	}
	if n < len(rows) {
		rows = rows[:n]
	}
	return rows
}
