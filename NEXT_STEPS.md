# Next steps

This file lists what comes after the v1.0.0 line: planned improvements, known technical debt, what stayed out of v1, and the
decisions that block the release. It is written for the maintainers and for anyone deciding what to work on next. The
product scope and the risks are in `Arch/Projeto/PRJ-01_VISAO_E_POSICIONAMENTO.md` and `Arch/Projeto/PRJ-11_RISCOS.md`.

## 1. Blocking the v1.0.0 tag

The tag is not created until these are closed. The reasons are recorded in BE-F4-008 and in `docs/api-stability.md` §5.

- **Licence and module path** (owner answers). The module path cannot change after v1.0.0.
- **Compatibility promise** (`docs/api-stability.md` §2). It is a proposal until the owner confirms it.
- **Satellite modules.** Each one still has a `replace` directive to the root and requires `v0.0.0`. The release order is: tag the
  root `v1.0.0`, then change each satellite to require `v1.0.0` without `replace`, then tag each satellite. Until then
  `TestNoReplaceInPublishedModules` and `TestModulesRequireSameRoot` fail.
- **Open items in `docs/overhead.md`** (PRJ-09 §2). Three items are still open and make `TestNoTODOInPublicDocs` fail: the
  cost of a session has no target in the repository (PRJ-09 still says "a medir"; the thresholds are the owner's decision, §6 of
  that file); the cost on large profiles (1 MB or more) has not been measured; and the stop-the-world pause of the `goroutine`
  profile has not been measured separately. The F4 gate of `Arch/Plano/Backend/roadmap.md` §4 requires that no "a medir" stays in
  PRJ-09 §2.
- **Version constant.** The OpenTelemetry module exports `ScopeVersion = "0.3.0"`. It must be `1.0.0` before the tag.
- **Measurement of the time to diagnosis.** PRJ-01 §6 asks for less than 2 minutes between opening the page and reading the report.
  The end-to-end test measures the machine part (the page, the 30 s recipe, the report loaded). The human part, reading and
  understanding, has not been measured.
- **Manual checks** of the DOCX and PDF output, with the answer recorded in the release checklist.

## 2. Public surface to decide

`api/*.txt` was generated from the code and reviewed line by line. These exported identifiers look like they were exported by
accident or only for internal use. Each one is a decision for the owner, because removing an exported identifier after v1.0.0 is
a breaking change. Nothing has been removed yet.

