// File view.go holds ProfileView, the normalized profile that the detectors query: its value types, its stacks and the matching of stacks.

package analysis

import (
	"time"

	"github.com/fsvxavier/gopherscope/report"
	"github.com/google/pprof/profile"
)

// ValueType is the name and unit of one value of a profile, such as cpu in nanoseconds or inuse_space in bytes.
type ValueType struct {
	Name string
	Unit string
}

// Frame is one function of a stack, with the file and line that pprof gives it. An inlined function is its own Frame.
// Origin is set by attribute (RFC-0003 §5 R2); Inlined is true for every Line of a Location except the last (R4).
type Frame struct {
	Function string
	File     string
	Line     int64
	Origin   report.Origin
	Inlined  bool
}

// StackSample is one sample: its stack with the leaf first, one value per ValueType of the view, its labels and the index of
// its user frame. UserFrame stays -1 until the attribution of RFC-0003 §5 R3 (BE-F0-005) sets it.
type StackSample struct {
	Stack     []Frame
	Values    []int64
	Labels    map[string][]string
	UserFrame int
}

// Matcher reports whether a sample belongs to a selection; it is used by ProfileView.Match.
type Matcher func(s StackSample) bool

// ByFunction returns a Matcher for the samples whose stack contains a frame of the function name exactly, in any position.
func ByFunction(name string) Matcher {
	return func(s StackSample) bool {
		for _, f := range s.Stack {
			if f.Function == name {
				return true
			}
		}
		return false
	}
}

// ProfileView is one profile normalized for the detectors: its kind, its value types and its samples in the order of the profile.
// It never exposes profile.Profile, so detectors depend only on this type (ADR-0003 §2).
type ProfileView struct {
	kind    report.Kind
	values  []ValueType
	samples []StackSample
	index   map[string]int
	delta   bool // set only by deltaView: the view is b − a, not a portrait
	// takenAt is the TimeNanos of the profile, zero when it has none. Load uses it to order the portraits of a kind when the Input gives no TakenAt.
	takenAt time.Time
}

// newView builds the ProfileView of p under kind. Every Line of a Location becomes a Frame, innermost first, because
// profile.proto puts the caller that receives inlined functions last in Location.Line (RFC-0003 §5 R4).
func newView(kind report.Kind, p *profile.Profile) *ProfileView {
	v := &ProfileView{kind: kind, index: make(map[string]int, len(p.SampleType))}
	if p.TimeNanos != 0 {
		v.takenAt = time.Unix(0, p.TimeNanos)
	}
	for i, st := range p.SampleType {
		v.values = append(v.values, ValueType{Name: st.Type, Unit: st.Unit})
		v.index[st.Type] = i
	}
	for _, s := range p.Sample {
		var stack []Frame
		for _, loc := range s.Location {
			for j, ln := range loc.Line {
				inlined := j < len(loc.Line)-1
				stack = append(stack, Frame{Function: ln.Function.Name, File: ln.Function.Filename, Line: ln.Line, Inlined: inlined})
			}
		}
		v.samples = append(v.samples, StackSample{Stack: stack, Values: s.Value, Labels: s.Label, UserFrame: -1})
	}
	return v
}

// Kind returns the kind of the profile: the declared Input.Kind, or the inferred one.
func (v *ProfileView) Kind() report.Kind { return v.kind }

// IsDelta reports whether the view is the difference b − a returned by Bundle.Delta. A view returned by Bundle.View is a portrait and
// returns false (RFC-0003 §10.1, 2026-11-26).
func (v *ProfileView) IsDelta() bool { return v.delta }

// Values returns the value types of the profile, in the order of the profile. The slice must not be modified.
func (v *ProfileView) Values() []ValueType { return v.values }

// Match returns the samples for which m is true, in the order of the profile.
func (v *ProfileView) Match(m Matcher) []StackSample {
	var out []StackSample
	for _, s := range v.samples {
		if m(s) {
			out = append(out, s)
		}
	}
	return out
}
