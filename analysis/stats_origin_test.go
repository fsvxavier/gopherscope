// File stats_origin_test.go checks that the top tables carry the origin of each function (RFC-0010 §5 R5), as the frames
// of a loaded profile give it (RFC-0003 §5 R2).

package analysis

import (
	"testing"

	"github.com/fsvxavier/gopherscope/report"
)

// TestTopOrigin loads one sample whose leaf is user code and whose caller is the runtime, and checks that each row of
// the flat and cumulative tables carries the origin of its function.
func TestTopOrigin(t *testing.T) {
	data := buildProfile(t, [][2]string{{"samples", "count"}}, []sampleSpec{
		{stack: []string{"example.com/app/pkg.Hot", "runtime.main"}, vals: []int64{4}},
	})
	b, err := Load([]Input{{Kind: report.KindCPU, Data: data}}, Meta{}, Options{MainModule: "example.com/app"})
	if err != nil {
		t.Fatal(err)
	}
	v, found := b.View(report.KindCPU)
	if !found {
		t.Fatal("no cpu view")
	}
	wantFlat := []report.FuncStat{{Function: "example.com/app/pkg.Hot", Value: 4, Origin: report.OriginUser}}
	if got := ok(v.TopFlat("samples", 5)); !sameRows(got, wantFlat) {
		t.Errorf("TopFlat = %v; quer %v", got, wantFlat)
	}
	wantCum := []report.FuncStat{
		{Function: "example.com/app/pkg.Hot", Value: 4, Origin: report.OriginUser},
		{Function: "runtime.main", Value: 4, Origin: report.OriginRuntime},
	}
	if got := ok(v.TopCum("samples", 5)); !sameRows(got, wantCum) {
		t.Errorf("TopCum = %v; quer %v", got, wantCum)
	}
}
