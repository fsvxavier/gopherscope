// File self.go holds the self-exclusion of RFC-0003 §5 R7: the samples of the session itself leave the analysis, both in the
// profiles and in the goroutine dump, so that the report never shows the collector that produced it.

package analysis

import "strings"

// SelfLabel is the pprof label that the session sets on the goroutine that runs it (RFC-0003 §5 R7). A sample that carries it with
// the value "1" belongs to the session.
const SelfLabel = "gopherscope"

// SelfExempt returns the packages of module that are not the session and stay in the analysis: the cobaias of internal/testprog, and
// the in-memory driver of pkg/sqltest, which is a test helper that the program calls as its database (RFC-0003 §10.1, 2026-11-27,
// BE-F1-018). The root package passes this list to SelfMatcher. Before pkg/sqltest was here, the samples that ran through its driver were
// dropped as session samples, and a database-bound example lost its CPU profile.
func SelfExempt(module string) []string {
	return []string{module + "/internal/testprog", module + "/pkg/sqltest"}
}

// SelfMatcher returns the Matcher of the samples that belong to the session: those labelled SelfLabel=1, and those with a frame of
// the module module, root package or subpackage, unless the frame is in one of the exempt packages. An exempt entry is an import
// path; it covers the package and its subpackages, such as module+"/internal/testprog", and it does not cover a longer name that
// starts with the same letters. The exemption keeps the cobaias of internal/testprog, which are the subject of the analysis and not
// the collector. Shortcut: the frame rule is needed because heap and allocs samples carry no pprof label (checked on go1.27.4).
func SelfMatcher(module string, exempt ...string) Matcher {
	return func(s StackSample) bool {
		if v := s.Labels[SelfLabel]; len(v) > 0 && v[0] == "1" {
			return true
		}
		for _, f := range s.Stack {
			if isSelfFrame(f.Function, module, exempt) {
				return true
			}
		}
		return false
	}
}

// isSelfFrame reports whether fn is a function of module: the root package is "module.", a subpackage is "module/". A longer module
// name that starts with the same letters is another module and does not match. A function of an exempt package is not a self frame.
func isSelfFrame(fn, module string, exempt []string) bool {
	if !inPackage(fn, module) {
		return false
	}
	for _, e := range exempt {
		if inPackage(fn, e) {
			return false
		}
	}
	return true
}

// inPackage reports whether the function fn belongs to the package path pkg or to one of its subpackages: "pkg." or "pkg/" starts it.
func inPackage(fn, pkg string) bool {
	return strings.HasPrefix(fn, pkg+".") || strings.HasPrefix(fn, pkg+"/")
}

// exclude drops the samples of v for which m is true. A nil m keeps every sample.
func (v *ProfileView) exclude(m Matcher) {
	if m == nil {
		return
	}
	kept := v.samples[:0]
	for _, s := range v.samples {
		if !m(s) {
			kept = append(kept, s)
		}
	}
	v.samples = kept
}

// exclude drops the goroutines of d whose stack has a frame that m selects; a nil m keeps every goroutine.
func (d *GoroutineDump) exclude(m Matcher) {
	if m == nil {
		return
	}
	kept := d.Goroutines[:0]
	for _, g := range d.Goroutines {
		if !m(StackSample{Stack: g.Stack}) {
			kept = append(kept, g)
		}
	}
	d.Goroutines = kept
}
