// File main.go is the start of the live run of the dashboards: it starts the stack of examples/dashboards/compose.yaml, waits for Loki and
// runs the two commands that send telemetry (RFC-0017 §9 T13 and T14). The synthetic feed (T9) is cmd/feed, which the make target starts
// after this program. It exits with 0 when the stack is ready, 2 only when Docker does not answer and LIVE_REQUIRED is not set (the tests then skip
// with the reason), and 1 otherwise. The make target live-dashboards runs the tests between this program and cmd/down, which removes the
// stack in every case.

// Command up starts the stack of the live dashboards test and runs the two example commands, for make live-dashboards.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/fsvxavier/gopherscope/tests/live/dashboards/feed"
	"github.com/fsvxavier/gopherscope/tests/live/pkg/stack"
)

// composeFile is the compose file of RFC-0017 §4.4, relative to tests/live, the directory the make target runs from.
const composeFile = "../../examples/dashboards/compose.yaml"

// startupDeadline bounds the start of the stack and the wait for Loki (about 100 s in the worst case, RFC-0017 §10.1 2026-11-30).
const startupDeadline = 300 * time.Second

// commandsDeadline bounds the two commands. It has its own deadline, so a slow start does not take their time.
const commandsDeadline = 120 * time.Second

// Exit codes of the program, read by the make target.
const (
	exitReady   = 0
	exitFailed  = 1
	exitSkipped = 2
)

func main() {
	os.Exit(run())
}

// run starts the stack and runs the commands; it returns the exit code.
func run() int {
	file, err := filepath.Abs(composeFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "live: "+err.Error())
		return exitFailed
	}
	ctx, cancel := context.WithTimeout(context.Background(), startupDeadline)
	defer cancel()
	if _, err := stack.Up(ctx, file); err != nil {
		if !errors.Is(err, stack.ErrNoDocker) {
			// The stack did not start (a deadline, an image, a port): that is a failure, never a skip. Up has removed what it started.
			fmt.Fprintln(os.Stderr, "live: a stack não subiu: "+err.Error())
			return exitFailed
		}
		if os.Getenv("LIVE_REQUIRED") == "1" {
			fmt.Fprintln(os.Stderr, "LIVE_REQUIRED=1: Docker indisponível: "+err.Error())
			return exitFailed
		}
		fmt.Fprintln(os.Stderr, "live: Docker indisponível, os testes pulam: "+err.Error())
		return exitSkipped
	}
	// The stack runs from here: the make target removes it whatever happens next (cmd/down).
	if err := waitLoki(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "live: Loki não ficou pronto: "+err.Error())
		return exitFailed
	}
	cctx, ccancel := context.WithTimeout(context.Background(), commandsDeadline)
	defer ccancel()
	ctx = cctx
	for _, bin := range []string{"../../bin/examples/otel", "../../bin/examples/otel-demo"} {
		if err := runCommand(ctx, bin); err != nil {
			fmt.Fprintln(os.Stderr, "live: "+err.Error())
			return exitFailed
		}
	}
	fmt.Fprintln(os.Stderr, "live: stack pronta, comandos enviados")
	return exitReady
}

// runCommand runs the binary bin with -otlp to the collector and returns an error when it does not exit 0 (RFC-0017 T13, T14).
func runCommand(ctx context.Context, bin string) error {
	abs, err := filepath.Abs(bin)
	if err != nil {
		return err
	}
	if _, err := os.Stat(abs); err != nil {
		return fmt.Errorf("falta o binário %s: rode make examples antes: %w", bin, err)
	}
	out, err := exec.CommandContext(ctx, abs, "-otlp", feed.OTLPEndpoint).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s -otlp %s: %w\n%s", bin, feed.OTLPEndpoint, err, out)
	}
	return nil
}

// waitLoki polls GET /ready of Loki until it answers 200 or ctx ends. It is a readiness poll, not a sleep: Loki has no healthcheck in the
// compose file (RFC-0017 §10.1, 2026-11-30).
func waitLoki(ctx context.Context) error {
	client := stack.NewClient()
	return stack.Poll(ctx, func() (bool, error) {
		status, err := client.LokiReady(ctx)
		return err == nil && status == 200, nil
	})
}
