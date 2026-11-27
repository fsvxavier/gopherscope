// File service.go declares the Service port that runs one collection session, with the metadata it receives and the result it
// returns (RFC-0009 §10.1). The HTTP layer depends on this port, not on the root package.

package httpapi

import (
	"context"

	"github.com/fsvxavier/gopherscope/collector"
	"github.com/fsvxavier/gopherscope/report"
)

// Service runs one collection session of recipe and analyses it. The runner calls it in the session goroutine with a context
// that has a deadline and is cancelled by Cancel; the context does not come from the HTTP request (RFC-0009 §5 R2).
type Service interface {
	Session(ctx context.Context, recipe collector.Recipe, meta Meta) Result
}

// Meta identifies a session: its ID, who started it (Actor, empty when no authorizer informs it) and what started it (Trigger,
// one of manual, auto or cli in DER-02 §2).
type Meta struct {
	ID      string
	Actor   string
	Trigger string
}

// Result is what a session produced. Raw holds the profiles collected even when Err is set, so a failed session keeps them
// (BE-F2-001 acceptance).
type Result struct {
	Report *report.Report
	Raw    []collector.Raw
	Err    error
}
