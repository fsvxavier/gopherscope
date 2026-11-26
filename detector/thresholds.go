// File thresholds.go declares the thresholds of the detectors: their names, default values and units, the
// Thresholds map that carries the values in use, and its validation (ADR-0013). Each name is <área>.<nome>
// (RFC-0003 §10.1), and each default is documented in the table §5 of the RFC of its detector.

package detector

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

// ErrThreshold means a threshold has a value that is not allowed or a name that was not declared. The
// errors of Validate wrap it and name the threshold.
var ErrThreshold = errors.New("detector: limiar inválido")

// thresholdDecl is a declared threshold: its default value and its unit (ADR-0013 §1).
type thresholdDecl struct {
	def  float64
	unit string
}

// thresholdDecls holds the declared thresholds by name.
var thresholdDecls = map[string]thresholdDecl{}

// Thresholds maps the name of a threshold to the value in use. A name that the map does not set takes its
// default (Get). Its names are checked by Validate.
type Thresholds map[string]float64

// DeclareThreshold declares the threshold name with its default value def and its unit, such as "ratio"
// (ADR-0013 §1). It panics when name is already declared, because a second declaration would hide the first.
// Example: DeclareThreshold("cpu.hot_flat_share", 0.25, "ratio") makes a flat share of 0.25 the default.
func DeclareThreshold(name string, def float64, unit string) {
	if _, dup := thresholdDecls[name]; dup {
		panic(fmt.Sprintf("detector: threshold %q declared twice", name))
	}
	thresholdDecls[name] = thresholdDecl{def: def, unit: unit}
}

// DefaultThresholds returns every declared threshold at its default value.
func DefaultThresholds() Thresholds {
	t := make(Thresholds, len(thresholdDecls))
	for name, d := range thresholdDecls {
		t[name] = d.def
	}
	return t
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

// Validate checks that every name in t is declared and that every value is finite and not negative. The
// names are checked in sorted order, so the same error comes back on every run (RFC-0003 §5 R10). Errors wrap
// ErrThreshold and name the threshold.
func (t Thresholds) Validate() error {
	names := make([]string, 0, len(t))
	for name := range t {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		v := t[name]
		if _, ok := thresholdDecls[name]; !ok {
			return fmt.Errorf("%w: %q não foi declarado", ErrThreshold, name)
		}
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return fmt.Errorf("%w: %s = %v; o valor deve ser finito e não negativo", ErrThreshold, name, v)
		}
	}
	return nil
}
