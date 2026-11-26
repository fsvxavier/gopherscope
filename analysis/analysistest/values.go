// File values.go encodes synthetic samples with several values, as the mutex and block profiles of Go do (contentions and delay), so
// that a test can load them with analysis.Load the way a real capture is loaded (RFC-0003 §5 R1; RFC-0006 §5 R4, R5).

package analysistest

import (
	"bytes"
	"fmt"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/google/pprof/profile"
)

// ValueType names one value of a synthetic profile and its unit, such as contentions in count or delay in nanoseconds.
type ValueType struct {
	Name string
	Unit string
}

// Values is one synthetic sample with a value for each ValueType of the profile, in the same order.
type Values struct {
	Stack  []Frame
	Values []int64
}

// Multi returns the Input of a synthetic profile of kind kind whose values are types, in order. Each sample carries the values it
// names, so a mutex profile can give contentions and delay together. It panics when a sample does not have one value per type, or
// when the profile cannot be encoded, because a fixture that does not encode is a bug of the test.
// Example: Multi("mutex", report.KindMutex, []ValueType{{"contentions", "count"}, {"delay", "nanoseconds"}},
// Values{Stack: stack, Values: []int64{400, 8e9}}) is a profile with 400 contentions and 8 s of delay on stack.
func Multi(name string, kind report.Kind, types []ValueType, samples ...Values) analysis.Input {
	p := &profile.Profile{Period: 1}
	for _, vt := range types {
		p.SampleType = append(p.SampleType, &profile.ValueType{Type: vt.Name, Unit: vt.Unit})
	}
	if len(types) > 0 {
		p.PeriodType = p.SampleType[len(p.SampleType)-1]
	}
	locs := map[Frame]*profile.Location{}
	for _, s := range samples {
		if len(s.Values) != len(types) {
			panic(fmt.Sprintf("analysistest: %s has a sample with %d values for %d types", name, len(s.Values), len(types)))
		}
		ps := &profile.Sample{Value: append([]int64(nil), s.Values...)}
		for _, f := range s.Stack {
			loc, ok := locs[f]
			if !ok {
				fn := &profile.Function{ID: uint64(len(p.Function) + 1), Name: f.Function, Filename: f.File}
				p.Function = append(p.Function, fn)
				loc = &profile.Location{ID: uint64(len(p.Location) + 1), Line: []profile.Line{{Function: fn, Line: f.Line}}}
				p.Location = append(p.Location, loc)
				locs[f] = loc
			}
			ps.Location = append(ps.Location, loc)
		}
		p.Sample = append(p.Sample, ps)
	}
	var buf bytes.Buffer
	if err := p.Write(&buf); err != nil {
		panic(fmt.Sprintf("analysistest: encode %s: %v", name, err))
	}
	return analysis.Input{Kind: kind, Name: name, Data: buf.Bytes()}
}
