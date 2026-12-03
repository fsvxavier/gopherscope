// File finding.go declares Finding, the unit a person reads and tracks, with its Evidence, Location,
// Frame and Exemplar parts, and the enums that classify it (DER-02 §3, §4; PRJ-04 §2).

package report

// maxStackFrames is the most frames a finding keeps in its stack (DER-02 §3).
const maxStackFrames = 12

// Severity is the impact of a finding, on the PRJ-04 §2 scale.
type Severity string

// The severities of PRJ-04 §2, from the most to the least severe.
const (
	// SeverityCritical is the value "critical" of Severity.
	SeverityCritical Severity = "critical"
	// SeverityHigh is the value "high" of Severity.
	SeverityHigh Severity = "high"
	// SeverityMedium is the value "medium" of Severity.
	SeverityMedium Severity = "medium"
	// SeverityLow is the value "low" of Severity.
	SeverityLow Severity = "low"
	// SeverityInfo is the value "info" of Severity.
	SeverityInfo Severity = "info"
)

// Rank orders severities: critical is 5, high 4, medium 3, low 2 and info 1. An unknown value is 0.
// Example: Rank(SeverityHigh) is 4, so a high finding ranks above a medium one.
func (s Severity) Rank() int {
	switch s {
	case SeverityCritical:
		return 5
	case SeverityHigh:
		return 4
	case SeverityMedium:
		return 3
	case SeverityLow:
		return 2
	case SeverityInfo:
		return 1
	}
	return 0
}

// valid reports whether s has a rank, that is, is one of the five severities.
func (s Severity) valid() bool { return s.Rank() > 0 }

// Confidence is how sure the detector is of a finding, on the PRJ-04 §2 scale.
type Confidence string

// The confidences of PRJ-04 §2.
const (
	// ConfidenceHigh is the value "high" of Confidence.
	ConfidenceHigh Confidence = "high"
	// ConfidenceMedium is the value "medium" of Confidence.
	ConfidenceMedium Confidence = "medium"
	// ConfidenceLow is the value "low" of Confidence.
	ConfidenceLow Confidence = "low"
)

// Rank orders confidences: high is 3, medium 2 and low 1. An unknown value is 0.
func (c Confidence) Rank() int {
	switch c {
	case ConfidenceHigh:
		return 3
	case ConfidenceMedium:
		return 2
	case ConfidenceLow:
		return 1
	}
	return 0
}

// valid reports whether c has a rank, that is, is one of the three confidences.
func (c Confidence) valid() bool { return c.Rank() > 0 }

// Origin says where a stack frame comes from, so the user code can be highlighted (RFC-0003 §5 R2).
type Origin string

// The origins of a frame.
const (
	// OriginUser is the value "user" of Origin.
	OriginUser Origin = "user"
	// OriginDependency is the value "dependency" of Origin.
	OriginDependency Origin = "dependency"
	// OriginStdlib is the value "stdlib" of Origin.
	OriginStdlib Origin = "stdlib"
	// OriginRuntime is the value "runtime" of Origin.
	OriginRuntime Origin = "runtime"
)

// valid reports whether o is one of the four origins above.
func (o Origin) valid() bool {
	switch o {
	case OriginUser, OriginDependency, OriginStdlib, OriginRuntime:
		return true
	}
	return false
}

// Attribution says which frame a finding is charged to: the user code, or the nearest frame (ADR-0005).
type Attribution string

// The attributions of a finding.
const (
	// AttributionUser is the value "user" of Attribution.
	AttributionUser Attribution = "user"
	// AttributionNearest is the value "nearest" of Attribution.
	AttributionNearest Attribution = "nearest"
)

// valid reports whether a is one of the two attributions above.
func (a Attribution) valid() bool {
	switch a {
	case AttributionUser, AttributionNearest:
		return true
	}
	return false
}

// Mark says how a finding changed against the previous profile (RFC-0010 §5 R8). It is empty
// outside a comparison.
type Mark string

