// File main.go removes the stack that cmd/up started: its containers, networks and volumes (ADR-0022 item 9). The make target runs it after
// the tests whatever their result, so no container of the live run stays on the host.

// Command down removes the stack that cmd/up started, for make live-dashboards.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/fsvxavier/gopherscope/tests/live/pkg/stack"
)

// composeFile is the compose file of RFC-0017 §4.4, relative to tests/live.
const composeFile = "../../examples/dashboards/compose.yaml"

func main() {
	file, err := filepath.Abs(composeFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "live: "+err.Error())
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	if err := stack.Available(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "live: nada a remover: "+err.Error())
		return
	}
	if err := stack.Remove(ctx, file); err != nil {
		if errors.Is(err, stack.ErrNoDocker) {
			fmt.Fprintln(os.Stderr, "live: nada a remover: "+err.Error())
			return
		}
		fmt.Fprintln(os.Stderr, "live: derrubar a stack: "+err.Error())
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, "live: stack removida")
}
