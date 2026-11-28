//go:build integration

// File exemplar_integration_test.go runs the hotpath cobaia live with two groups of goroutines labelled by trace_id and checks that the
// finding cpu.hot_path carries the exemplars, the heavy group first (RFC-0014 §5 R10, R13, §9 T6; PRJ-08 §3). It runs with -tags=integration.

package gopherscope

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/internal/testprog"
	"github.com/fsvxavier/gopherscope/internal/testprog/hotpath"
)

// hotpathTrace is the hotpath cobaia with two trace_id groups: "heavy" has four goroutines and "light" has one, so heavy takes about four
// times the CPU of light. Each group runs in its own goroutines, never in a closure that would put a frame of this package in the stacks.
func init() {
	testprog.Register(testprog.Program{
		Name: "hotpath-trace",
		Run: func(ctx context.Context) {
			var wg sync.WaitGroup
			for id, n := range map[string]int{"heavy": 4, "light": 1} {
				wg.Add(1)
				go func() {
					defer wg.Done()
					hotpath.RunLabeled(ctx, "trace_id", id, n)
				}()
			}
			wg.Wait()
		},
		Source: "internal/testprog/hotpath/main.go",
	})
}

// TestExemplarsIntegration (T6): the cpu.hot_path finding of the cobaia lists trace_id=heavy first, with a larger share than light.
func TestExemplarsIntegration(t *testing.T) {
	s, err := New(WithThresholds(liveThresholds), WithUserPackages("github.com/fsvxavier/gopherscope/internal/testprog"))
	if err != nil {
		t.Fatal(err)
	}
	p, _ := testprog.Get("hotpath-trace")
	r, err := s.Analyze(context.Background(), testprog.Collect(t, p, false, testprog.Capture{Kinds: liveCapture.Kinds, Window: time.Second}))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	for _, f := range r.Findings {
		if f.Code != "cpu.hot_path" {
			continue
		}
		if len(f.Exemplars) == 0 {
			t.Fatalf("cpu.hot_path has no exemplars: %+v", f)
		}
		first := f.Exemplars[0]
		if first.Label != "trace_id" || first.Value != "heavy" {
			t.Fatalf("Exemplars[0] = %+v, want trace_id=heavy; all = %+v", first, f.Exemplars)
		}
		for _, e := range f.Exemplars[1:] {
			if e.Share > first.Share {
				t.Errorf("exemplar %+v has a larger share than the first %+v", e, first)
			}
		}
		return
	}
	t.Fatalf("no cpu.hot_path finding; codes = %v", codesOf(r.Findings))
}
