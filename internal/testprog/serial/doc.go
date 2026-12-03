// File doc.go holds the package comment of the serial sample.

// Package serial is the sample of conc.low_parallelism (RFC-0008 §9 T3): sixteen workers whose parallel work sits behind one global lock,
// so the processors stay idle while the workers queue on it. Its corrected version gives each worker its own lock.
package serial