| Where (file, line in `api/`) | Identifier | Reason to review |
|---|---|---|
| `api/gopherscope.txt` | `Trigger.Condition`, `GoroutinesAbove`, `GrowingFor`, `HeapAbove`, `AnyOf` | Trigger helpers; probably intended, confirm the names. |
| `api/gopherscope.txt` | `Event.Parent context.Context` | A context stored in a struct; confirm that observers need it. |
| `api/gopherscope.txt` | `ActorFrom`, `WithActor` | Context helpers; confirm they belong to the public contract. |
| `api/gopherscope.txt` | `analysis.MaskLabels`, `MaskProfileBytes`, `DefaultMaskedKeys` | Privacy helpers of the analysis package; may be needed by callers, confirm. |
| `api/gopherscope.txt` | `analysis.ParseGoroutineDump`, `GoroutineDump`, `GoroutineGroup`, `GoroutineInfo`, `Frame` | Parser internals of the goroutine dump; candidates to move to `internal/`. |
| `api/gopherscope.txt` | `analysis.IsIOWait`, `IsSyncWait`, `PackageOf`, `SelfExempt`, `SelfMatcher`, `MainModuleFromBuildInfo`, `MainPackageFromBuildInfo` | Classification helpers; candidates to move to `internal/`. |
| `api/gopherscope.txt` | `analysis.BuildFlame`, `Exemplars`, `CarriesLabels`, `ByUserFrame`, `TopCum`, `TopFlat`, `Total`, `UserAttributedRatio`, `Match`, `Site` | View methods used by the renderers; confirm which ones are part of the contract. |
| `api/gopherscope.txt` | `detector.Register`, `DeclareSymbols`, `DeclareThreshold`, `Declared`, `CatalogNames`, `Symbols`, `Default`, `Merge`, `NotEvaluable` | Global registry used by custom detectors (`examples/custom-detector`); keep only what the extension contract needs. |
| `api/gopherscope.txt` | `report.Codes`, `Key`, `Lookup`, `Message`, `RenderText`, `Format*`, `FileName`, `Localize`, `Rates` | Presentation helpers of the report package; some may belong in `render/`. |
| `api/gopherscope.txt` | `tracex.*` | Excluded from the promise while the trace package is experimental (ADR-0007); confirm the package stays public in v1. |
| `api/gopherscope.txt` | `analysistest.CPU`, `Multi`, `Profile` and types | Test fixtures in a public package. Confirm whether they stay public. |
| `api/gopherscope.txt` (`render/html`) | `ScriptSource`, `StyleSource`, `T`, `Langs`, `IndexData`, `LimitsInfo`, `RecipeInfo`, `SessionRow`, `TopRow` | Page assets and view models; confirm which are part of the contract. |
| `api/exporters-pdf.txt` | `Option func(*config)` | Functional options pattern; keep, confirm the option names. |
| `api/integrations-otel.txt` | `otelscopetest.Names` | Helper of the OpenTelemetry tests in a public package. Candidate to move to `internal/`. |
| `api/cmd-gopherscope.txt` | `cmd/gopherscope/pkg/httpclient`: `New`, `Client`, `Get` | The CLI HTTP wrapper (ADR-0017 §11). It is a wrapper of the command, not a library; candidate to move to `internal/`. |
| `api/gopherscope.txt` | `pkg/sqltest`: `Open`, `Options`, `DB` | Helper for SQL tests in a public package. Confirm whether it stays public. |
| `api/gopherscope.txt` | `report.Text` with exported fields `Title`, `Why`, `Fix`, `Runbook` | Intended for the renderers; confirm the field names before they freeze. |

Lines can move when `api/*.txt` is regenerated. Look for the identifier name, not the line number, after any change.

## 3. Known technical debt

- The catalog texts are generated from one template per problem code. The wording differs by language and may still need review by
  a native speaker of each language (RFC-0015).
- The `tracex` package depends on `golang.org/x/exp/trace`, which is experimental (ADR-0007). The promise of `docs/api-stability.md`
  excludes it while that holds.
- The JSON reader refuses every schema version other than 1, without a migration path. A migration path is needed only when schema 2
  exists.
- The release checks depend on a few text markers in `docs/` (`internal/archtest.TestNoTODOInPublicDocs`). They catch open items
  in the docs, but they do not check the quality of the text.

## 4. Planned, outside v1

These come from `Arch/Projeto/PRJ-06_INTEGRACOES_COM_FRAMEWORKS.md` §4, and they are not part of v1.0.0:

- Adapters for hertz, beego, go-zero, kratos and GoFrame. They exist and are active (PRJ-12 §3.4), but each one is a new module in
  `adapters/` and enters on request.
- Support for the OpenTelemetry profiles signal. Today the integration uses only traces, metrics and logs (ADR-0016).
- Persistence of sessions and reports to disk. Today the store is in memory (`httpapi.NewMemStore`).

Already decided or kept in v1, so not in this list: adapters for echo v4 and echo v5 (owner decision of 2026-11-27, PRJ-06 §4), and
the fiber v2 adapter, kept next to the fiber v3 one (proposal in PRJ-06 §4).

## 5. Improvements worth considering after v1

- Run the mutation testing gate on `analysis/**`, not only on `detector/**` (ADR-0019 sets the gate for `detector/**`).
- Measure the cost of the page and the export on a real reference service, and publish the numbers in `docs/overhead.md` with
  the command that produced them (`go-performance-evidence`).
- Build a compatibility check of the JSON report against the previous minor release, so the promise of `docs/api-stability.md` §2
  is checked by a tool and not only by the frozen golden file.
