// File doc.go holds the package comment of the live tests of the rules of trace.

// Package rtlive holds the live tests of the rules of detector/rt: the samples serial, gcheavy and oversub run in process under
// runtime/trace, each in its defective and its corrected version (RFC-0008 §9 T3 to T5; PRJ-08 §3). It has no code of its own, and runs
// with -tags=integration; it is apart from detector/rt because it takes about 16 s under -race, past the budget of one package.
package rtlive
