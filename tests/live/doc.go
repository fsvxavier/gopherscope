// File doc.go holds the package comment of the live module: the live tests of RFC-0007 §9 against real servers in Docker (ADR-0022).

// Package live runs the I/O samples of the test bench against a real Postgres and a real slow HTTP server, in Docker containers started
// by the harness in pkg/ctr. The tests carry the build tag live, so that make test and make integration never start a container; make
// live runs them (see README.md and ADR-0022).
package live
