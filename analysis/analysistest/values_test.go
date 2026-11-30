// File values_test.go checks that Multi encodes the values of each sample under their names, so that analysis.Load reads them back.

package analysistest

import (
	"testing"
	"time"

	"github.com/fsvxavier/gopherscope/analysis"
	"github.com/fsvxavier/gopherscope/report"
)

// TestMultiKeepsEachValue loads a two-value profile and reads its delay and contentions by name.
func TestMultiKeepsEachValue(t *testing.T) {
	in := Multi("mutex", report.KindMutex,
		[]ValueType{{Name: "contentions", Unit: "count"}, {Name: "delay", Unit: "nanoseconds"}},
		Values{Stack: []Frame{{Function: "sync.(*Mutex).Unlock", File: "/usr/local/go/src/sync/mutex.go", Line: 221}}, Values: []int64{400, 8e9}},
	)
	in.TakenAt = time.Unix(0, 0)
	b, err := analysis.Load([]analysis.Input{in}, analysis.Meta{Uptime: time.Hour}, analysis.Options{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	v, ok := b.View(report.KindMutex)
	if !ok {
		t.Fatal("no mutex view")
	}
	all := v.Match(func(analysis.StackSample) bool { return true })
	delay, err := v.ByUserFrame("delay", all)
	if err != nil {
		t.Fatalf("ByUserFrame(delay): %v", err)
	}
	if len(delay) != 1 || delay[0].Value != 8e9 {
		t.Fatalf("delay = %+v, want one site with 8e9", delay)
	}
	contentions, err := v.ByUserFrame("contentions", all)
	if err != nil {
		t.Fatalf("ByUserFrame(contentions): %v", err)
	}
	if len(contentions) != 1 || contentions[0].Value != 400 {
		t.Fatalf("contentions = %+v, want one site with 400", contentions)
	}
}

// TestMultiPanicsOnShortSample checks that a sample with fewer values than types is a programming error of the test.
func TestMultiPanicsOnShortSample(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Multi did not panic on a sample with one value for two types")
		}
	}()
	Multi("mutex", report.KindMutex, []ValueType{{Name: "contentions", Unit: "count"}, {Name: "delay", Unit: "nanoseconds"}},
		Values{Stack: []Frame{{Function: "a.F", File: "a.go", Line: 1}}, Values: []int64{1}})
}
