// File tracex_benchmark_test.go measures Summarize over a recorded execution trace (PRJ-08 §5, PRJ-09 §2). The bytes are read before the
// loop; SetBytes turns the timing into MB/s.

package tracex

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

// BenchmarkSummarize summarizes the recorded trace mutex-hot (go1.27).
func BenchmarkSummarize(b *testing.B) {
	data, err := os.ReadFile(filepath.Join("testdata", "go1.27", "mutex-hot.trace"))
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Summarize(context.Background(), bytes.NewReader(data)); err != nil {
			b.Fatal(err)
		}
	}
}
