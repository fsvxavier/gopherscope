# Supported Go versions and recorded profiles

[English](go-versions.md) · [Português (Brasil)](go-versions.pt-BR.md) · [Español](go-versions.es-ES.md)

This document says which Go versions GopherScope supports, what changes between them in the profiles that the detectors read, and
the procedure to add a new version. Basis: ADR-0012 (minimum version and support policy), RFC-0003 §5 R6 (versioned symbols), PRJ-08
§3 (test programs and recorded profiles), and PRJ-12 §2 V9 (runtime names checked).

## 1. Supported versions

| Version | Role | Recorded profiles | Toolchain used for the recording |
|---|---|---|---|
| go1.26 | minimum (ADR-0012) | `make record` with `GOTOOLCHAIN=go1.26.5` | go1.26.5 |
| go1.27 | supported | `make record` with `GOTOOLCHAIN=go1.27.4` | go1.27.4 |

The minimum version is the one of ADR-0012. Dropping go1.26 from the support is the owner's decision, by a new ADR; the task does not
do that. The recording toolchain is the latest available fix of each line at the time of the recording (BE-F4-007). Each entry of
`MANIFEST.json` records the exact version, with the patch, that wrote the file.

## 2. What changes between the versions

- **Available profiles.** The `goroutineleak` profile exists only in go1.27, with the runtime experiment (ADR-0008 §5). In go1.26 it
  is marked `unavailable` in `MANIFEST.json`, not as a missing file. The per-package tests of the detectors read `goroutineleak` only
  in the version that has it (`detector/conc/recorded_test.go`).
- **Runtime and standard library names.** The names of table V9 (PRJ-12 §2) that the test programs sample appear in the profiles of
  both versions. Two exceptions: `runtime.scanobject`, which appears in neither, and `queueForIdleConn`, which no test program
  sampled (see the next item). `internal/sync.(*Mutex)` and `sync.(*Mutex).Lock` appear in both. No catalog entry has a version limit
  today (`Since` and `Until` are empty): `symcheck` found no symbol that needs a variant per version.
- **Presence in a profile does not prove absence from the binary.** `net/http.(*Transport).queueForIdleConn` does not appear in any
  recorded profile. This only says that the test program did not sample it. For a runtime or standard library name, the check in the
  source of the version (`go doc` or the Go code) still applies.

## 3. Record, check and verify

```bash
GOTOOLCHAIN=go1.26.5 make record     # records the profiles and traces of go1.26 and updates internal/testprog/MANIFEST.json
GOTOOLCHAIN=go1.27.4 make record     # the same for go1.27
make record-check                    # checks the sha256 of the MANIFEST and runs go run ./tools/symcheck
go run ./tools/symcheck              # only the symbol catalogs against the profiles of each supported version
```

- A recorded profile is not edited by hand (AGENTS.md §6). `make record-check` fails if the `sha256` of a file does not match the
  `MANIFEST.json`.
- The recording binary uses the toolchain it was built with, and `GOTOOLCHAIN` sets that toolchain in `go build`. Check the exact
  version in the `MANIFEST.json` (field `go`) after each recording.
- `make record` rewrites the files of all the test programs. For one program only, use `tools/record only <prog>` (BE-F4-006).

### Entries that symcheck does not check

`symcheck` checks the runtime and standard library symbols against the profiles. Two situations stay outside the blocking check and
appear in the output as `não conferido` (not checked):

- **Third-party libraries** (`go.uber.org/zap`, `github.com/rs/zerolog`, `github.com/sirupsen/logrus`, `github.com/json-iterator/go`,
  `github.com/goccy/go-json`, `github.com/bytedance/sonic`, `google.golang.org/protobuf`). No test program uses them.
- **`encoding/xml` and `encoding/gob`** (standard library). No test program uses them. They are in `notSampled` in
  `tools/symcheck/main.go`, with the reason.

An entry leaves this list when a test program starts calling the function. Adding a test program is a change of the corpus, and it is
reviewed.

## 4. Procedure for a new Go version

1. Get the toolchain of the new version by the pinned version (the same dependency rule of ADR-0015 and AGENTS.md §6: no `@latest`),
   and check it with `GOTOOLCHAIN=go1.28.X go version`.
2. Record with the new version: `GOTOOLCHAIN=go1.28.X make record`. Check in `MANIFEST.json` that the field `go` shows `go1.28.X`.
3. Run `make record-check`. If `symcheck` points to a symbol that does not appear in the new version, it has changed its name or left
   the profile. Check it in the source of the version (`go doc` or the runtime code), and create the variant with `Since` and `Until`
   in the catalog of `detector/symbols.go`, without regex (RFC-0003 §5 R6). A detector rule does not change because of this.
4. Run the matrix: `GOTOOLCHAIN=go1.28.X go test -race -timeout 30s ./...` and `GOTOOLCHAIN=go1.28.X go test -tags=integration -race
   -timeout 30s ./...`. The `recorded_test.go` of each detector must pass on the new version.
5. Update `Arch/Projeto/PRJ-12-*.md` §2 V9 with the names checked in the new version, and this document (the table in section 1).
6. Add the version to:
   - `supportedVersions` in `tools/symcheck/main.go`;
   - `supportedGoVersions` in `internal/testprog/recorded_matrix_test.go`;
   - the `go:` matrix of the `test` and `go-matrix` jobs in `.github/workflows/ci.yml`;
   - the table of versions in the README, if there is one.
   The two lists in the code hold the same information in two places. While there is no single one, both change together.
7. Run the validators of the corpus (`make acervo-check`) and open the PR with the task ID and the ADRs and RFCs cited.

## 5. Out of scope

Versions before the minimum of ADR-0012. The warning "Go version not supported" when a profile comes from a version before the minimum
does not exist in the code yet: task BE-F4-007 planned the test, but the warning is not in its `Arquivos:` list.
