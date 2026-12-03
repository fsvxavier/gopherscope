// File doc.go holds the package comment of the mutex-hot sample.

// Package mutexhot is the sample of the conc.mutex_contention case: sixteen goroutines take one mutex and sleep while they hold it, so
// they queue behind each other and the wait is charged to the Unlock that ends the critical section. Its corrected version sleeps
// outside the lock (RFC-0006 §9 T5; PRJ-08 §3). It is internal to the module (ADR-0017).
package mutexhot
