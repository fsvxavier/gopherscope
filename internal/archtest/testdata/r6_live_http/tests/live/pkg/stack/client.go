// File client.go is the allowed side of the fixture: the HTTP client of the live tests lives in a wrapper under tests/live/pkg/, which r6
// must accept (ADR-0022; AGENTS.md §3).

package stack

import "net/http"

var client = &http.Client{}

var _ = client
