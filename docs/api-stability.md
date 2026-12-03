# API stability

[English](api-stability.md) · [Português (Brasil)](api-stability.pt-BR.md) · [Español](api-stability.es-ES.md)

> **Status: confirmed by the owner on 2026-11-29.** Section 2 is the compatibility promise of v1.0.0 (BE-F4-008, gap 1).
> The licence is Apache-2.0 and the module path is `github.com/fsvxavier/gopherscope`; the owner confirmed both on the same
> date (gap 3). The tag `v1.0.0` is created by the owner after the release steps of §5 below and the open tasks of `Arch/Plano/Backend/next_steps.md`.
>
> Sources: `Arch/Plano/Backend/Tarefas/F4/BE-F4-008.md`, status line and gaps 1 and 3 (owner, 2026-11-29). The same two confirmations (licence and module path) are also recorded in `Arch/RFC/RFC-0001-fundacao-do-modulo.md` §10.1 (2026-11-25).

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

## 2. Compatibility promise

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
| Satellites published without `replace` and with one root version | `internal/archtest.TestNoReplaceInPublishedModules` (with `GOPHERSCOPE_RELEASE=1`), `TestModulesRequireSameRoot` |

## 5. Release order

The tag is created only in this order, and each step waits for the previous one:

1. The root module is tagged `v1.0.0`.
2. Each satellite changes its `go.mod` to require `github.com/fsvxavier/gopherscope v1.0.0` and drops the `replace` directive.
   `TestNoReplaceInPublishedModules` runs in this step (`GOPHERSCOPE_RELEASE=1`).
3. Each satellite is tagged `<module>/v1.0.0`.

The remaining items of the release are in `Arch/Plano/Backend/next_steps.md`, task BE-F5-011.

## 6. Outside the promise

The packages and symbols below are exported in v1.0.0 and are kept, because removing an exported identifier is itself a breaking
change. They are **not** covered by section 2: they may change in any release, with an entry in `CHANGELOG.md`, and new code should
not depend on them without opening an issue.

| Where | Identifiers | Reason |
|---|---|---|
| `analysis/analysistest` (package) | `CPU`, `Multi`, `Profile`, `Frame`, `Sample`, `Values`, `ValueType` | Fixtures for tests of the analysis; they follow the analysis package. |
| `pkg/sqltest` (package) | `Open`, `Options`, `DB` | Helper for SQL tests of the library. |
| `integrations/otel/otelscopetest` (package) | `Names` | Helper for the OpenTelemetry tests. |
| `cmd/gopherscope/pkg/httpclient` (package) | `New`, `Client`, `Get` | HTTP wrapper of the CLI (ADR-0017 §11), not a library surface. |
| `tracex` (package) | all | Reader of the experimental `golang.org/x/exp/trace` (ADR-0007). |
| `analysis` (auxiliary) | `MaskLabels`, `MaskProfileBytes`, `DefaultMaskedKeys`, `ParseGoroutineDump`, `GoroutineDump`, `GoroutineGroup`, `GoroutineInfo`, `Frame`, `IsIOWait`, `IsSyncWait`, `PackageOf`, `SelfExempt`, `SelfMatcher`, `MainModuleFromBuildInfo`, `MainPackageFromBuildInfo`; view methods `BuildFlame`, `Exemplars`, `CarriesLabels`, `ByUserFrame`, `TopCum`, `TopFlat`, `Total`, `UserAttributedRatio`, `Match`, `Site` | Helpers of the pipeline, used by the detectors and the renderers; not a stable entry point. |
| `render/html` (auxiliary) | `ScriptSource`, `StyleSource`, `T`, `Langs`, `IndexData`, `LimitsInfo`, `RecipeInfo`, `SessionRow`, `TopRow` | Page assets and view models of the HTML page; the page layout is out of the promise too. |
| `report` (auxiliary) | `Codes`, `Key`, `Lookup`, `Message`, `RenderText`, `FormatBytes`, `FormatCount`, `FormatDuration`, `FormatPercent`, `FormatValue`, `FileName`, `Localize`, `Rates` | Presentation helpers of the report; the texts they produce follow section 2, item 6. |
| `detector` (registry) | `Register`, `DeclareSymbols`, `DeclareThreshold`, `Declared`, `CatalogNames`, `Symbols`, `Default`, `Merge`, `NotEvaluable` | Global registry of the detectors, used by `examples/custom-detector`; its contract is still being shaped. |

Source of this section: the owner's decision of 2026-11-29, recorded in the status line of `Arch/Plano/Backend/Tarefas/F4/BE-F4-008.md`, which lists the auxiliary symbols as outside the promise. The identifiers above are the ones in `api/*.txt`.

Inside the promise, although auxiliary: `Event.Parent`, `ActorFrom` and `WithActor`, and the "trigger helpers" (the source does not name them; in the root package, `api/gopherscope.txt` has `WithTrigger` and the `Trigger` type). They are not in the table above, so section 2 applies to them in full. Source: the same status line of BE-F4-008 (owner, 2026-11-29) and `api/gopherscope.txt`.
