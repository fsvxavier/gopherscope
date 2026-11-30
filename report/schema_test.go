// File schema_test.go freezes the Report JSON schema at version 1 (BE-F4-008, RFC-0011 §5 R1): the full report of goldenReport
// serializes exactly as testdata/schema_v1.golden.json, and the reader refuses every other schema version with a clear error.

package report

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestSchemaV1Golden checks that the schema version is 1 and that the golden report serializes as schema_v1.golden.json. The file
// is a copy frozen at the v1.0.0 release: a change in the JSON fields or names changes this test and must come with a new schema
// version, not with an edit here.
func TestSchemaV1Golden(t *testing.T) {
	if SchemaVersion != 1 {
		t.Fatalf("SchemaVersion = %d, want 1 (v1.0.0 freezes schema 1)", SchemaVersion)
	}
	r := goldenReport()
	if r.SchemaVersion != 1 {
		t.Fatalf("goldenReport().SchemaVersion = %d, want 1", r.SchemaVersion)
	}
	got, err := r.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, got, "", "  "); err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/schema_v1.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), bytes.TrimSpace(want)) {
		t.Fatalf("schema v1 differs from testdata/schema_v1.golden.json\n--- got ---\n%s", buf.String())
	}
}

// TestSchemaReadsOnlyVersion1 checks that Decode accepts version 1 and refuses the others with an error that names the version.
// There is no earlier golden file: schema 1 has been the only one since BE-F0-003, so the test refuses 0 and 2 instead.
func TestSchemaReadsOnlyVersion1(t *testing.T) {
	for _, v := range []string{"0", "2", "99"} {
		_, err := Decode([]byte(`{"schema_version":` + v + `}`))
		if err == nil {
			t.Errorf("Decode(schema_version %s) = nil, want an error", v)
			continue
		}
		if !strings.Contains(err.Error(), "schema_version") {
			t.Errorf("Decode(schema_version %s) error %q does not name schema_version", v, err)
		}
	}
	data, err := os.ReadFile("testdata/schema_v1.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(data); err != nil {
		t.Fatalf("Decode(schema_v1.golden.json) = %v, want nil", err)
	}
}

// schemaV1FullGolden is the file that freezes every optional field of schema 1 (the omitempty tags of finding.go and report.go).
const schemaV1FullGolden = "testdata/schema_v1_full.golden.json"

// optionalKeys are the JSON names that schema_v1.golden.json leaves out, because goldenReport does not fill them (M2 of the
// review of BE-F4-008). Each one must appear in schemaV1FullGolden, so renaming it fails the test.
var optionalKeys = []string{"actor", "error", "flame", "children", "note", "subtype", "suppress_reason", "suppress_rule"}

// goldenReportFull is goldenReport with every optional field filled: the session actor and error, the subtype, the evidence note,
// the flame tree, and the reason and rule of a suppressed finding. It is the second golden report of schema 1.
func goldenReportFull() *Report {
	r := goldenReport()
	r.Session.Actor = "operador-1"
	r.Session.State = StateFailed
	r.Session.Error = "coleta do heap interrompida pelo limite de tempo"
	r.Findings[0].Subtype = "data_structure"
	r.Findings[0].Evidence[0].Note = "fração das amostras de CPU na janela de 30 s"
	r.Suppressed[0].SuppressReason = "trecho fora de escopo para este serviço"
	r.Suppressed[0].SuppressRule = "regra 1: cpu.minor github.com/exemplo/app/pkg."
	r.Profiles[0].Flame = &FlameNode{
		Value: 300,
		Children: []*FlameNode{{
			Function: "github.com/exemplo/app/pkg.Hot", File: "pkg/hot.go", Line: 42, Origin: string(OriginUser), Value: 200,
			Children: []*FlameNode{{Function: "github.com/dep/lib.Do", File: "lib/do.go", Line: 88, Origin: string(OriginDependency), Value: 80}},
		}},
	}
	return r
}

// TestSchemaV1FullGolden checks that goldenReportFull serializes as testdata/schema_v1_full.golden.json, that the file names every
// optional key of optionalKeys, and that Decode reads it back. Run with -update to rewrite the golden file, then review it by hand.
func TestSchemaV1FullGolden(t *testing.T) {
	r := goldenReportFull()
	if err := r.Validate(); err != nil {
		t.Fatalf("goldenReportFull is not a valid report: %v", err)
	}
	got, err := r.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, got, "", "  "); err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(schemaV1FullGolden, append(buf.Bytes(), '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(schemaV1FullGolden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), bytes.TrimSpace(want)) {
		t.Fatalf("schema v1 full differs from %s\n--- got ---\n%s", schemaV1FullGolden, buf.String())
	}
	for _, key := range optionalKeys {
		if !bytes.Contains(want, []byte(`"`+key+`": `)) {
			t.Errorf("%s does not name the optional key %q: renaming it would pass unseen", schemaV1FullGolden, key)
		}
	}
	if _, err := Decode(want); err != nil {
		t.Fatalf("Decode(%s) = %v, want nil", schemaV1FullGolden, err)
	}
}
