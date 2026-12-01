// File stack.go starts and stops the local stack of RFC-0017 (examples/dashboards/compose.yaml) with the compose module of
// testcontainers-go, the only file of the live tests that imports it (AGENTS.md §3). The project has a fixed name, so a process can
// remove the stack that another process started (cmd/down). The API endpoints are fixed by the compose file, so the rest of the package
// reaches them on 127.0.0.1 through client.go.

// Package stack runs the local observability stack of RFC-0017 for the live tests of the dashboards: Prometheus, Loki, Tempo, the
// OpenTelemetry Collector and Grafana, all published on 127.0.0.1 with no credentials (RFC-0017 §7, ADR-0022 items 2, 8, 9).
package stack

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/moby/moby/client"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/compose"
)

// ProjectName is the name of the compose project of the live stack. It is fixed so that cmd/down removes the project that cmd/up started,
// and it does not clash with a stack started by hand (docker compose -p gs-f5-008).
const ProjectName = "gs-f5-008-live"

// Stack is a running compose project. Down removes it with its volumes.
type Stack struct {
	dc *compose.DockerCompose
}

// newCompose returns the compose project of composeFile with ProjectName. It fails before any container starts when the file does not
// exist.
func newCompose(composeFile string) (*compose.DockerCompose, error) {
	if _, err := os.Stat(composeFile); err != nil {
		return nil, fmt.Errorf("stack: %w", err)
	}
	dc, err := compose.NewDockerComposeWith(compose.WithStackFiles(composeFile), compose.StackIdentifier(ProjectName))
	if err != nil {
		return nil, fmt.Errorf("stack: %w", err)
	}
	return dc, nil
}

// Up starts the services of composeFile and waits until the ones with a healthcheck are healthy. It returns an error, and no stack, when
// the file cannot be read, Docker does not answer (the error wraps ErrNoDocker) or a service does not start; the containers already started
// are removed first, with a context of their own. Loki has no healthcheck in the
// compose file, so Up does not wait for its /ready: the caller polls it (Client.LokiReady).
func Up(ctx context.Context, composeFile string) (*Stack, error) {
	dc, err := newCompose(composeFile)
	if err != nil {
		return nil, err
	}
	if err := Available(ctx); err != nil {
		_ = dc.Close()
		return nil, err
	}
	if err := dc.Up(ctx, compose.Wait(true)); err != nil {
		// ctx is probably done (the deadline is the usual cause of the failure), so the cleanup has a context of its own.
		cctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		_ = dc.Down(cctx, compose.RemoveOrphans(true), compose.RemoveVolumes(true))
		_ = dc.Close()
		return nil, fmt.Errorf("stack: subir: %w", noDocker(err))
	}
	return &Stack{dc: dc}, nil
}

// Running returns how many containers, running or not, belong to the compose project ProjectName. It is how a test proves that a failed
// Up left nothing behind (ADR-0022 item 9).
func Running(ctx context.Context) (int, error) {
	p, err := testcontainers.NewDockerProvider()
	if err != nil {
		return 0, err
	}
	defer func() { _ = p.Close() }()
	res, err := p.Client().ContainerList(ctx, client.ContainerListOptions{
		All:     true,
		Filters: client.Filters{}.Add("label", "com.docker.compose.project="+ProjectName),
	})
	return len(res.Items), err
}

// Down removes the containers, the networks and the volumes of the stack (ADR-0022 item 9).
func (s *Stack) Down(ctx context.Context) error {
	if err := s.dc.Down(ctx, compose.RemoveOrphans(true), compose.RemoveVolumes(true)); err != nil {
		return fmt.Errorf("stack: derrubar: %w", err)
	}
	return s.dc.Close()
}

// Remove removes the project ProjectName of composeFile, started by Up in another process. It does not fail when nothing runs.
func Remove(ctx context.Context, composeFile string) error {
	dc, err := newCompose(composeFile)
	if err != nil {
		return err
	}
	if err := dc.Down(ctx, compose.RemoveOrphans(true), compose.RemoveVolumes(true)); err != nil {
		_ = dc.Close()
		return fmt.Errorf("stack: derrubar: %w", noDocker(err))
	}
	return dc.Close()
}

// Available returns nil when the Docker daemon answers, and an error that wraps ErrNoDocker otherwise. It is the one check that tells "no
// Docker" (the live tests skip, or fail with LIVE_REQUIRED=1) from a stack that did not start.
func Available(ctx context.Context) error {
	p, err := testcontainers.NewDockerProvider()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNoDocker, err)
	}
	defer func() { _ = p.Close() }()
	if err := p.Health(ctx); err != nil {
		return fmt.Errorf("%w: %v", ErrNoDocker, err)
	}
	return nil
}

// ErrNoDocker is the error of Available when the Docker daemon cannot be reached.
var ErrNoDocker = errors.New("stack: Docker indisponível")

// noDocker wraps err with ErrNoDocker when the message of the compose command says the Docker API cannot be reached (measured with
// DOCKER_HOST=unix:///nonexistent, where the health check of the provider still finds the default socket and passes); other errors stay.
func noDocker(err error) error {
	m := strings.ToLower(err.Error())
	if strings.Contains(m, "connect to the docker api") || strings.Contains(m, "cannot connect to the docker daemon") {
		return fmt.Errorf("%w: %v", ErrNoDocker, err)
	}
	return err
}
