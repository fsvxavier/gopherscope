// File errors.go holds the sentinel errors of the public API (RFC-0001 §4.1). Every error the API returns wraps one of them or the
// sentinel of the layer below, so callers test them with errors.Is (RFC-0001 §5 R3).

package gopherscope

import (
	"errors"

	"github.com/fsvxavier/gopherscope/collector"
)

// ErrBusy is returned by Run when a session is already running in the process. It is the sentinel of the collector, so
// errors.Is works from either package (RFC-0002 §5 R8).
var ErrBusy = collector.ErrBusy

// ErrNoProfiles is returned by Analyze when it is given no profile to read.
var ErrNoProfiles = errors.New("gopherscope: no profiles to analyze")
