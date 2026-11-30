// File analysis_large_benchmark_test.go measures analysis.Load on a pprof profile of 1 MB or more (PRJ-09 §2, BE-F4-008). No recorded
// .pprof fixture reaches that size, so the profile is built in memory with the profile package and encoded as a recorded one would be.
// It is synthetic: it measures the parser at the megabyte scale, not the shape of a real program.

package analysis_test

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/google/pprof/profile"

	"github.com/fsvxavier/gopherscope/report"
)

// syntheticCPU encodes a cpu profile of n samples over 2000 functions, each sample a stack of 12 frames, and fails the benchmark when the
// encoding is under 1 MB, so that the size reported by SetBytes is the one the name says.
func syntheticCPU(b *testing.B, n int) []byte {
	b.Helper()
	const funcs = 2000
	const depth = 12
	p := &profile.Profile{
		SampleType:    []*profile.ValueType{{Type: "samples", Unit: "count"}, {Type: "cpu", Unit: "nanoseconds"}},
		PeriodType:    &profile.ValueType{Type: "cpu", Unit: "nanoseconds"},
		Period:        10_000_000,
		DurationNanos: int64(30 * time.Second),
	}
	locs := make([]*profile.Location, funcs)
	for k := range funcs {
		f := &profile.Function{ID: uint64(k + 1), Name: fmt.Sprintf("example.com/app/pkg%d.Work%d", k%37, k),
			Filename: fmt.Sprintf("/src/app/pkg%d/work%d.go", k%37, k), StartLine: 1}
		p.Function = append(p.Function, f)
		locs[k] = &profile.Location{ID: uint64(k + 1), Line: []profile.Line{{Function: f, Line: int64(10 + k%90)}}}
		p.Location = append(p.Location, locs[k])
	}
	for i := range n {
		s := &profile.Sample{Value: []int64{1, 10_000_000}}
		for j := range depth {
			s.Location = append(s.Location, locs[(i*7+j*13+(i>>3)*j)%funcs])
		}
		p.Sample = append(p.Sample, s)
	}
	if err := p.CheckValid(); err != nil {
		b.Fatal(err)
	}
	var buf bytes.Buffer
	if err := p.Write(&buf); err != nil {
		b.Fatal(err)
	}
	b.Logf("synthetic profile: %d bytes", buf.Len())
	if buf.Len() < 1<<20 {
		b.Fatalf("synthetic profile of %d bytes, under 1 MB", buf.Len())
	}
	return buf.Bytes()
}

// BenchmarkLoadSyntheticMegabyte analyzes a synthetic cpu profile of 1 MB or more, with the same loop as BenchmarkLoadCPU.
func BenchmarkLoadSyntheticMegabyte(b *testing.B) {
	benchLoadData(b, report.KindCPU, syntheticCPU(b, 60_000))
}
