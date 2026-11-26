// File report_test.go checks the Report model: enum validation, the JSON round trip, determinism and the golden file of DER-02.

package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// validFinding returns a Finding that passes validation.
func validFinding() Finding {
	return Finding{
		Code:        "cpu.hot_path",
		Severity:    SeverityHigh,
		Confidence:  ConfidenceHigh,
		Location:    Location{Function: "f", Package: "p", File: "a.go", Line: 1},
		Attribution: AttributionUser,
		Profile:     "cpu",
		Evidence:    []Evidence{{Metric: "flat_share", Value: 0.5, Unit: "ratio", Threshold: 0.3}},
		Stack:       []Frame{{Function: "f", File: "a.go", Line: 1, Origin: OriginUser}},
		Title:       "t",
		Why:         "w",
		Fix:         "x",
		Runbook:     "cpu-hot-path",
	}
}

// validReport returns a Report that passes Validate. Tests mutate it to break one rule at a time.
func validReport() *Report {
	utc := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	return &Report{
		SchemaVersion: SchemaVersion,
		Session: Session{
			ID:         "0123456789abcdef0123456789abcdef",
			State:      StateDone,
			Recipe:     "exemplo",
			Trigger:    TriggerManual,
			StartedAt:  utc,
			FinishedAt: utc.Add(time.Second),
			Service:    "svc",
			Instance:   "host pid 1",
			GoVersion:  "go1.26.0",
			MainModule: "github.com/exemplo/app v0.1.0",
			GOMAXPROCS: 4,
			NumCPU:     8,
			Steps:      []Step{{Kind: KindCPU, DurationNS: 1}},
		},
		Summary:      Summary{Counts: map[string]int64{"high": 1}, MaxSeverity: SeverityHigh},
		Findings:     []Finding{validFinding()},
		Suppressed:   []Finding{validFinding()},
		Profiles:     []ProfileSummary{{Kind: KindCPU, SampleTypes: []SampleType{{Name: "samples", Unit: "count"}}, Totals: map[string]int64{"samples/count": 1}, TopFlat: []FuncStat{}, TopCum: []FuncStat{}}},
		NotEvaluated: []NotEvaluated{},
		Warnings:     []string{},
		Thresholds:   map[string]float64{"cpu.hot_path.share": 0.3},
	}
}

