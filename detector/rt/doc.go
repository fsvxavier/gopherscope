// File doc.go holds the package comment of detector/rt.

// Package rt is the detection stage (stage 3) for the runtime area of the problem catalog (PRJ-04 §3.3 and §3.5). It reads the
// execution trace of a session through Bundle.Trace, which tracex summarizes (RFC-0008 §4.1), and it holds three rules:
//
//   - rt.gc_latency (gc.go): the share of the time in collection and in mark assists, RFC-0008 §5 R1.
//   - rt.sched_latency (sched.go): the 99th percentile of the wait for a processor, RFC-0008 §5 R2.
//   - conc.low_parallelism (parallel.go): the low use of the processors with a user synchronization point that holds the wait,
//     RFC-0008 §5 R3.
//
// The thresholds follow ADR-0013 and are declared in thresholds.go. Rules are specified in RFC-0008; the runbooks are
// rt-gc-latency, rt-sched-latency and conc-low-parallelism in Arch/Runbooks/Backend. The package layout follows ADR-0017 §6.
package rt
