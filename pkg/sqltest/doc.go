// File doc.go holds the package comment of pkg/sqltest.

// Package sqltest is the in-memory database/sql driver of the test bench: a driver with a configurable cost per query, latency that
// waits without CPU and work that spins on the CPU, and no network. It is the only place in the module that imports database/sql and
// database/sql/driver, as a wrapper in pkg/ (ADR-0017 §11, PRJ-05 §3 regra 6; the archtest r6 rule). The sample programs use only the
// *sql.DB that Open returns, so their profiles show the database/sql frames as an application does.
package sqltest