// goldenReport returns the Report whose JSON is testdata/report.golden.json. Its instants use a zone
// that is not UTC, and one ratio has more than four decimal places, so the golden test checks both rules.
func goldenReport() *Report {
	local := time.FixedZone("UTC-3", -3*3600)
	start := time.Date(2026, 11, 25, 9, 0, 0, 0, local)          // 12:00:00Z
	end := time.Date(2026, 11, 25, 9, 0, 30, 500_000_000, local) // 12:00:30.5Z
	hot := Location{Function: "github.com/exemplo/app/pkg.Hot", Package: "github.com/exemplo/app/pkg", File: "pkg/hot.go", Line: 42}
	minor := Location{Function: "github.com/exemplo/app/pkg.Minor", Package: "github.com/exemplo/app/pkg", File: "pkg/minor.go", Line: 3}
	return &Report{
		SchemaVersion: SchemaVersion,
		Session: Session{
			ID:         "0123456789abcdef0123456789abcdef",
			State:      StateDone,
			Recipe:     "exemplo-cpu",
			Trigger:    TriggerManual,
			StartedAt:  start,
			FinishedAt: end,
			Service:    "servico-exemplo",
			Instance:   "maquina-1 pid 4242",
			GoVersion:  "go1.26.0",
			MainModule: "github.com/exemplo/app v0.1.0",
			GOMAXPROCS: 4,
			NumCPU:     8,
			UptimeNS:   90_000_000_000,
			Steps: []Step{
				{Kind: KindCPU, DurationNS: 30_000_000_000, Bytes: 1_048_576},
				{Kind: KindHeap, DurationNS: 1000, Skipped: "lookup returned nil"},
			},
			Rates: Rates{MemProfileRateBytes: 524288},
		},
		Summary: Summary{Counts: map[string]int64{"high": 1, "medium": 1}, MaxSeverity: SeverityHigh},
		Findings: []Finding{
			{
				Code:        "cpu.hot_path",
				Severity:    SeverityHigh,
				Confidence:  ConfidenceHigh,
				Location:    hot,
				Attribution: AttributionUser,
				Profile:     "cpu",
				Evidence:    []Evidence{{Metric: "flat_share", Value: 0.333333, Unit: "ratio", Threshold: 0.3, WindowNS: 30_000_000_000}},
				Stack:       []Frame{{Function: hot.Function, File: hot.File, Line: hot.Line, Origin: OriginUser}},
				Title:       "Função quente concentra CPU",
				Why:         "Um trecho do código do usuário concentra a maior parte das amostras de CPU.",
				Fix:         "Reduza o trabalho repetido dentro do laço.",
				Runbook:     "cpu-hot-path",
				Exemplars:   []Exemplar{{Label: "trace_id", Value: "4bf92f3577b34da6a3ce929d0e0e4736", Share: 0.66666, Samples: 2}},
			},
			{
				Code:        "mem.alloc_hot",
				Severity:    SeverityMedium,
				Confidence:  ConfidenceMedium,
				Location:    Location{Function: "github.com/exemplo/app/pkg.Alloc", Package: "github.com/exemplo/app/pkg", File: "pkg/alloc.go", Line: 7},
				Attribution: AttributionNearest,
				Profile:     "heap",
				Evidence:    []Evidence{{Metric: "inuse_growth", Value: 2048, Unit: "bytes", Threshold: 1024}},
				Stack:       []Frame{{Function: "github.com/dep/lib.Do", File: "lib/do.go", Line: 88, Origin: OriginDependency, Inlined: true}},
				Title:       "Alocação repetida no caminho quente",
				Why:         "O heap cresce em chamadas de uma biblioteca externa.",
				Fix:         "Reutilize buffers entre chamadas.",
				Runbook:     "mem-alloc-hot",
				Compare:     CompareNew,
			},
		},
		Suppressed: []Finding{
			{
				Code:        "cpu.minor",
				Severity:    SeverityLow,
				Confidence:  ConfidenceLow,
				Location:    minor,
				Attribution: AttributionUser,
				Profile:     "cpu",
				Evidence:    []Evidence{{Metric: "flat_share", Value: 0.02, Unit: "ratio", Threshold: 0.05}},
				Stack:       []Frame{{Function: minor.Function, File: minor.File, Line: minor.Line, Origin: OriginUser}},
				Title:       "Trecho pequeno com pouca CPU",
				Why:         "Abaixo do limiar de atenção.",
				Fix:         "Nenhuma ação obrigatória.",
				Runbook:     "cpu-minor",
			},
		},
		Profiles: []ProfileSummary{
			{
				Kind:                KindCPU,
				SampleTypes:         []SampleType{{Name: "samples", Unit: "count"}, {Name: "cpu", Unit: "nanoseconds"}},
				Totals:              map[string]int64{"samples/count": 300, "cpu/nanoseconds": 30_000_000_000},
				Samples:             300,
				Stacks:              12,
				UserAttributedRatio: 0.12345678,
				TopFlat:             []FuncStat{{Function: hot.Function, Value: 200}},
				TopCum:              []FuncStat{{Function: hot.Function, Value: 250}},
				IsDelta:             false,
			},
			{
				Kind:                KindHeap,
				SampleTypes:         []SampleType{{Name: "alloc_space", Unit: "bytes"}},
				Totals:              map[string]int64{"alloc_space/bytes": 1_048_576},
				Samples:             10,
				Stacks:              3,
				UserAttributedRatio: 1,
				TopFlat:             []FuncStat{{Function: "github.com/exemplo/app/pkg.Alloc", Value: 1_048_576}},
				TopCum:              []FuncStat{},
				IsDelta:             true,
			},
		},
		NotEvaluated: []NotEvaluated{{Code: "conc.deadlock", Reason: "perfil goroutine ausente"}},
		Warnings:     []string{"perfil heap com poucas amostras"},
		Thresholds:   map[string]float64{"cpu.hot_path.share": 0.3, "cpu.hot_path.min_samples": 100},
	}
}

