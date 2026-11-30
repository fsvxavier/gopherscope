// File catalog.go holds the closed catalogue of the names the module emits (RFC-0014 §3): the instrumentation scope, and the span, metric,
// event and attribute names. Test T7 fails when a name outside this file is emitted.

package otelscope

// ScopeName is the instrumentation scope of the three signals (RFC-0014 §3).
const ScopeName = "github.com/fsvxavier/gopherscope/integrations/otel"

// ScopeVersion is the version of the instrumentation scope. shortcut: a constant set to the release that adds this module (v1.0.0 now;
// v0.3.0 when BE-F3-011 added it), because the module has no version to read at run time; upgrade it with each release.
const ScopeVersion = "1.0.0"

// Span names (RFC-0014 §3).
const (
	spanSession = "gopherscope.session"
	spanCollect = "gopherscope.collect"
	spanAnalyze = "gopherscope.analyze"
)

// Metric names (RFC-0014 §3).
const (
	metricSessions        = "gopherscope.sessions"
	metricSessionDuration = "gopherscope.session.duration"
	metricFindings        = "gopherscope.findings"
	metricDenied          = "gopherscope.denied"
	// The four gauges of the evidence (RFC-0014 §5 R14), one per unit of DER-01 §1 item 3: an instrument has one unit only.
	metricEvidenceDuration = "gopherscope.finding.evidence.duration"
	metricEvidenceSize     = "gopherscope.finding.evidence.size"
	metricEvidenceCount    = "gopherscope.finding.evidence.count"
	metricEvidenceRatio    = "gopherscope.finding.evidence.ratio"
)

// logFinding is the event name of the log record of a finding (RFC-0014 §3).
const logFinding = "gopherscope.finding"

// Attribute keys of spans, metrics and log records (RFC-0014 §3). The keys code.* are the semantic conventions of the OpenTelemetry module
// v1.47.0 (PRJ-12 V20), written here so that the module does not depend on the semconv package.
const (
	attrSessionID          = "gopherscope.session.id"
	attrRecipe             = "gopherscope.recipe"
	attrTrigger            = "gopherscope.trigger"
	attrSessionState       = "gopherscope.session.state"
	attrFindingsCount      = "gopherscope.findings.count"
	attrMaxSeverity        = "gopherscope.max_severity"
	attrProfileKind        = "gopherscope.profile.kind"
	attrStepSkipped        = "gopherscope.step.skipped"
	attrFindingCode        = "gopherscope.finding.code"
	attrFindingSeverity    = "gopherscope.finding.severity"
	attrFindingConfidence  = "gopherscope.finding.confidence"
	attrFindingProfile     = "gopherscope.finding.profile"
	attrFindingAttribution = "gopherscope.finding.attribution"
	attrDeniedReason       = "gopherscope.denied.reason"
	attrCodeFunction       = "code.function.name"
	attrCodeFile           = "code.file.path"
	attrCodeLine           = "code.line.number"
	// attrFindingExemplarTraceID is the log attribute with the trace of a finding's first exemplar (RFC-0017 §5 R6). It is only a log
	// attribute: on a metric it would multiply the series by the traces (RFC-0014 T9).
	attrFindingExemplarTraceID = "gopherscope.finding.exemplar.trace_id"
	// attrEvidenceMetric and attrEvidenceRole are the attributes of the evidence gauges (RFC-0014 §5 R14): the metric of the evidence,
	// from the closed list of evidence_names.go, and the role of the point, value or threshold.
	attrEvidenceMetric = "gopherscope.evidence.metric"
	attrEvidenceRole   = "gopherscope.evidence.role"
)

// Roles of an evidence point (RFC-0014 §5 R14 regra 3).
const (
	roleValue     = "value"
	roleThreshold = "threshold"
)

// exemplarLabelTraceID is the label of an exemplar that carries the trace of a request (RFC-0014 R10, RFC-0017 §5 R5).
const exemplarLabelTraceID = "trace_id"