// The comparison outcomes of a finding.
const (
	// MarkNew is the value "new" of Mark.
	MarkNew Mark = "new"
	// MarkWorse is the value "worse" of Mark.
	MarkWorse Mark = "worse"
	// MarkBetter is the value "better" of Mark.
	MarkBetter Mark = "better"
	// MarkResolved is the value "resolved" of Mark.
	MarkResolved Mark = "resolved"
)

// valid reports whether c is one of the four comparison outcomes above.
func (c Mark) valid() bool {
	switch c {
	case MarkNew, MarkWorse, MarkBetter, MarkResolved:
		return true
	}
	return false
}

// Ratio is a fraction, such as 0.25 for a quarter. It is written with four decimal places at most
// (DER-01 §1.5), so 0.12345678 is written as 0.1235.
type Ratio float64

// Finding is one problem found in a session, the unit that is read, exported and tracked (DER-02 §3).
// Its Evidence is the measurement that triggered the rule. Title, Why and Fix are the humanized text
// in the language asked for (RFC-0015 §3.1).
type Finding struct {
	Code        string      `json:"code"`
	Subtype     string      `json:"subtype,omitempty"`
	Severity    Severity    `json:"severity"`
	Confidence  Confidence  `json:"confidence"`
	Location    Location    `json:"location"`
	Attribution Attribution `json:"attribution"`
	Profile     string      `json:"profile"`
	Evidence    []Evidence  `json:"evidence"`
	Stack       []Frame     `json:"stack"`
	Title       string      `json:"title"`
	Why         string      `json:"why"`
	Fix         string      `json:"fix"`
	Runbook     string      `json:"runbook"`
	Compare     Mark        `json:"compare,omitempty"`
	Exemplars   []Exemplar  `json:"exemplars,omitempty"`
	// SuppressReason is the justification of a problem silenced by configuration, and SuppressRule names the rule that silenced it
	// (PRJ-03 FR-028, RFC-0003 §5 R9, DER-02 §3 of 2026-11-29, BE-F4-002). Only the findings of Report.Suppressed carry them; an
	// active finding leaves both empty and its JSON has no such key.
	SuppressReason string `json:"suppress_reason,omitempty"`
	SuppressRule   string `json:"suppress_rule,omitempty"`
}

// Evidence is one measurement that a rule compared with its threshold (DER-02 §3). Unit is one of
// nanoseconds, bytes, count or ratio (DER-01 §1 item 3); Report.Validate rejects any other value.
// A ratio is written with four decimal places at most.
//
// Value and Threshold are float64, which DER-01 §1 item 5 allows only for ratios. The DER-02 §3 text does not
// fix their type; a count or a byte total is still exact below 2^53.
type Evidence struct {
	Metric    string  `json:"metric"`
	Value     float64 `json:"value"`
	Unit      string  `json:"unit"`
	Threshold float64 `json:"threshold"`
	WindowNS  int64   `json:"window_ns,omitempty"`
	Note      string  `json:"note,omitempty"`
}

// validUnit reports whether u is one of the four units of DER-01 §1 item 3. The empty string is not a unit.
func validUnit(u string) bool {
	switch u {
	case "nanoseconds", "bytes", "count", "ratio":
		return true
	}
	return false
}

// Location is the point of the code the person should open (DER-02 §4). Line is 0 when the profile
// does not carry it.
type Location struct {
	Function string `json:"function"`
	Package  string `json:"package"`
	File     string `json:"file"`
	Line     int    `json:"line"`
}

// Frame is one position of a stack, with the origin that lets the user code stand out (DER-02 §4).
type Frame struct {
	Function string `json:"function"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Origin   Origin `json:"origin"`
	Inlined  bool   `json:"inlined"`
}

// Exemplar is a trace or span identifier that shows up in the samples of a finding, so the person can
// open the request in the observability backend (DER-02 §3, ADR-0016). Share is the fraction of the
// samples at the location that carry it.
type Exemplar struct {
	Label   string `json:"label"`
	Value   string `json:"value"`
	Share   Ratio  `json:"share"`
	Samples int64  `json:"samples"`
}
