// File report.go declares the Report root and the session, step, profile and summary entities of DER-02 §1, §2 and §4.

package report

import "time"

// SchemaVersion is the version of the Report JSON schema (DER-01 §1.7, RFC-0011 §5 R1). A removal or a
// change of meaning raises it; a new optional field does not.
const SchemaVersion = 1

// Report is the result of one session: what the page shows and what the exporters receive (DER-02 §1).
type Report struct {
	SchemaVersion int                `json:"schema_version"`
	Session       Session            `json:"session"`
	Summary       Summary            `json:"summary"`
	Findings      []Finding          `json:"findings"`
	Suppressed    []Finding          `json:"suppressed"`
	Profiles      []ProfileSummary   `json:"profiles"`
	NotEvaluated  []NotEvaluated     `json:"not_evaluated"`
	Warnings      []string           `json:"warnings"`
	Thresholds    map[string]float64 `json:"thresholds"`
}

// Summary counts the findings of a report by severity and keeps the highest one (DER-02 §1).
type Summary struct {
	Counts      map[string]int64 `json:"counts"`
	MaxSeverity Severity         `json:"max_severity,omitempty"`
}

// State is the lifecycle state of a session (RFC-0002 §6).
type State string

// The lifecycle states of a session.
const (
	// StatePending is the value "pending" of State.
	StatePending State = "pending"
	// StateCollecting is the value "collecting" of State.
	StateCollecting State = "collecting"
	// StateAnalyzing is the value "analyzing" of State.
	StateAnalyzing State = "analyzing"
	// StateDone is the value "done" of State.
	StateDone State = "done"
	// StateFailed is the value "failed" of State.
	StateFailed State = "failed"
	// StateCanceled is the value "canceled" of State.
	StateCanceled State = "canceled"
)

// valid reports whether s is one of the six states above.
func (s State) valid() bool {
	switch s {
	case StatePending, StateCollecting, StateAnalyzing, StateDone, StateFailed, StateCanceled:
		return true
	}
	return false
}

// Trigger says what started a session (DER-02 §2).
type Trigger string

// The ways a session can start.
const (
	// TriggerManual is the value "manual" of Trigger.
	TriggerManual Trigger = "manual"
	// TriggerAuto is the value "auto" of Trigger.
	TriggerAuto Trigger = "auto"
	// TriggerCLI is the value "cli" of Trigger.
	TriggerCLI Trigger = "cli"
)

// valid reports whether t is one of the three triggers above.
func (t Trigger) valid() bool {
	switch t {
	case TriggerManual, TriggerAuto, TriggerCLI:
		return true
	}
	return false
}

// Session describes how, when and where a collection was made, so the report can be reproduced and
// compared (DER-02 §2). Instants are written in RFC 3339 UTC.
type Session struct {
	ID         string    `json:"id"`
	State      State     `json:"state"`
	Recipe     string    `json:"recipe"`
	Trigger    Trigger   `json:"trigger"`
	Actor      string    `json:"actor,omitempty"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	Service    string    `json:"service"`
	Instance   string    `json:"instance"`
	GoVersion  string    `json:"go_version"`
	MainModule string    `json:"main_module"`
	GOMAXPROCS int       `json:"gomaxprocs"`
	NumCPU     int       `json:"num_cpu"`
	UptimeNS   int64     `json:"uptime_ns"`
	Warmup     bool      `json:"warmup"`
	Steps      []Step    `json:"steps"`
	Rates      Rates     `json:"rates"`
	Error      string    `json:"error,omitempty"`
}

// Step is the outcome of one requested profile in a session (DER-02 §2). Skipped holds the reason when
// the profile was not taken.
type Step struct {
	Kind       Kind   `json:"kind"`
	DurationNS int64  `json:"duration_ns"`
	Bytes      int64  `json:"bytes"`
	Skipped    string `json:"skipped,omitempty"`
}

// Rates holds the sampling rates in force during the session window (DER-02 §2). The unit is in each
// field name, as DER-01 §1.3 asks.
type Rates struct {
	BlockRateNS         int64 `json:"block_rate_ns"`
	MutexFraction       int64 `json:"mutex_fraction"`
	MemProfileRateBytes int64 `json:"mem_profile_rate_bytes"`
}

// NotEvaluated names a detector that did not run and why (DER-02 §1).
type NotEvaluated struct {
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

// ProfileSummary is the summary of one collected profile, for the top tables and the flame graph (DER-02 §4).
type ProfileSummary struct {
	Kind                Kind             `json:"kind"`
	SampleTypes         []SampleType     `json:"sample_types"`
	Totals              map[string]int64 `json:"totals"`
	Samples             int64            `json:"samples"`
	Stacks              int64            `json:"stacks"`
	UserAttributedRatio Ratio            `json:"user_attributed_ratio"`
	TopFlat             []FuncStat       `json:"top_flat"`
	TopCum              []FuncStat       `json:"top_cum"`
	IsDelta             bool             `json:"is_delta"`
	// Flame is the aggregated tree of the stacks of the default sample type, for the flame graph of RFC-0010 §5 R4. It is an
	// optional field, so a report without it stays valid (DER-01 §1.7); nil when the profile has no sample.
	Flame *FlameNode `json:"flame,omitempty"`
}

// FlameNode is one node of the flame graph: a function at a file and line, with the value of the samples whose stack goes
// through it and its callees. The root has an empty Function and stands for the whole profile; its children are the frames
// of the outermost level. A node "…" holds the value of the stacks cut at the depth limit (analysis.BuildFlame). Children are
// ordered by value, largest first, and by function name on a tie.
type FlameNode struct {
	Function string       `json:"function"`
	File     string       `json:"file,omitempty"`
	Line     int          `json:"line,omitempty"`
	Origin   string       `json:"origin,omitempty"`
	Value    int64        `json:"value"`
	Children []*FlameNode `json:"children,omitempty"`
}

// SampleType is the name and unit of one value of a profile. Its Totals key is Name and Unit joined by "/".
type SampleType struct {
	Name string `json:"name"`
	Unit string `json:"unit"`
}

// FuncStat is one row of a top table: a function and its value for the chosen sample type. Origin is the origin of the
// function's frames (RFC-0003 §5 R2); it is empty when the profile was not attributed. It is an optional field, so a
// report without it stays valid (RFC-0010 §5 R5, RFC-0010 §10.1).
type FuncStat struct {
	Function string `json:"function"`
	Value    int64  `json:"value"`
	Origin   Origin `json:"origin,omitempty"`
}
