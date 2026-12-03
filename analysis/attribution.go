// File attribution.go sets the origin and the user frame of each sample, and gives the site of each sample and the sites of a profile (RFC-0003 §5 R2, R3; ADR-0005).

package analysis

import (
	"cmp"
	"slices"

	"github.com/fsvxavier/gopherscope/report"
)

// SiteStat is one site of a profile: the place the person should open, its attribution, and the sum of the value and the number
// of samples charged to it (RFC-0003 §5 R3). It is the row that a detector reads to show a finding.
type SiteStat struct {
	Location    report.Location
	Attribution report.Attribution
	Value       int64
	Samples     int
}

// attribute sets, for every frame, its origin (R2) and its file relative to the module (R5), and, for every sample, UserFrame:
// the index of the first user frame from the leaf to the root (R3), or -1 when there is none. It must run before Site.
func (v *ProfileView) attribute(o Options) {
	for i := range v.samples {
		s := &v.samples[i]
		s.UserFrame = -1
		for j := range s.Stack {
			f := &s.Stack[j]
			f.Origin = originOf(f.Function, o)
			f.File = relPath(f.File, pkgPath(f.Function), o)
			if f.Origin == report.OriginUser && s.UserFrame < 0 {
				s.UserFrame = j
			}
		}
	}
}

// Site returns the place of the sample that the person should open and how it was charged. With a user frame (RFC-0003 §5 R3)
// the site is that frame and the attribution is user. Without one, the site is the nearest frame that is not runtime, with the
// attribution nearest (ADR-0005), and ok is false when every frame is runtime. Site reads the origins that attribute sets, so on
// raw frames, whose Origin is empty, the leaf is taken as the nearest.
func (s StackSample) Site() (report.Location, report.Attribution, bool) {
	if s.UserFrame >= 0 && s.UserFrame < len(s.Stack) {
		return locationOf(s.Stack[s.UserFrame]), report.AttributionUser, true
	}
	for _, f := range s.Stack {
		if f.Origin != report.OriginRuntime {
			return locationOf(f), report.AttributionNearest, true
		}
	}
	return report.Location{}, "", false
}

// locationOf turns a frame into the Location of the report (DER-02 §4). Frame.Line is int64 and Location.Line is int.
func locationOf(f Frame) report.Location {
	return report.Location{Function: f.Function, Package: pkgPath(f.Function), File: f.File, Line: int(f.Line)}
}

// ByUserFrame groups the samples by their site and sums the value named value (the samples given, in any order). The samples
// without a site are left out. The result is ordered by value from the highest, then by function, file, line and attribution
// (R10: the order does not depend on the map iteration). An unknown value name gives an error wrapping ErrUnknownValue, as TopFlat does (RFC-0003 §10.1).
func (v *ProfileView) ByUserFrame(value string, samples []StackSample) ([]SiteStat, error) {
	i, err := v.valueIndex(value)
	if err != nil {
		return nil, err
	}
	type site struct {
		loc report.Location
		att report.Attribution
	}
	stats := make(map[site]*SiteStat)
	for _, s := range samples {
		loc, att, ok := s.Site()
		if !ok {
			continue
		}
		k := site{loc, att}
		st := stats[k]
		if st == nil {
			st = &SiteStat{Location: loc, Attribution: att}
			stats[k] = st
		}
		st.Value += s.Values[i]
		st.Samples++
	}
	out := make([]SiteStat, 0, len(stats))
	for _, st := range stats {
		out = append(out, *st)
	}
	slices.SortFunc(out, func(a, b SiteStat) int {
		return cmp.Or(
			cmp.Compare(b.Value, a.Value),
			cmp.Compare(a.Location.Function, b.Location.Function),
			cmp.Compare(a.Location.File, b.Location.File),
			cmp.Compare(a.Location.Line, b.Location.Line),
			cmp.Compare(a.Attribution, b.Attribution),
		)
	})
	return out, nil
}

// UserAttributedRatio returns the share of the value named value that is charged to a user frame, from 0 to 1, over all the
// samples of the view. The share is weighted by the value, not by the sample count, because the signature takes a value name
// (RFC-0003 §8 says "fração de amostras"; this is a difference recorded in RFC-0003 §10.1 of 2026-11-26). It returns an error wrapping ErrUnknownValue for an unknown value name
// and 0 for a total of zero. Negative values (a difference, R8) can push the raw share outside [0,1], so the result is clamped
// to that range: a total of +10 charged to the user over -5 elsewhere gives 1, not 2.
func (v *ProfileView) UserAttributedRatio(value string) (float64, error) {
	i, err := v.valueIndex(value)
	if err != nil {
		return 0, err
	}
	var total, user int64
	for _, s := range v.samples {
		total += s.Values[i]
		if s.UserFrame >= 0 {
			user += s.Values[i]
		}
	}
	if total == 0 {
		return 0, nil
	}
	return min(max(float64(user)/float64(total), 0), 1), nil
}
