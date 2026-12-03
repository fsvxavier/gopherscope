// File recorded_test.go checks TopFlat and TopCum of the recorded fixtures against the go tool pprof output annotated next to them.

package analysis

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// annotatedRow is one row of a go tool pprof -top table: the flat and cumulative values in raw units and the function.
type annotatedRow struct {
	flat, cum int64
	function  string
}

// readAnnotated parses <fixture>.top.txt: the first table after a "-top" header is the flat table, and the one after a "-cum" header is the cumulative table.
// Only rows of six fields whose second field is a percentage are read, so headers and summary lines are skipped.
func readAnnotated(t *testing.T, path string) (flat, cum []annotatedRow) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows *[]annotatedRow
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "# ") {
			rows = &flat
			if strings.Contains(line, " -cum ") {
				rows = &cum
			}
			continue
		}
		f := strings.Fields(line)
		if rows == nil || len(f) != 6 || !strings.HasSuffix(f[1], "%") {
			continue
		}
		*rows = append(*rows, annotatedRow{flat: raw(t, f[0]), cum: raw(t, f[3]), function: f[5]})
	}
	return flat, cum
}

// raw parses a value of pprof output in raw units, such as 580000000ns or 25174269B.
func raw(t *testing.T, s string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(strings.TrimRight(s, "nsB"), 10, 64)
	if err != nil {
		t.Fatalf("valor %q: %v", s, err)
	}
	return n
}

// TestRecordedTop checks the first five rows of TopFlat and TopCum of each recorded profile, with their values in raw units, against the annotated pprof output.
// The annotated commands are the first line of each section of the .top.txt file.
func TestRecordedTop(t *testing.T) {
	cases := []struct {
		file, value string
		kind        report.Kind
	}{
		{"cpu.go1.27.pprof", "cpu", report.KindCPU},
		{"heap.go1.27.pprof", "inuse_space", report.KindHeap},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", c.file))
			if err != nil {
				t.Fatal(err)
			}
			v, err := parse(Input{Kind: c.kind, Data: data})
			if err != nil {
				t.Fatal(err)
			}
			wantFlat, wantCum := readAnnotated(t, filepath.Join("testdata", c.file+".top.txt"))
			if len(wantFlat) != 5 || len(wantCum) != 5 {
				t.Fatalf("anotação com %d e %d linhas; quer 5 e 5", len(wantFlat), len(wantCum))
			}
			gotFlat := ok(v.TopFlat(c.value, 5))
			gotCum := ok(v.TopCum(c.value, 5))
			if len(gotFlat) != 5 || len(gotCum) != 5 {
				t.Fatalf("TopFlat e TopCum com %d e %d linhas; quer 5 e 5", len(gotFlat), len(gotCum))
			}
			for i := range wantFlat {
				if gotFlat[i].Function != wantFlat[i].function || gotFlat[i].Value != wantFlat[i].flat {
					t.Errorf("TopFlat[%d] = %s %d; pprof %s %d", i, gotFlat[i].Function, gotFlat[i].Value, wantFlat[i].function, wantFlat[i].flat)
				}
				if gotCum[i].Function != wantCum[i].function || gotCum[i].Value != wantCum[i].cum {
					t.Errorf("TopCum[%d] = %s %d; pprof %s %d", i, gotCum[i].Function, gotCum[i].Value, wantCum[i].function, wantCum[i].cum)
				}
			}
		})
	}
}
