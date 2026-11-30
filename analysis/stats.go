// File stats.go holds the aggregations of ProfileView: the total of a value and the top functions by flat and cumulative value.

package analysis

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/fsvxavier/gopherscope/report"
)

// ErrUnknownValue means the profile has no value with the name asked for. The error names the request and the values the profile has.
var ErrUnknownValue = errors.New("analysis: valor desconhecido")

// valueIndex returns the position of the value named value in the samples, or an error wrapping ErrUnknownValue (RFC-0003 §3).
func (v *ProfileView) valueIndex(value string) (int, error) {
	i, ok := v.index[value]
	if !ok {
		names := make([]string, len(v.values))
		for j, vt := range v.values {
			names[j] = vt.Name
		}
		return 0, fmt.Errorf("%w %q; disponíveis: %s", ErrUnknownValue, value, strings.Join(names, ", "))
	}
	return i, nil
}

// Total returns the sum of the value named value over all samples, or an error wrapping ErrUnknownValue when the profile has no value with that name.
// Values are located by name, never by position (RFC-0003 §3).
func (v *ProfileView) Total(value string) (int64, error) {
	i, err := v.valueIndex(value)
	if err != nil {
		return 0, err
	}
	var sum int64
	for _, s := range v.samples {
		sum += s.Values[i]
	}
	return sum, nil
}

// TopFlat returns at most n functions with the largest flat value of the value named value: the function that is the leaf
// of each sample. The order is by value descending, then by function name ascending (RFC-0003 §5 R10). Samples whose value is 0
// are skipped, as go tool pprof skips them, so a function that appears only in them is left out; an unknown value name gives an error wrapping ErrUnknownValue.
func (v *ProfileView) TopFlat(value string, n int) ([]report.FuncStat, error) {
	return v.top(value, n, false)
}

// TopCum returns at most n functions with the largest cumulative value of the value named value: the sum of the samples in
// which the function appears anywhere in the stack, counted once per sample, so recursion does not inflate it (RFC-0003 §3).
// The order, the omissions and the error for an unknown value name are those of TopFlat.
func (v *ProfileView) TopCum(value string, n int) ([]report.FuncStat, error) {
	return v.top(value, n, true)
}

// top sums the value per function, flat or cumulative, and returns the first n rows in the order of TopFlat.
func (v *ProfileView) top(value string, n int, cum bool) ([]report.FuncStat, error) {
	i, err := v.valueIndex(value)
	if err != nil {
		return nil, err
	}
	sums := make(map[string]int64)
	origins := make(map[string]report.Origin)
	add := func(f Frame, val int64) {
		sums[f.Function] += val
		origins[f.Function] = f.Origin
	}
	for _, s := range v.samples {
		if len(s.Stack) == 0 || s.Values[i] == 0 {
			continue
		}
		if !cum {
			add(s.Stack[0], s.Values[i])
			continue
		}
		seen := make(map[string]bool, len(s.Stack))
		for _, f := range s.Stack {
			if !seen[f.Function] {
				seen[f.Function] = true
				add(f, s.Values[i])
			}
		}
	}
	rows := make([]report.FuncStat, 0, len(sums))
	for fn, val := range sums {
		rows = append(rows, report.FuncStat{Function: fn, Value: val, Origin: origins[fn]})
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
	return rows, nil
}
