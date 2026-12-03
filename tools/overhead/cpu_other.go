//go:build !(linux || darwin)

// File cpu_other.go is the fallback of cpu_unix.go for systems without syscall.Getrusage (Windows, for one): the tool builds and refuses to
// measure, with a clear error, instead of reporting a CPU of zero.

package main

import (
	"errors"
	"time"
)

// cpuSupported always fails here: tools/overhead measures the process CPU with Getrusage, which this system lacks.
func cpuSupported() error {
	return errors.New("tools/overhead mede a CPU com syscall.Getrusage e só roda em Linux e macOS")
}

// cpuTime is never used here, because run stops at cpuSupported; it returns 0.
func cpuTime() time.Duration { return 0 }
