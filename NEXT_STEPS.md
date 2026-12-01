# Next steps

[English](NEXT_STEPS.md) · [Português (Brasil)](NEXT_STEPS.pt-BR.md) · [Español](NEXT_STEPS.es-ES.md)

This file lists what comes after the v1.0.0 line: the release steps that remain, the measurements that were not made, known technical
debt, what stayed out of v1, and planned improvements. The product scope and the risks are in
`Arch/Projeto/PRJ-01_VISAO_E_POSICIONAMENTO.md` and `Arch/Projeto/PRJ-11_RISCOS.md`.

**Status (2026-11-29):** F0 to F4 are complete. The release is not published: the tag `v1.0.0` is created by the owner, after the
steps of §1.

## 1. Release steps (owner)

Confirmed by the owner on 2026-11-29: the compatibility promise (`docs/api-stability.md` §2), the licence (Apache-2.0) and the module
path (`github.com/fsvxavier/gopherscope`).

The tags are created in this order:

1. Tag the root module `v1.0.0`.
2. In each satellite (`adapters/*`, `exporters/pdf`, `integrations/otel`, `cmd/gopherscope`), change `go.mod` to require
   `github.com/fsvxavier/gopherscope v1.0.0` and remove the `replace` directive. `TestNoReplaceInPublishedModules` runs in this step
   with `GOPHERSCOPE_RELEASE=1`; without the variable it is skipped, because before the tag the satellites still need the `replace`.
3. Tag each satellite `<module>/v1.0.0`.

Before the first tag, check that the release gates pass (`make test lint archtest doc-check acervo-check coverage-check rbcheck
tidy-check apicheck record-check`) and that the F4 gate of `Arch/Plano/Backend/roadmap.md` §4 holds.

## 2. Public surface

The exported identifiers that are not part of the compatibility promise are listed in `docs/api-stability.md` §6, in the three
languages. They are kept in v1.0.0, because removing an exported identifier is a breaking change, and they carry no guarantee.

Decided by the owner on 2026-11-29: the root package's `Event.Parent` (a context stored in a struct), `ActorFrom` and `WithActor`, and
the trigger helpers `Trigger.Condition`, `GoroutinesAbove`, `GrowingFor`, `HeapAbove` and `AnyOf` are inside the compatibility promise
of v1.0.0. The `report.Text` fields are also in the promise.

The OpenTelemetry module exports `ScopeVersion` as `1.0.0` for this release.

## 3. Measurements closed in BE-F4-008

The three items of this section (cost target, large profiles, stop-the-world pause of `goroutine`) were measured in BE-F4-008, before the merge, as the v1.0.0 gate requires (roadmap §4). The numbers and the method are in [docs/overhead.md](docs/overhead.md) §7. The section stays so the links from the documents keep working.

- **p99 of the trace above 10%, not met (owner decision, 2026-11-29).** In round r3 of `docs/overhead.md` §7.1 `uso-trace` reaches +32.3% p99 with no drift to explain it (drift −5%); it also exceeds 10% in r2, inside the drift. To be investigated **before v1**, in task BE-F5-010 (`Investigar e reduzir o p99 do trace`, in `Arch/Plano/Backend/next_steps/F5.md`). F5 is the v1.0.0 gate: BE-F5-011 (`Publicar a v1.0.0`, milestone MS-04) depends on BE-F5-010. Data: `docs/overhead/uso-r1.json`, `uso-r2.json`, `uso-r3.json`.

## 4. Known technical debt

- The catalog texts are generated from one template per problem code. The wording differs by language and may still need review by
  a native speaker of each language (RFC-0015).
- The `tracex` package depends on `golang.org/x/exp/trace`, which is experimental (ADR-0007). The promise of `docs/api-stability.md`
  excludes it while that holds.
- The JSON reader refuses every schema version other than 1, without a migration path. A migration path is needed only when schema 2
  exists.
- The release checks depend on text markers in `docs/` (`internal/archtest.TestNoTODOInPublicDocs`). They catch open items in the
  docs, but they do not check the quality of the text.
- The mutation gate for `detector/rt` depends on the `--timeout-coefficient` of `tools/mutation/run.sh`. With the gremlins default,
  mutants that lengthen a loop were counted as timed out and left out of the efficacy (BE-F4-008).

## 5. Planned, outside v1

These come from `Arch/Projeto/PRJ-06_INTEGRACOES_COM_FRAMEWORKS.md` §4, and they are not part of v1.0.0:

- Adapters for hertz, beego, go-zero, kratos and GoFrame. They exist and are active (PRJ-12 §3.4), but each one is a new module in
  `adapters/` and enters on request.
- Support for the OpenTelemetry profiles signal. Today the integration uses only traces, metrics and logs (ADR-0016).
- Persistence of sessions and reports to disk. Today the store offered by the public API is in memory (`httpapi.NewMemStore`).

Already decided or kept in v1, so not in this list: adapters for echo v4 and echo v5 (owner decision of 2026-11-27, PRJ-06 §4), and
the fiber v2 adapter, kept next to the fiber v3 one (proposal in PRJ-06 §4).

## 6. Improvements worth considering after v1

- Run the mutation testing gate on `analysis/**`, not only on `detector/**` (ADR-0019 sets the gate for `detector/**`).
- Measure the cost of the page and the export on a real reference service, and publish the numbers in `docs/overhead.md` with the
  command that produced them.
- Build a compatibility check of the JSON report against the previous minor release, so the promise of `docs/api-stability.md` §2 is
  checked by a tool and not only by the frozen golden file.
