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

// BenchmarkSummarizeMegabyte summarizes the two recorded traces of 1 MB or more of go1.27 that detector/rt keeps: serial (1.39 MB) and
// gcheavy (1.80 MB). BenchmarkSummarize reads a 68 KB trace; these are the megabyte scale of PRJ-09 §2 (BE-F4-008).
func BenchmarkSummarizeMegabyte(b *testing.B) {
	for _, name := range []string{"serial.trace", "gcheavy.trace"} {
		data, err := os.ReadFile(filepath.Join("..", "detector", "rt", "testdata", "recorded", "go1.27", name))
		if err != nil {
			b.Fatal(err)
		}
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Summarize(context.Background(), bytes.NewReader(data)); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
