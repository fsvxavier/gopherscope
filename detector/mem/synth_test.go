// File synth_test.go builds heap profiles by hand for the synthetic cases of mem.leak (PRJ-08 §3, first layer). It writes the
// pprof wire format directly, because ADR-0003 keeps github.com/google/pprof/profile inside the analysis package.

package mem

import (
	"encoding/binary"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
)

// testMainModule is the main module of the synthetic programs, so that their frames are user frames (ADR-0005).
const testMainModule = "example.com/app"

// frame is one function of a synthetic stack, with the file and line that pprof gives it.
type frame struct {
	fn   string
	file string
	line int64
}

// sample is one synthetic heap sample: its stack, leaf first, and its inuse_space in bytes. When values is set, it gives the
// four heap values in the order of heapTypes instead, so that the allocation rules can read alloc_objects and alloc_space too.
type sample struct {
	stack  []frame
	inuse  int64
	values []int64
}

// userFrame returns the user frame of the Put method of the cache package at line.
func userFrame(line int64) frame {
	return frame{fn: "example.com/app/cache.(*Store).Put", file: "/src/example.com/app/cache/store.go", line: line}
}

// mallocFrames are the runtime frames of an allocation, leaf first, as a heap profile records them.
var mallocFrames = []frame{
	{fn: "runtime.mallocgc", file: "/usr/local/go/src/runtime/malloc.go", line: 1},
	{fn: "runtime.makeslice", file: "/usr/local/go/src/runtime/slice.go", line: 1},
}

// retained returns a sample that keeps inuse bytes at the user line, allocated through mallocFrames.
func retained(line int64, inuse int64) sample {
	return sample{stack: append(append([]frame(nil), mallocFrames...), userFrame(line)), inuse: inuse}
}

// pb is a protobuf message being encoded: the fields of the pprof Profile message.
type pb []byte

// int appends the varint field of v.
func (b *pb) int(field int, v int64) {
	*b = binary.AppendUvarint(*b, uint64(field<<3))
	*b = binary.AppendUvarint(*b, uint64(v))
}

// msg appends the length-delimited field of m.
func (b *pb) msg(field int, m []byte) {
	*b = binary.AppendUvarint(*b, uint64(field<<3|2))
	*b = binary.AppendUvarint(*b, uint64(len(m)))
	*b = append(*b, m...)
}

// heapTypes are the sample types of a Go heap profile, in the order the runtime writes them.
var heapTypes = [][2]string{{"alloc_objects", "count"}, {"alloc_space", "bytes"}, {"inuse_objects", "count"}, {"inuse_space", "bytes"}}

// heapProfile encodes samples as an uncompressed heap profile with the sample types of the Go runtime.
func heapProfile(samples []sample) []byte { return profileOf(heapTypes, samples) }

// profileOf encodes samples with the sample types given. The inuse value of each sample goes to the last type, and the others
// are zero. Each distinct function and line gets one location.
func profileOf(types [][2]string, samples []sample) []byte {
	strs := []string{""}
	strIdx := map[string]int64{"": 0}
	str := func(s string) int64 {
		if i, ok := strIdx[s]; ok {
			return i
		}
		strs = append(strs, s)
		strIdx[s] = int64(len(strs) - 1)
		return strIdx[s]
	}
	type loc struct {
		id uint64
		fr frame
	}
	locIdx := map[frame]loc{}
	var locs []loc
	var fns []frame
	fnIdx := map[string]uint64{}

	var p pb
	for _, vt := range types {
		var m pb
		m.int(1, str(vt[0]))
		m.int(2, str(vt[1]))
		p.msg(1, m)
	}
	for _, s := range samples {
		var m pb
		for _, fr := range s.stack {
			l, ok := locIdx[fr]
			if !ok {
				l = loc{id: uint64(len(locs) + 1), fr: fr}
				locs = append(locs, l)
				locIdx[fr] = l
				if _, seen := fnIdx[fr.fn]; !seen {
					fns = append(fns, fr)
					fnIdx[fr.fn] = uint64(len(fns))
				}
			}
			m.int(1, int64(l.id))
		}
		for i := range types {
			v := int64(0)
			if i == len(types)-1 {
				v = s.inuse
			}
			if s.values != nil {
				v = s.values[i]
			}
			m.int(2, v)
		}
		p.msg(2, m)
	}
	for _, l := range locs {
		var m, ln pb
		m.int(1, int64(l.id))
		ln.int(1, int64(fnIdx[l.fr.fn]))
		ln.int(2, l.fr.line)
		m.msg(4, ln)
		p.msg(4, m)
	}
	for i, fr := range fns {
		var m pb
		m.int(1, int64(i+1))
		m.int(2, str(fr.fn))
		m.int(4, str(fr.file))
		p.msg(5, m)
	}
	for _, s := range strs {
		p.msg(6, []byte(s))
	}
	return p
}

