// File ctr.go is the harness of the live tests: it starts the containers once per package in TestMain, keeps the reason when Docker is
// not there, and decides whether the tests skip or fail (ADR-0022 items 7 and 8). The containers are terminated explicitly, because
// os.Exit does not run deferred calls.

package ctr

import (
	"context"
	"fmt"
	"net/netip"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/fsvxavier/gopherscope/tests/live/pkg/pgdb"
)

// postgresImage is the database of the live tests, pinned (ADR-0022 item 4).
const postgresImage = "postgres:18.7-alpine"

// slowImage is the slow HTTP server, built by make live from tests/live/slowsrv under this tag (ADR-0022 item 5).
const slowImage = "gopherscope-slowsrv:live"

// slowPort is the port the slow server listens on inside its container.
const slowPort = "8080/tcp"

// schema creates the table of the database samples and its 50 rows, the size of the in-process sample (ADR-0022 item 13).
const schema = "CREATE TABLE items (id int primary key, name text); " +
	"INSERT INTO items SELECT g, 'item' || g FROM generate_series(0, 49) g"

// Env is what the live tests reach: the connection string of Postgres and the URL of the slow server, without a delay parameter.
type Env struct {
	PostgresDSN string
	SlowURL     string
}

var (
	env      Env
	startErr error
	mu       sync.Mutex
	skipped  []string
)

// decide turns the result of the start into the outcome of the run. With no error nothing changes. With an error and required false,
// the live tests skip with msg. With an error and required true, the run fails with msg (ADR-0022 item 8). It is pure: the tests of the
// table in decide_test.go cover it without Docker.
func decide(startErr error, required bool) (skip bool, msg string) {
	if startErr == nil {
		return false, ""
	}
	if required {
		return false, "LIVE_REQUIRED=1: Docker indisponível: " + startErr.Error()
	}
	return true, "Docker indisponível: " + startErr.Error()
}

// Environment returns the live endpoints. Call it only after Skip has returned, when the run has the containers.
func Environment() Env { return env }

// Skip makes t skip with the reason when the containers did not start and LIVE_REQUIRED is not set, and records its name so that Main
// lists it. It returns when there is nothing to skip.
func Skip(t testing.TB) {
	t.Helper()
	skip, msg := decide(startErr, false)
	if !skip {
		return
	}
	mu.Lock()
	skipped = append(skipped, t.Name())
	mu.Unlock()
	t.Skip(msg)
}

// Main starts the containers, runs the tests of m and terminates the containers. It returns the exit code: 1 when LIVE_REQUIRED is set and
// the start failed, and the code of m.Run otherwise. TestMain of the live module calls it and passes the code to os.Exit.
func Main(m *testing.M) int {
	var stop func()
	env, stop, startErr = Start(context.Background())
	skip, msg := decide(startErr, os.Getenv("LIVE_REQUIRED") == "1")
	if startErr != nil && !skip {
		fmt.Fprintln(os.Stderr, msg)
		stop()
		return 1
	}
	if startErr != nil {
		fmt.Fprintln(os.Stderr, "live: "+msg)
	}
	code := m.Run()
	stop()
	if len(skipped) > 0 {
		fmt.Fprintf(os.Stderr, "live: pulados (%d): %s\n", len(skipped), strings.Join(skipped, ", "))
	}
	return code
}

// Start starts Postgres, with the schema of the samples, and the slow server, and returns their endpoints and a stop function. When a
// container fails, the ones already started are terminated and the error says which one failed. The stop function is never nil.
func Start(ctx context.Context) (Env, func(), error) {
	var stops []func()
	stopAll := func() {
		for i := len(stops) - 1; i >= 0; i-- {
			stops[i]()
		}
	}
	dsn, stopPG, err := startPostgres(ctx)
	if err != nil {
		return Env{}, func() {}, fmt.Errorf("postgres: %w", err)
	}
	stops = append(stops, stopPG)
	url, stopSlow, err := startSlow(ctx)
	if err != nil {
		stopAll()
		return Env{}, func() {}, fmt.Errorf("servidor lento: %w", err)
	}
	stops = append(stops, stopSlow)
	return Env{PostgresDSN: dsn, SlowURL: url}, stopAll, nil
}

// startPostgres runs the pinned Postgres image, creates the schema and returns the DSN and the function that terminates the container.
func startPostgres(ctx context.Context) (string, func(), error) {
	ctr, err := postgres.Run(ctx, postgresImage,
		postgres.WithDatabase("bench"),
		postgres.WithUsername("bench"),
		postgres.WithPassword("bench"),
		postgres.BasicWaitStrategies(),
	)
	stop := func() {
		if ctr != nil {
			_ = testcontainers.TerminateContainer(ctr)
		}
	}
	if err != nil {
		stop()
		return "", func() {}, err
	}
	dsn, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		stop()
		return "", func() {}, err
	}
	db, err := pgdb.Open(ctx, dsn)
	if err != nil {
		stop()
		return "", func() {}, err
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(ctx, schema); err != nil {
		stop()
		return "", func() {}, fmt.Errorf("schema: %w", err)
	}
	return dsn, stop, nil
}

// startSlow runs the slow server on the built image, with its port bound to 127.0.0.1 of the host, and returns its base URL and the
// function that terminates the container.
func startSlow(ctx context.Context) (string, func(), error) {
	ctr, err := testcontainers.Run(ctx, slowImage,
		testcontainers.WithExposedPorts(slowPort),
		testcontainers.WithWaitStrategy(wait.ForListeningPort(slowPort)),
		testcontainers.WithHostConfigModifier(func(hc *container.HostConfig) {
			hc.PortBindings = network.PortMap{network.MustParsePort(slowPort): []network.PortBinding{{HostIP: netip.MustParseAddr("127.0.0.1")}}}
		}),
	)
	stop := func() {
		if ctr != nil {
			_ = testcontainers.TerminateContainer(ctr)
		}
	}
	if err != nil {
		stop()
		return "", func() {}, err
	}
	host, err := ctr.Host(ctx)
	if err != nil {
		stop()
		return "", func() {}, err
	}
	port, err := ctr.MappedPort(ctx, slowPort)
	if err != nil {
		stop()
		return "", func() {}, err
	}
	return fmt.Sprintf("http://%s:%s/", host, port.Port()), stop, nil
}