// TestValidateEnums checks that every enum field rejects a value outside its list, and that the error
// wraps ErrInvalidEnum and names the field.
func TestValidateEnums(t *testing.T) {
	cases := []struct {
		name   string
		field  string
		mutate func(r *Report)
	}{
		{"severity", "severity", func(r *Report) { r.Findings[0].Severity = "urgent" }},
		{"suppressed severity", "severity", func(r *Report) { r.Suppressed[0].Severity = "urgent" }},
		{"confidence", "confidence", func(r *Report) { r.Findings[0].Confidence = "sure" }},
		{"attribution", "attribution", func(r *Report) { r.Findings[0].Attribution = "team" }},
		{"compare", "compare", func(r *Report) { r.Findings[0].Compare = "same" }},
		{"frame origin", "origin", func(r *Report) { r.Findings[0].Stack[0].Origin = "vendor" }},
		{"state", "state", func(r *Report) { r.Session.State = "paused" }},
		{"trigger", "trigger", func(r *Report) { r.Session.Trigger = "cron" }},
		{"step kind", "kind", func(r *Report) { r.Session.Steps[0].Kind = "mutex2" }},
		{"profile kind", "kind", func(r *Report) { r.Profiles[0].Kind = "unknown" }},
		{"summary key", "counts", func(r *Report) { r.Summary.Counts = map[string]int64{"urgent": 1} }},
		{"max severity", "max_severity", func(r *Report) { r.Summary.MaxSeverity = "urgent" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := validReport()
			tc.mutate(r)
			err := r.Validate()
			if !errors.Is(err, ErrInvalidEnum) {
				t.Fatalf("Validate() = %v, want ErrInvalidEnum", err)
			}
			if !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("error %q does not cite %q", err, tc.field)
			}
		})
	}
	if err := validReport().Validate(); err != nil {
		t.Fatalf("valid report: %v", err)
	}
}

// TestValidateStructure checks the schema version and the limit of twelve frames in a stack.
func TestValidateStructure(t *testing.T) {
	r := validReport()
	r.SchemaVersion = 2
	if err := r.Validate(); err == nil || errors.Is(err, ErrInvalidEnum) {
		t.Fatalf("schema_version 2: Validate() = %v, want a schema error", err)
	}

	r = validReport()
	r.Findings[0].Stack = make([]Frame, 13)
	for i := range r.Findings[0].Stack {
		r.Findings[0].Stack[i] = Frame{Origin: OriginUser}
	}
	if err := r.Validate(); err == nil {
		t.Fatal("13 frames: Validate() = nil, want an error")
	}
	r.Findings[0].Stack = r.Findings[0].Stack[:12]
	if err := r.Validate(); err != nil {
		t.Fatalf("12 frames: Validate() = %v", err)
	}
}

// TestJSONRoundTrip checks that Decode(MarshalJSON(r)) is equal to r.
func TestJSONRoundTrip(t *testing.T) {
	want := validReport()
	data, err := want.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(data)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip changed the report:\n got %+v\nwant %+v", got, want)
	}
}

