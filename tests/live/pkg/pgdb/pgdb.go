// File pgdb.go is the one wrapper of the live module that imports the Postgres driver (github.com/jackc/pgx/v5/stdlib). It opens a
// database/sql handle over a DSN and returns it as DB, the alias of *sql.DB that pkg/sqltest also uses, so the samples receive a
// plain database/sql handle and never import the driver (ADR-0022 item 3).

package pgdb

import (
	"context"
	"database/sql"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver for database/sql
)

// DB is the database handle of the live module, an alias of *sql.DB's type: a sample names it without importing database/sql.
type DB = sql.DB

// Open returns a *sql.DB for dsn with the pgx driver, and pings it with ctx so that a wrong address fails here and not in a window.
// The caller closes it. It returns an error when the driver rejects dsn or the server does not answer.
func Open(ctx context.Context, dsn string) (*DB, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("pgdb: open: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("pgdb: ping: %w", err)
	}
	return db, nil
}
