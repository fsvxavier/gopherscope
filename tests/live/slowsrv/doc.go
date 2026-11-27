// File doc.go holds the package comment of slowsrv, the slow HTTP server of the live tests.

// Command slowsrv is the slow HTTP server of the live tests: it answers each request after the delay of its query (?delay=<duration>),
// capped at 10 s, and runs in the container built from this directory's Dockerfile (ADR-0022 item 5).
package main
