// File doc.go declares the package of the live tests of the dashboards (RFC-0017 §9 T9 to T14). The tests run with the tag live, against
// the stack of examples/dashboards/compose.yaml, and reach the backends only through tests/live/pkg/stack (AGENTS.md §3).

// Package dashboards proves, against the real backends, that every panel of the six dashboards receives data (RFC-0017 §9 T9 to T14).
// The make target live-dashboards starts the stack (cmd/up), keeps the synthetic feed running in the background (cmd/feed) and removes the
// stack at the end (cmd/down); the tests only read the backends, repeating each query until its deadline.
package dashboards
