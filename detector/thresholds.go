// File thresholds.go declares the thresholds of the detectors: their names, default values and units, the
// Thresholds map that carries the values in use, and its validation (ADR-0013). Each name is <área>.<nome>
// (RFC-0003 §10.1), and each default is documented in the table §5 of the RFC of its detector.

package detector

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// ErrThreshold means a threshold has a value that is not allowed or a name that was not declared. The
// errors of Validate wrap it and name the threshold.
var ErrThreshold = errors.New("detector: invalid threshold")

// Domain is the range of values a threshold accepts. Both bounds are inclusive; use math.Inf(1) as Max when
// there is no upper bound (ADR-0013 §1). Example: a ratio has Domain{Min: 0, Max: 1}.
type Domain struct {
	Min float64
	Max float64
}

// contains reports whether v is inside the domain. A NaN is never inside, because both comparisons are false.
func (d Domain) contains(v float64) bool {
	return v >= d.Min && v <= d.Max
}

// thresholdDecl is a declared threshold: its default value, its unit and its domain (ADR-0013 §1).
type thresholdDecl struct {
	def  float64
	unit string
	dom  Domain
}

// thresholdDecls holds the declared thresholds by name.
var thresholdDecls = map[string]thresholdDecl{}

// Thresholds maps the name of a threshold to the value in use. A name that the map does not set takes its
// default (Get). Its names are checked by Validate.
type Thresholds map[string]float64

// DeclareThreshold declares the threshold name with its default value def, its unit, such as "ratio", and its
// domain dom (ADR-0013 §1). The name must have the form <area>.<name> (RFC-0003 §10.1, 2026-11-23). It panics when
// the name is malformed or already declared, or when def is outside dom, because a second declaration would hide
// the first and a default outside its domain could never be valid. Call it from init only, as Register (no lock:
// shortcut, upgrade when thresholds are declared while a session runs).
// Example: DeclareThreshold("cpu.hot_flat_share", 0.15, "ratio", Domain{Min: 0, Max: 1}) makes a flat share
// of 0.15 the default (RFC-0004 §5, 15%), and any value outside [0, 1] invalid.
func DeclareThreshold(name string, def float64, unit string, dom Domain) {
	if !validName(name) {
		panic(fmt.Sprintf("detector: threshold name %q is not <area>.<name>", name))
	}
	if _, dup := thresholdDecls[name]; dup {
		panic(fmt.Sprintf("detector: threshold %q declared twice", name))
	}
	if !dom.contains(def) {
		panic(fmt.Sprintf("detector: threshold %q default %v is outside its domain [%v, %v]", name, def, dom.Min, dom.Max))
	}
	thresholdDecls[name] = thresholdDecl{def: def, unit: unit, dom: dom}
}

// validName reports whether name has the form <area>.<name>: exactly one dot, with lowercase letters, digits and
// underscores on both sides.
func validName(name string) bool {
	area, rest, ok := strings.Cut(name, ".")
	if !ok || area == "" || rest == "" || strings.Contains(rest, ".") {
		return false
	}
	return isWord(area) && isWord(rest)
}

// isWord reports whether s has only lowercase letters, digits and underscores.
func isWord(s string) bool {
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' {
			return false
		}
	}
	return true
}

// ThresholdInfo describes a declared threshold: its name, default, unit and domain (ADR-0013 §1). The report and
// the CLI help read it.
type ThresholdInfo struct {
	Name    string
	Default float64
	Unit    string
	Domain  Domain
}

// Declared returns every declared threshold, sorted by name.
func Declared() []ThresholdInfo {
	out := make([]ThresholdInfo, 0, len(thresholdDecls))
	for name, d := range thresholdDecls {
		out = append(out, ThresholdInfo{Name: name, Default: d.def, Unit: d.unit, Domain: d.dom})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// DefaultThresholds returns every declared threshold at its default value.
func DefaultThresholds() Thresholds {
	t := make(Thresholds, len(thresholdDecls))
	for name, d := range thresholdDecls {
		t[name] = d.def
	}
	return t
}

// Values returns the value in use of every declared threshold: the value set in t, or the default. It is the
// map the report stores as Report.thresholds (DER-02 §3).
func (t Thresholds) Values() map[string]float64 {
	out := make(map[string]float64, len(thresholdDecls))
	for name := range thresholdDecls {
		out[name] = t.Get(name)
	}
	return out
}

// Get returns the value of the threshold name: the value set in t, or the default when t does not set it.
// It panics when name was never declared, so a magic number cannot escape ADR-0013 §4.
func (t Thresholds) Get(name string) float64 {
	d, ok := thresholdDecls[name]
	if !ok {
		panic(fmt.Sprintf("detector: threshold %q not declared", name))
	}
	if v, set := t[name]; set {
		return v
	}
	return d.def
}

// Validate checks that every name in t is declared and that every value is inside the domain of its threshold.
// The names are checked in sorted order, so the same error comes back on every run (RFC-0003 §5 R10). Errors
// wrap ErrThreshold and name the threshold, its value and its domain.
func (t Thresholds) Validate() error {
	names := make([]string, 0, len(t))
	for name := range t {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		v := t[name]
		d, ok := thresholdDecls[name]
		if !ok {
			return fmt.Errorf("%w: %q is not declared", ErrThreshold, name)
		}
		if !d.dom.contains(v) {
			return fmt.Errorf("%w: %q = %v is outside its domain [%v, %v]", ErrThreshold, name, v, d.dom.Min, d.dom.Max)
		}
	}
	return nil
}
