// File json.go holds the JSON contract of Report: enum and structure validation, the deterministic
// MarshalJSON and Decode, and the rounding of ratios.

package report

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
)

// ErrInvalidEnum is wrapped by the error that Validate returns when an enum field holds a value outside
// its list. A detector bug surfaces here instead of reaching the report.
var ErrInvalidEnum = errors.New("invalid enum value")

// invalid builds the error for an enum field; the message names the field, as DER-02 names it.
func invalid(field string, value any) error {
	return fmt.Errorf("%w: %s = %q", ErrInvalidEnum, field, value)
}

// Validate checks the schema version, the structure limits and every enum of the report. It returns an
// error that wraps ErrInvalidEnum when an enum is out of its list.
func (r *Report) Validate() error {
	if r.SchemaVersion != SchemaVersion {
		return fmt.Errorf("report: schema_version %d, want %d", r.SchemaVersion, SchemaVersion)
	}
	if err := r.Session.validate(); err != nil {
		return fmt.Errorf("session: %w", err)
	}
	if r.Summary.MaxSeverity != "" && !r.Summary.MaxSeverity.valid() {
		return invalid("max_severity", r.Summary.MaxSeverity)
	}
	// Keys are visited in order, so the same bad report always names the same key.
	for _, key := range slices.Sorted(maps.Keys(r.Summary.Counts)) {
		if !Severity(key).valid() {
			return invalid("counts", key)
		}
	}
	if err := validateFindings("findings", r.Findings); err != nil {
		return err
	}
	if err := validateFindings("suppressed", r.Suppressed); err != nil {
		return err
	}
	for i := range r.Profiles {
		if !r.Profiles[i].Kind.valid() {
			return fmt.Errorf("profiles[%d]: %w", i, invalid("kind", r.Profiles[i].Kind))
		}
	}
	return nil
}

// validate checks the enums of a session and of its steps.
func (s *Session) validate() error {
	if !s.State.valid() {
		return invalid("state", s.State)
	}
	if !s.Trigger.valid() {
		return invalid("trigger", s.Trigger)
	}
	for i := range s.Steps {
		if !s.Steps[i].Kind.valid() {
			return fmt.Errorf("steps[%d]: %w", i, invalid("kind", s.Steps[i].Kind))
		}
	}
	return nil
}

// validateFindings checks each finding of a list, and names the list in the error.
func validateFindings(list string, findings []Finding) error {
	for i := range findings {
		if err := findings[i].validate(); err != nil {
			return fmt.Errorf("%s[%d]: %w", list, i, err)
		}
	}
	return nil
}

// validate checks the enums of a finding, of its frames and of its evidence units, and the limit of twelve frames.
func (f *Finding) validate() error {
	switch {
	case !f.Severity.valid():
		return invalid("severity", f.Severity)
	case !f.Confidence.valid():
		return invalid("confidence", f.Confidence)
	case !f.Attribution.valid():
		return invalid("attribution", f.Attribution)
	case f.Compare != "" && !f.Compare.valid():
		return invalid("compare", f.Compare)
	case len(f.Stack) > maxStackFrames:
		return fmt.Errorf("stack has %d frames, the limit is %d", len(f.Stack), maxStackFrames)
	}
	for i := range f.Stack {
		if !f.Stack[i].Origin.valid() {
			return fmt.Errorf("stack[%d]: %w", i, invalid("origin", f.Stack[i].Origin))
		}
	}
	for i := range f.Evidence {
		if !validUnit(f.Evidence[i].Unit) {
			return fmt.Errorf("evidence[%d]: %w", i, invalid("unit", f.Evidence[i].Unit))
		}
	}
	return nil
}

// MarshalJSON validates r and writes it as JSON with the field names of DER-02. The same report always
// gives the same bytes: map keys come out in ascending order. Both session instants are written in UTC.
// It does not change r. The receiver is a value, so json.Marshal(r) and json.Marshal(&r) both validate.
func (r Report) MarshalJSON() ([]byte, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	// The plain type has no MarshalJSON, so json.Marshal does not call this method again.
	type plain Report
	p := plain(r)
	p.Session.StartedAt = p.Session.StartedAt.UTC()
	p.Session.FinishedAt = p.Session.FinishedAt.UTC()
	return json.Marshal(p)
}

// Decode reads a report from JSON and validates it, so an unknown enum or another schema version is an error.
func Decode(data []byte) (*Report, error) {
	var r Report
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("report: decode: %w", err)
	}
	if err := r.Validate(); err != nil {
		return nil, fmt.Errorf("report: decode: %w", err)
	}
	return &r, nil
}

// MarshalJSON writes the ratio with four decimal places at most. A NaN or an infinite ratio is an error,
// because encoding/json refuses to write it.
func (r Ratio) MarshalJSON() ([]byte, error) {
	return json.Marshal(round4(float64(r)))
}

// MarshalJSON writes the evidence. When Unit is "ratio", Value and Threshold get four decimal places at
// most, so a ratio is written the same way wherever it appears (DER-01 §1 item 5).
func (e Evidence) MarshalJSON() ([]byte, error) {
	type plain Evidence
	p := plain(e)
	if e.Unit == "ratio" {
		p.Value = round4(p.Value)
		p.Threshold = round4(p.Threshold)
	}
	return json.Marshal(p)
}

// round4 rounds x to four decimal places and turns a negative zero into a plain zero, so -0.00001 is
// written as 0 and not as -0.
func round4(x float64) float64 {
	v := math.Round(x*1e4) / 1e4
	if v == 0 {
		return 0
	}
	return v
}
