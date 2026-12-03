// File doc.go holds the package comment of tools/overhead.

// Package main is the overhead measurement of PRJ-09 §2 (BE-F4-005). It runs a reference service in process under a fixed request rate,
// measures the process CPU, the request latency and the heap without a session and with a session of each recipe and of each profile,
// and writes the result as JSON and as a Markdown table. Its method and limits are in docs/overhead.md. It uses only the standard library
// and the root module, and it reads the process CPU with syscall.Getrusage, so it measures on Linux and macOS only (elsewhere it builds and stops with an error).
//
// Usage:
//
//	go run ./tools/overhead -duration 60s -run r1 -phases cpu,heap -out r1-A.json   # one batch of phases
//	go run ./tools/overhead -merge r1-A.json,r2-A.json,r3-A.json -out overhead.json  # median of the runs
package main