// synthTime is the instant of the first portrait of every synthetic bundle.
var synthTime = time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)

// bundleOf loads a heap bundle from the portraits first and second, taken span apart. A nil first leaves the bundle with one
// portrait, which is the case of PRJ-04 §6 rule 2. The uptime is set past warm-up, so the regime mark stays off.
func bundleOf(t interface{ Fatalf(string, ...any) }, first, second []sample, span time.Duration) *analysis.Bundle {
	return bundleUptime(t, first, second, span, time.Hour)
}

// bundleUptime is bundleOf for a process that has run for uptime: below the warm-up limit (60 s by default) the bundle is in
// warm-up, and its detectors lower their confidence (RFC-0003 R11).
func bundleUptime(t interface{ Fatalf(string, ...any) }, first, second []sample, span, uptime time.Duration) *analysis.Bundle {
	var in []analysis.Input
	if first != nil {
		in = append(in, analysis.Input{Kind: report.KindHeap, Name: "first", Data: heapProfile(first), TakenAt: synthTime})
	}
	in = append(in, analysis.Input{Kind: report.KindHeap, Name: "second", Data: heapProfile(second), TakenAt: synthTime.Add(span)})
	b, err := analysis.Load(in, analysis.Meta{Uptime: uptime}, analysis.Options{MainModule: testMainModule})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return b
}

// cpuTypes are the sample types of a Go CPU profile, in the order the runtime writes them.
var cpuTypes = [][2]string{{"samples", "count"}, {"cpu", "nanoseconds"}}

// cpuProfile encodes samples as an uncompressed CPU profile: the value of each sample is its count of samples, and cpu is zero.
func cpuProfile(samples []sample) []byte { return profileOf(cpuTypes, samples) }

// cpuAt returns a CPU profile sample of n samples whose stack is callee above the site frame: the callee is the helper that the
// allocation of the site called (RFC-0005 §10.1, 2026-11-26).
func cpuAt(callee, site frame, n int64) sample {
	return sample{stack: []frame{callee, site}, values: []int64{n, 0}}
}

// bundleKinds loads a single heap portrait of heap and, when cpu is not nil, a CPU profile of one second with the samples cpu. It is the
// bundle the allocation rules read: the heap gives the volume and the site, the CPU profile the kind of allocation.
func bundleKinds(t interface{ Fatalf(string, ...any) }, heap []sample, cpu []sample) *analysis.Bundle {
	in := []analysis.Input{{Kind: report.KindHeap, Name: "heap", Data: heapProfile(heap), TakenAt: synthTime}}
	if cpu != nil {
		in = append(in, analysis.Input{Kind: report.KindCPU, Name: "cpu", Data: cpuProfile(cpu), TakenAt: synthTime, Duration: time.Second})
	}
	b, err := analysis.Load(in, analysis.Meta{Uptime: time.Hour}, analysis.Options{MainModule: testMainModule})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return b
}
