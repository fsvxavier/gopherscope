// File decide_test.go holds the table of decide, the pure rule that turns a failed start of the live containers into a skip or a
// failure (ADR-0022 item 8). The table is the whole contract: no container is started here.

package ctr

import (
	"errors"
	"strings"
	"testing"
)

// TestDecide covers the three cases of ADR-0022 item 8: no error, an error without LIVE_REQUIRED (skip with the reason), and an error
// with LIVE_REQUIRED (no skip, and a message for the failure).
func TestDecide(t *testing.T) {
	errDocker := errors.New("docker socket missing")
	tests := []struct {
		name     string
		startErr error
		required bool
		wantSkip bool
		wantMsg  string
	}{
		{name: "sem erro, sem exigência", startErr: nil, required: false, wantSkip: false, wantMsg: ""},
		{name: "sem erro, com exigência", startErr: nil, required: true, wantSkip: false, wantMsg: ""},
		{name: "erro sem exigência pula", startErr: errDocker, required: false, wantSkip: true, wantMsg: "Docker indisponível: docker socket missing"},
		{name: "erro com exigência falha", startErr: errDocker, required: true, wantSkip: false, wantMsg: "LIVE_REQUIRED=1: Docker indisponível: docker socket missing"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			skip, msg := decide(tc.startErr, tc.required)
			if skip != tc.wantSkip {
				t.Errorf("skip = %v, want %v", skip, tc.wantSkip)
			}
			if msg != tc.wantMsg {
				t.Errorf("msg = %q, want %q", msg, tc.wantMsg)
			}
			if tc.startErr != nil && !strings.Contains(msg, "Docker indisponível") {
				t.Errorf("msg %q must name the cause", msg)
			}
		})
	}
}
