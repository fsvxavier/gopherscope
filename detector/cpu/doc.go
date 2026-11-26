// File doc.go holds the package comment of detector/cpu.

// Package cpu is the detection stage (stage 3) for the CPU area of the problem catalog (PRJ-04 §3). Rules are specified in RFC-0004, thresholds follow ADR-0013, and the package layout follows ADR-0017 §6.
//
// The package holds these codes, each with its rule in RFC-0004 §5 and its guide in Arch/Runbooks/Backend:
//
//   - cpu.hot_path: a user function, or a user location in low-level runtime work, with a large share of the CPU (RFC-0004 §5 R1; cpu-hot-path).
//   - cpu.busy_loop: a user loop that keeps one core busy in a shallow, constant stack with no wait (RFC-0004 §5 R6; cpu-busy-loop).
package cpu
