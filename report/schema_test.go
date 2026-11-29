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
