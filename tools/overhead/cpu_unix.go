//go:build linux || darwin

// File cpu_unix.go reads the process CPU time with syscall.Getrusage, which exists on Linux and macOS.

package main

import (
	"syscall"
	"time"
)

// cpuSupported reports whether the CPU time of the process can be read; it always can on Linux and macOS.
func cpuSupported() error { return nil }

// cpuTime returns the CPU time of the process, user and system together, over all its threads. A failed Getrusage returns 0.
func cpuTime() time.Duration {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return 0
	}
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}
