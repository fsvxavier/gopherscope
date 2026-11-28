// File profile.go encodes synthetic samples as the bytes of one pprof profile, so a test can load them with analysis.Load
// the way a real capture is loaded (RFC-0003 §5 R1).

package analysistest

import (
	"bytes"
	"fmt"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
	"github.com/google/pprof/profile"
)

// Frame is one function of a synthetic stack: its name, the file that holds it and its line.
type Frame struct {
	Function string
	File     string
	Line     int64
}

// Sample is one synthetic sample: its stack with the leaf first, and its value.
type Sample struct {
	Stack  []Frame
	Value  int64
	Labels map[string][]string // pprof labels of the sample; nil for none (RFC-0014 §5 R10)
}

// CPU returns the Input of a synthetic cpu profile named name, with the single value cpu in nanoseconds.
// Example: CPU("svc", Sample{Stack: []Frame{{Function: "main.spin", Line: 10}}, Value: 2e9}) is a profile whose
// main.spin has 2 s of CPU at line 10.
func CPU(name string, samples ...Sample) analysis.Input {
	return Profile(name, report.KindCPU, "cpu", "nanoseconds", samples...)
}

// Profile returns the Input of a synthetic profile of kind kind, whose value named valueType is in unit. It
// panics when the profile cannot be encoded, because a fixture that does not encode is a bug of the test.
func Profile(name string, kind report.Kind, valueType, unit string, samples ...Sample) analysis.Input {
	// Like a Go CPU or heap profile, every sample carries two values: the count of samples, first, and the value asked for.
	p := &profile.Profile{
		SampleType: []*profile.ValueType{{Type: "samples", Unit: "count"}, {Type: valueType, Unit: unit}},
		PeriodType: &profile.ValueType{Type: valueType, Unit: unit},
		Period:     1,
	}
	locs := map[Frame]*profile.Location{}
	for _, s := range samples {
		ps := &profile.Sample{Value: []int64{1, s.Value}, Label: s.Labels}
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
