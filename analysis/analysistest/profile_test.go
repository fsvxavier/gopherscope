// File profile_test.go checks that the synthetic profiles load through analysis.Load with the values the fixture gives, so the
// detector tests can rely on them.

package analysistest

import (
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
)

// TestCPULoads checks the count and the cpu value of two samples, and that the stack keeps the leaf first.
func TestCPULoads(t *testing.T) {
	in := CPU("svc",
		Sample{Stack: []Frame{{Function: "main.spin", File: "main.go", Line: 10}, {Function: "main.main", File: "main.go", Line: 3}}, Value: 2e9},
		Sample{Stack: []Frame{{Function: "main.idle", File: "main.go", Line: 7}}, Value: 1e9},
	)
	b, err := analysis.Load([]analysis.Input{in}, analysis.Meta{Uptime: time.Hour}, analysis.Options{MainModule: "example.com/svc"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	v, ok := b.View(report.KindCPU)
	if !ok {
		t.Fatal("sem perfil de cpu")
	}
	if total, err := v.Total("cpu"); err != nil || total != 3e9 {
		t.Fatalf("Total(cpu) = %d, %v; quer 3e9", total, err)
	}
	if count, err := v.Total("samples"); err != nil || count != 2 {
		t.Fatalf("Total(samples) = %d, %v; quer 2", count, err)
	}
	top, err := v.TopFlat("cpu", 1)
	if err != nil || len(top) != 1 || top[0].Function != "main.spin" {
		t.Fatalf("TopFlat = %+v, %v; quer main.spin primeiro", top, err)
	}
}
