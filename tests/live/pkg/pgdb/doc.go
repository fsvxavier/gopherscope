// File doc.go holds the package comment of pkg/pgdb, the Postgres wrapper of the live module.

// Package pgdb is the one wrapper of the live module that imports the Postgres driver (github.com/jackc/pgx/v5/stdlib). It opens a
// database/sql handle and names it DB, so the samples receive a *sql.DB and never import the driver (ADR-0022 item 3, ADR-0017 §11).
package pgdb
