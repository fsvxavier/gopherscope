# API stability

[English](api-stability.md) · [Português (Brasil)](api-stability.pt-BR.md) · [Español](api-stability.es-ES.md)

> **Status: proposal, awaiting owner confirmation.** Section 2 is the compatibility promise of v1.0.0 as proposed in BE-F4-008
> (gap 1). It is not in force until the owner confirms it. The tag `v1.0.0` is not created before that confirmation, and the
> licence and the module path must also be confirmed (gap 3).

## 1. What is public API

Public API is what an importer of gopherscope can depend on. It has these parts:

- **Go identifiers.** Every exported identifier of every public package of each module of the release: the root module
  `github.com/fsvxavier/gopherscope` and the satellites `adapters/*`, `exporters/pdf`, `integrations/otel` and `cmd/gopherscope`.
  The exact surface is in `api/<module>.txt` and is checked by `make apicheck`. A change in the surface fails the build until the
  file is regenerated (`make apicheck-update`) and the change is justified in the pull request.
- **Report JSON.** The schema is version 1 (`schema_version`, DER-02). `report.Decode` refuses any other version with an error that
  names `schema_version`.
- **CSV columns of the findings.** The 18 columns of DER-02 §5, in order (`render/csv`, `Columns`).
- **Problem codes.** The codes of the catalog, listed in `api/codes.txt`. The three language catalogs carry the same codes.
- **HTTP contract of the handler.** The routes and the JSON are in RFC-0009 §4.2 and DER-02. There is no generated OpenAPI file.

Not public API: packages under `internal/`, `tools/`, `tests/` and `examples/`. The `examples/` modules are programs for the
reader, not libraries.

## 2. Compatibility promise (proposal)

Within the 1.x line:

1. Versions follow [Semantic Versioning](https://semver.org/).
2. No exported identifier is removed, renamed or changed in an incompatible way.
3. No field of the report JSON is removed, renamed or changes type. No CSV column is removed, renamed or reordered. A new CSV
   column is a new schema, not an edit of v1.
4. Additions are allowed: new exported identifiers, new optional JSON fields, new problem codes. Each addition appears in
   `api/*.txt` in the same change.
5. Problem codes are a contract. A code is never removed or renamed.
6. Default thresholds and the wording of the catalog texts may change in a minor version. The code, the severity and the evidence
   of a finding do not change meaning.
7. A deprecated identifier carries a `Deprecated:` comment that names the replacement. It is removed no earlier than the next
   major version.

Out of the promise:

- `tracex` and everything that depends on `golang.org/x/exp/trace`, while that package is experimental (ADR-0007).
- Performance numbers, including the cost measurements of `docs/overhead.md`.
- The layout of the HTML page, the PDF and the DOCX, and the text of the logs.
- Go versions outside the supported matrix in `docs/go-versions.md`.
- Dependencies of the satellite modules beyond the minimum versions recorded in their `go.mod`.

## 3. Schema versions accepted

Only schema version 1 is accepted. Earlier schema versions do not exist: schema 1 has been the only one since BE-F0-003. The test
`report.TestSchemaReadsOnlyVersion1` checks that versions 0, 2 and 99 are refused, and `report.TestSchemaV1Golden` checks that the
JSON of a full report equals `report/testdata/schema_v1.golden.json`.

## 4. How the promise is checked

| Rule | Check |
|---|---|
| Surface of every module (§1) | `make apicheck`, test `tools/apicheck.TestAPISurfaceUnchanged` |
| No exported identifier names an internal or experimental type | `tools/apicheck.TestNoInternalLeak` |
| Every exported identifier has a godoc comment that starts with its name | `tools/apicheck.TestEveryExportedHasDoc` |
| JSON schema 1 | `report.TestSchemaV1Golden`, `report.TestSchemaReadsOnlyVersion1` |
| CSV columns | `internal/archtest.TestCSVColumnsFrozen` |
| Problem codes | `internal/archtest.TestCodesFrozen` |
| Satellites published without `replace` and with one root version | `internal/archtest.TestNoReplaceInPublishedModules`, `TestModulesRequireSameRoot` |

## 5. Before v1.0.0

The tag is created only when all of these hold:

- the owner confirms section 2 (this document);
- the owner answers the licence and the module path questions (gap 3 of BE-F4-008);
- the satellites require the root release and have no `replace` directive (`TestNoReplaceInPublishedModules`);
- the decisions on the public surface listed in `NEXT_STEPS.md` are taken.
