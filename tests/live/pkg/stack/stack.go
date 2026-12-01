// File stack.go starts and stops the local stack of RFC-0017 (examples/dashboards/compose.yaml) with the compose module of
// testcontainers-go, the only file of the live tests that imports it (AGENTS.md §3). The API endpoints are fixed by the compose file, so
// the rest of the package reaches them on 127.0.0.1 through client.go.

// Package stack runs the local observability stack of RFC-0017 for the live tests of the dashboards: Prometheus, Loki, Tempo, the
// OpenTelemetry Collector and Grafana, all published on 127.0.0.1 with no credentials (RFC-0017 §7, ADR-0022 items 2, 8, 9).
package stack

import (
	"context"
	"fmt"
	"os"

	"github.com/testcontainers/testcontainers-go/modules/compose"
)

// Stack is a running compose project. Down removes it with its volumes.
type Stack struct {
	dc *compose.DockerCompose
}

// Up starts the services of composeFile and waits until the ones with a healthcheck are healthy. It returns an error, and no stack, when
// the file cannot be read or a service does not start; the containers already started are removed first. Loki has no healthcheck in the
// compose file, so Up does not wait for its /ready: the caller polls it (Client.LokiReady).
func Up(ctx context.Context, composeFile string) (*Stack, error) {
	if _, err := os.Stat(composeFile); err != nil {
		return nil, fmt.Errorf("stack: %w", err)
	}
	dc, err := compose.NewDockerComposeWith(compose.WithStackFiles(composeFile))
	if err != nil {
		return nil, fmt.Errorf("stack: %w", err)
	}
	if err := dc.Up(ctx, compose.Wait(true)); err != nil {
		_ = dc.Down(ctx, compose.RemoveOrphans(true), compose.RemoveVolumes(true))
		_ = dc.Close()
		return nil, fmt.Errorf("stack: subir: %w", err)
	}
	return &Stack{dc: dc}, nil
}

// Down removes the containers, the networks and the volumes of the stack (ADR-0022 item 9: the teardown runs even when a test failed).
func (s *Stack) Down(ctx context.Context) error {
	if err := s.dc.Down(ctx, compose.RemoveOrphans(true), compose.RemoveVolumes(true)); err != nil {
		return fmt.Errorf("stack: derrubar: %w", err)
	}
	return s.dc.Close()
}