// TestJSONDeterministic checks that 100 marshals give the same bytes and that map keys come in ascending order.
func TestJSONDeterministic(t *testing.T) {
	r := validReport()
	r.Thresholds = map[string]float64{"mem.z": 1, "cpu.b": 0.3, "conc.a": 2, "cpu.a": 0.1}
	r.Profiles[0].Totals = map[string]int64{"delay/nanoseconds": 9, "contentions/count": 1, "alloc/bytes": 5}

	first, err := r.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < 100; i++ {
		again, err := r.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(first, again) {
			t.Fatalf("run %d differs:\n%s\n%s", i, first, again)
		}
	}
	for _, keys := range [][]string{
		{`"conc.a"`, `"cpu.a"`, `"cpu.b"`, `"mem.z"`},
		{`"alloc/bytes"`, `"contentions/count"`, `"delay/nanoseconds"`},
	} {
		last := -1
		for _, k := range keys {
			idx := bytes.Index(first, []byte(k))
			if idx <= last {
				t.Fatalf("key %s at %d is not after %d in the output", k, idx, last)
			}
			last = idx
		}
	}
}

// TestGolden checks the JSON against testdata/report.golden.json, which holds DER-02 field names,
// RFC 3339 UTC instants, integer nanoseconds and a ratio rounded to four decimal places.
func TestGolden(t *testing.T) {
	r := goldenReport()
	local := r.Session.StartedAt.Location().String()
	got, err := r.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if after := r.Session.StartedAt.Location().String(); after != local {
		t.Fatalf("MarshalJSON changed the report's zone from %s to %s", local, after)
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, got, "", "  "); err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/report.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	want = bytes.TrimSpace(want)
	if !bytes.Equal(buf.Bytes(), want) {
		t.Fatalf("golden mismatch\n--- got ---\n%s\n--- want ---\n%s", buf.String(), want)
	}
}

// TestRank checks the order of severities and confidences, and that an unknown value ranks zero.
func TestRank(t *testing.T) {
	sev := []Severity{SeverityCritical, SeverityHigh, SeverityMedium, SeverityLow, SeverityInfo}
	for i := 1; i < len(sev); i++ {
		if sev[i-1].Rank() <= sev[i].Rank() {
			t.Fatalf("Rank(%s)=%d not above Rank(%s)=%d", sev[i-1], sev[i-1].Rank(), sev[i], sev[i].Rank())
		}
	}
	conf := []Confidence{ConfidenceHigh, ConfidenceMedium, ConfidenceLow}
	for i := 1; i < len(conf); i++ {
		if conf[i-1].Rank() <= conf[i].Rank() {
			t.Fatalf("Rank(%s)=%d not above Rank(%s)=%d", conf[i-1], conf[i-1].Rank(), conf[i], conf[i].Rank())
		}
	}
	if Severity("urgent").Rank() != 0 || Confidence("sure").Rank() != 0 {
		t.Fatal("an unknown value must rank 0")
	}
}

// TestMarshalRejectsInvalid checks that an invalid enum stops MarshalJSON, and that the error still
// wraps ErrInvalidEnum when the report goes through encoding/json.
func TestMarshalRejectsInvalid(t *testing.T) {
	r := validReport()
	r.Findings[0].Severity = "urgent"
	if _, err := r.MarshalJSON(); !errors.Is(err, ErrInvalidEnum) {
		t.Fatalf("MarshalJSON() = %v, want ErrInvalidEnum", err)
	}
	if _, err := json.Marshal(r); !errors.Is(err, ErrInvalidEnum) {
		t.Fatalf("json.Marshal() = %v, want ErrInvalidEnum", err)
	}
}

// TestMarshalRejectsNaN checks that a non-finite ratio is an error, not invalid JSON.
func TestMarshalRejectsNaN(t *testing.T) {
	r := validReport()
	r.Profiles[0].UserAttributedRatio = Ratio(math.NaN())
	if _, err := r.MarshalJSON(); err == nil {
		t.Fatal("MarshalJSON() with NaN = nil, want an error")
	}
}

// TestDecodeErrors checks the three ways Decode can refuse its input.
func TestDecodeErrors(t *testing.T) {
	if _, err := Decode([]byte("{")); err == nil {
		t.Fatal("malformed JSON: Decode() = nil, want an error")
	}
	if _, err := Decode([]byte(`{"schema_version":2}`)); err == nil {
		t.Fatal("schema_version 2: Decode() = nil, want an error")
	}
	if _, err := Decode([]byte(`{"schema_version":1,"session":{"state":"x","trigger":"manual"}}`)); !errors.Is(err, ErrInvalidEnum) {
		t.Fatalf("invalid state: Decode() = %v, want ErrInvalidEnum", err)
	}
}

