// File main.go holds the readall sample: the defective version reads a 16 MiB file whole with os.ReadFile on every round, which makes one
// allocation of the file's size; the corrected version streams the same file with io.Copy to io.Discard, which keeps no copy (PRJ-08 §3).
// io.ReadAll grows its buffer in steps, so its average object is not stable in a 1,5 s window under -race; os.ReadFile gives one object
// of the file's size (RFC-0005 §10.1, 2026-11-26).

package readall

import (
	"context"
	"io"
	"os"

	"github.com/fsvxavier/gopherscope/internal/testprog"
)

// size is the length of the file of each round.
const size = 16 << 20

// Sink keeps the last count alive, so the compiler cannot drop the read.
var Sink int

// prepare writes the file that the rounds read, and returns its name; the caller removes it.
func prepare() (string, error) {
	f, err := os.CreateTemp("", "gopherscope-readall-*")
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(make([]byte, size)); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// run is the defective version: each round holds the whole file in memory.
func run(ctx context.Context) {
	name, err := prepare()
	if err != nil {
		return
	}
	defer func() { _ = os.Remove(name) }()
	for ctx.Err() == nil {
		b, err := os.ReadFile(name) // gopherscope:expect mem.read_all
		if err != nil {
			return
		}
		Sink = len(b)
	}
}

// fixed is the corrected version: each round streams the file, so only a small buffer is in use at a time.
func fixed(ctx context.Context) {
	name, err := prepare()
	if err != nil {
		return
	}
	defer func() { _ = os.Remove(name) }()
	for ctx.Err() == nil {
		f, err := os.Open(name)
		if err != nil {
			return
		}
		n, err := io.Copy(io.Discard, f)
		_ = f.Close()
		if err != nil {
			return
		}
		Sink = int(n)
	}
}

func init() {
	testprog.Register(testprog.Program{
		Name:   "readall",
		Run:    run,
		Fixed:  fixed,
		Source: "internal/testprog/readall/main.go",
	})
}
