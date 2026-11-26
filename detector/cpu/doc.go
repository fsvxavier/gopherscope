// File doc.go holds the package comment of detector/cpu.

// Package cpu is the detection stage (stage 3) for the CPU area of the problem catalog (PRJ-04 §3). Rules are specified in RFC-0004, thresholds follow ADR-0013, and the package layout follows ADR-0017 §6.
//
// The package holds these codes, each with its rule in RFC-0004 §5 and its guide in Arch/Runbooks/Backend:
//
//   - cpu.hot_path: a user function, or a user location in low-level runtime work, with a large share of the CPU (RFC-0004 §5 R1; cpu-hot-path).
//   - cpu.busy_loop: a user loop that keeps one core busy in a shallow, constant stack with no wait (RFC-0004 §5 R6; cpu-busy-loop).
//   - cpu.serialization: a user site whose samples are in a serialization library, such as encoding/json or reflect (RFC-0004 §5 R2;
//     cpu-serialization).
//   - cpu.regex_compile: a user site whose samples compile a regular expression (RFC-0004 §5 R3; cpu-regex-compile). Under warm-up it
//     reports the warmup subtype with low confidence (R11).
//   - cpu.logging: a user site whose samples are in a log package or a known logging library (RFC-0004 §5 R5; cpu-logging).
//   - cpu.gc_pressure: the collector and allocation take a large share of the CPU, reported for the process with no primary location
//     and the user sites that allocate most as evidence (RFC-0004 §5 R4; cpu-gc-pressure).
//
// The order in which the rules charge samples is RFC-0004 §5 R7 (Order); the category rules are in category.go, the collector rule in
// gc.go, and their catalogs in detector/symbols.go.
package cpu