// TestMarshalValueValidates checks that a Report passed by value goes through the same validation and
// UTC conversion as a pointer, so json.Marshal(*r) cannot write an invalid enum.
func TestMarshalValueValidates(t *testing.T) {
	r := validReport()
	r.Findings[0].Severity = "urgent"
	if _, err := json.Marshal(*r); !errors.Is(err, ErrInvalidEnum) {
		t.Fatalf("json.Marshal(value) = %v, want ErrInvalidEnum", err)
	}
}

// TestMarshalValueUTC checks that an instant in a +5h zone is written in UTC when the report is passed
// by value: 17:00 at +05:00 is 12:00Z.
func TestMarshalValueUTC(t *testing.T) {
	r := validReport()
	zone := time.FixedZone("UTC+5", 5*3600)
	r.Session.StartedAt = time.Date(2026, 11, 25, 17, 0, 0, 0, zone)
	r.Session.FinishedAt = r.Session.StartedAt.Add(time.Second)
	data, err := json.Marshal(*r)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("2026-11-25T12:00:00Z")) || bytes.Contains(data, []byte("+05:00")) {
		t.Fatalf("instant not written in UTC: %s", data)
	}
}

// TestEvidenceUnitEnum checks that Evidence.Unit accepts only the four units of DER-01 §1 item 3, and that
// an error names the field and wraps ErrInvalidEnum, in findings and in suppressed findings.
func TestEvidenceUnitEnum(t *testing.T) {
	for _, unit := range []string{"nanoseconds", "bytes", "count", "ratio"} {
		r := validReport()
		r.Findings[0].Evidence[0].Unit = unit
		if err := r.Validate(); err != nil {
			t.Fatalf("unit %q: Validate() = %v", unit, err)
		}
	}
	for _, unit := range []string{"", "seconds", "Ratio"} {
		r := validReport()
		r.Findings[0].Evidence[0].Unit = unit
		if err := r.Validate(); !errors.Is(err, ErrInvalidEnum) || !strings.Contains(err.Error(), "unit") {
			t.Fatalf("unit %q: Validate() = %v, want ErrInvalidEnum naming unit", unit, err)
		}
		r = validReport()
		r.Suppressed[0].Evidence[0].Unit = unit
		if _, err := r.MarshalJSON(); !errors.Is(err, ErrInvalidEnum) {
			t.Fatalf("suppressed unit %q: MarshalJSON() = %v, want ErrInvalidEnum", unit, err)
		}
	}
}

// TestRatioNegativeZero checks that a ratio that rounds to zero is written as 0, not -0.
func TestRatioNegativeZero(t *testing.T) {
	data, err := json.Marshal(Ratio(-0.00001))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "0" {
		t.Fatalf("Ratio(-0.00001) = %s, want 0", data)
	}
	data, err = json.Marshal(Evidence{Metric: "m", Value: -0.00001, Unit: "ratio", Threshold: 0.3})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`"value":0,`)) {
		t.Fatalf("evidence value = %s, want 0", data)
	}
}

// TestEmptyLocationAccepted: a finding with no primary location (cpu.gc_pressure, RFC-0004 §5 R4) passes validation and survives the JSON
// round trip with the location fields empty, as the rule emits it with attribution "user" (review of PR #23).
func TestEmptyLocationAccepted(t *testing.T) {
	r := validReport()
	f := validFinding()
	f.Code, f.Location, f.Stack = "cpu.gc_pressure", Location{}, nil
	r.Findings = []Finding{f}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	got, err := Decode(data)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got.Findings[0].Location != (Location{}) || got.Findings[0].Attribution != AttributionUser {
		t.Fatalf("finding = %+v; quer location vazio e attribution user", got.Findings[0])
	}
}
