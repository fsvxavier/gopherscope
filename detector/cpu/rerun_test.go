// File rerun_test.go proves that Run is repeatable over one bundle (R7 claims must not leak between runs).

package cpu

import (
	"context"
	"testing"

	"github.com/fsvxavier/gopherscope/detector"
)

// TestRunTwiceSameBundle: two Run calls over the same bundle give the same findings; the claims of the first run must not hide
// cpu.busy_loop in the second.
func TestRunTwiceSameBundle(t *testing.T) {
	b := bundle(t, spinOn(9.5e9), stdJSON(5e8))
	ds := []detector.Detector{hotPath{}, busyLoop{}}
	var counts []int
	for i := 0; i < 2; i++ {
		fs, _, err := detector.Run(context.Background(), ds, b, detector.DefaultThresholds())
		if err != nil {
			t.Fatal(err)
		}
		counts = append(counts, len(fs))
	}
	if counts[0] != counts[1] {
		t.Fatalf("achados por rodada = %v; quer rodadas iguais", counts)
	}
}
