// File doc.go holds the package comment of the symbol checker.

// Command symcheck lists the symbols declared in the catalogs of the detectors (detector/symbols.go) that no recorded profile of a
// supported Go version names (go run ./tools/symcheck, make record-check). A name that the recorded profiles of a version do not show is
// a name the detector would look for in vain there (RFC-0003 §5 R6, ADR-0012, PRJ-12 §2 V9).
package main
