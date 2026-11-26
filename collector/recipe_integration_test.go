//go:build integration

// File recipe_integration_test.go runs the full recipe against the real runtime with a one-second window and gap (RFC-0002 §9 T8).

package collector

import (
	"context"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/report"
)

// TestFullIntegration checks that Named("full") with a 1 s window and gap returns every kind: two heap and two goroutine snapshots,
// one cpu, two block and two mutex each from the window, and trace Skipped (RFC-0002 §9 T8).
func TestFullIntegration(t *testing.T) {
	rc, ok := Named("full")
	if !ok {
		t.Fatal("Named(full) ok = false")
	}
	rc.Window = time.Second
	rc.PairGap = time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	raws, err := New().Collect(ctx, rc)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	count := map[Kind]int{}
	for _, r := range raws {
		count[r.Kind]++
		if r.Skipped != "" && r.Kind != report.KindTrace && r.Kind != report.KindGoroutineLeak {
			t.Fatalf("%s skipped: %s", r.Kind, r.Skipped)
		}
	}
	want := map[Kind]int{report.KindCPU: 1, report.KindHeap: 2, report.KindAllocs: 1, report.KindBlock: 2, report.KindMutex: 2,
		report.KindGoroutine: 2, report.KindThreadCreate: 1, report.KindGoroutineLeak: 1, report.KindTrace: 1}
	for k, n := range want {
		if count[k] != n {
			t.Fatalf("%s: %d raws, want %d (all: %v)", k, count[k], n, count)
		}
	}
	last := raws[len(raws)-1]
	if last.Kind != report.KindGoroutineLeak && last.Kind != report.KindTrace {
		t.Fatalf("last raw is %s, want goroutineleak (or trace, which follows it in the plan)", last.Kind)
	}
}
