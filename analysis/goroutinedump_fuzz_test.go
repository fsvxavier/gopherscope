// File goroutinedump_fuzz_test.go fuzzes ParseGoroutineDump: any input must give no panic, and the goroutines plus the unparsed lines never
// pass the number of lines of the input (RFC-0006 §9 T7; PRJ-08 §3).

package analysis

import (
	"os"
	"strings"
	"testing"
)

// FuzzParseGoroutineDump checks ParseGoroutineDump on the recorded dumps, on truncated copies of them, and on any input the fuzzer makes.
func FuzzParseGoroutineDump(f *testing.F) {
	for _, name := range []string{"dump-go1.26.txt", "dump-go1.27.txt"} {
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
		f.Add(b[:len(b)/2])
		f.Add(b[:len(b)/3])
	}
	f.Add([]byte(""))
	f.Add([]byte("goroutine 1 [running]:\n\tmain.a()\n\t\t\n"))
	f.Fuzz(func(t *testing.T, text []byte) {
		d, err := ParseGoroutineDump(text)
		if err != nil {
			t.Fatalf("err = %v; want nil", err)
		}
		lines := strings.Count(string(text), "\n") + 1
		if n := len(d.Goroutines) + d.Unparsed; n > lines || d.Unparsed < 0 {
			t.Fatalf("goroutines %d + unparsed %d = %d, more than the %d lines of the input", len(d.Goroutines), d.Unparsed, n, lines)
		}
		for _, g := range d.Goroutines {
			if g.State == "" {
				t.Fatalf("goroutine %d has an empty state", g.ID)
			}
		}
		d.Groups()
	})
}
