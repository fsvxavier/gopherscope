# Estabilidad de la API

[English](api-stability.md) · [Português (Brasil)](api-stability.pt-BR.md) · [Español](api-stability.es-ES.md)

> **Estado: confirmada por el owner el 2026-11-29.** La sección 2 es la promesa de compatibilidad de la v1.0.0 (BE-F4-008, laguna 1).
> La licencia es Apache-2.0 y la ruta del módulo es `github.com/fsvxavier/gopherscope`; el owner confirmó ambas en la misma fecha
> (laguna 3). La etiqueta `v1.0.0` la crea el owner, después de los pasos de release de la sección 5 y de las tareas abiertas de `Arch/Plano/Backend/next_steps.md`.
>
> Fuentes: `Arch/Plano/Backend/Tarefas/F4/BE-F4-008.md`, línea de estado y lagunas 1 y 3 (owner, 2026-11-29). Las mismas dos confirmaciones (licencia y ruta del módulo) también constan en `Arch/RFC/RFC-0001-fundacao-do-modulo.md` §10.1 (2026-11-25).

## 1. Qué es API pública

La API pública es aquello de lo que puede depender quien importa gopherscope. Tiene estas partes:

- **Identificadores Go.** Todo identificador exportado de todo paquete público de cada módulo de la release: el módulo raíz
  `github.com/fsvxavier/gopherscope` y los satélites `adapters/*`, `exporters/pdf`, `integrations/otel` y `cmd/gopherscope`.
  La superficie exacta está en `api/<módulo>.txt` y la verifica `make apicheck`. Un cambio en la superficie hace fallar la
  compilación hasta que el archivo se regenere (`make apicheck-update`) y el cambio se justifique en el pull request.
- **JSON del informe.** El esquema es la versión 1 (`schema_version`, DER-02). `report.Decode` rechaza cualquier otra versión con un
  error que cita `schema_version`.
- **Columnas del CSV de problemas.** Las 18 columnas de DER-02 §5, en orden (`render/csv`, `Columns`).
- **Códigos de problema.** Los códigos del catálogo, listados en `api/codes.txt`. Los tres catálogos de idioma tienen los mismos
  códigos.
- **Contrato HTTP del handler.** Las rutas y el JSON están en RFC-0009 §4.2 y DER-02. No hay OpenAPI generado.

No es API pública: los paquetes bajo `internal/`, `tools/`, `tests/` y `examples/`. Los módulos de `examples/` son programas para
quien lee, no bibliotecas. Los identificadores exportados que no forman parte de la promesa están en la sección 6.

## 2. Promesa de compatibilidad

Dentro de la línea 1.x:

1. Las versiones siguen el [Versionado Semántico](https://semver.org/lang/es/).
2. Ningún identificador exportado se elimina, se renombra ni se cambia de forma incompatible.
3. Ningún campo del JSON del informe se elimina, se renombra ni cambia de tipo. Ninguna columna del CSV se elimina, se renombra ni
   se reordena. Una columna nueva en el CSV es un esquema nuevo, no una edición de la v1.
4. Se permiten las adiciones: identificadores exportados nuevos, campos opcionales nuevos en el JSON, códigos de problema nuevos.
   Cada adición aparece en `api/*.txt` en el mismo cambio.
5. Los códigos de problema son contrato. Un código nunca se elimina ni se renombra.
6. Los umbrales por defecto y la redacción de los textos del catálogo pueden cambiar en una versión menor. El código, la severidad
   y la evidencia de un hallazgo no cambian de significado.
7. Un identificador obsoleto lleva un comentario `Deprecated:` con el sustituto. Se elimina como muy pronto en la próxima versión
   mayor.

Queda fuera de la promesa:

- `tracex` y todo lo que depende de `golang.org/x/exp/trace`, mientras ese paquete sea experimental (ADR-0007).
- Números de rendimiento, incluidas las mediciones de costo de `docs/overhead.es-ES.md`.
- El diseño de la página HTML, del PDF y del DOCX, y el texto de los registros (logs).
- Versiones de Go fuera de la matriz soportada en `docs/go-versions.es-ES.md`.
- Dependencias de los módulos satélite más allá de las versiones mínimas registradas en el `go.mod` de cada uno.
- Los identificadores de la sección 6.

## 3. Versiones de esquema aceptadas

Solo se acepta la versión 1 del esquema. No existen versiones anteriores: el esquema 1 es el único desde la BE-F0-003. La prueba
`report.TestSchemaReadsOnlyVersion1` comprueba que las versiones 0, 2 y 99 se rechazan, y `report.TestSchemaV1Golden` comprueba que
el JSON de un informe completo es igual a `report/testdata/schema_v1.golden.json`.

## 4. Cómo se verifica la promesa

| Regla | Verificación |
|---|---|
| Superficie de cada módulo (§1) | `make apicheck`, prueba `tools/apicheck.TestAPISurfaceUnchanged` |
| Ningún identificador exportado cita un tipo interno o experimental | `tools/apicheck.TestNoInternalLeak` |
| Todo identificador exportado tiene un comentario godoc que empieza por su nombre | `tools/apicheck.TestEveryExportedHasDoc` |
| Esquema JSON 1 | `report.TestSchemaV1Golden`, `report.TestSchemaReadsOnlyVersion1` |
| Columnas del CSV | `internal/archtest.TestCSVColumnsFrozen` |
| Códigos de problema | `internal/archtest.TestCodesFrozen` |
| Satélites publicados sin `replace` y con una versión de la raíz | `internal/archtest.TestNoReplaceInPublishedModules` (con `GOPHERSCOPE_RELEASE=1`), `TestModulesRequireSameRoot` |

## 5. Orden del release

La etiqueta solo se crea en este orden, y cada paso espera al anterior:

1. El módulo raíz recibe la etiqueta `v1.0.0`.
2. Cada satélite pasa a exigir `github.com/fsvxavier/gopherscope v1.0.0` en su `go.mod` y deja de tener la directiva `replace`.
   `TestNoReplaceInPublishedModules` se ejecuta en este paso (`GOPHERSCOPE_RELEASE=1`).
3. Cada satélite recibe la etiqueta `<módulo>/v1.0.0`.

Los demás puntos del release están en `Arch/Plano/Backend/next_steps.md`, tarea BE-F5-011.

## 6. Fuera de la promesa

Los paquetes e identificadores de abajo están exportados en la v1.0.0 y se mantienen, porque eliminar un identificador exportado ya es
un cambio incompatible. **No** están cubiertos por la sección 2: pueden cambiar en cualquier release, con una entrada en `CHANGELOG.es-ES.md`,
y el código nuevo no debe depender de ellos sin abrir una issue.

| Dónde | Identificadores | Motivo |
|---|---|---|
| `analysis/analysistest` (paquete) | `CPU`, `Multi`, `Profile`, `Frame`, `Sample`, `Values`, `ValueType` | Fixtures de prueba del análisis; acompañan al paquete `analysis`. |
| `pkg/sqltest` (paquete) | `Open`, `Options`, `DB` | Auxiliar de pruebas de SQL de la biblioteca. |
| `integrations/otel/otelscopetest` (paquete) | `Names` | Auxiliar de las pruebas de la integración con OpenTelemetry. |
| `cmd/gopherscope/pkg/httpclient` (paquete) | `New`, `Client`, `Get` | Wrapper HTTP del CLI (ADR-0017 §11), no es superficie de biblioteca. |
| `tracex` (paquete) | todos | Lector de trazas sobre `golang.org/x/exp/trace`, experimental (ADR-0007). |
| `analysis` (auxiliares) | `MaskLabels`, `MaskProfileBytes`, `DefaultMaskedKeys`, `ParseGoroutineDump`, `GoroutineDump`, `GoroutineGroup`, `GoroutineInfo`, `Frame`, `IsIOWait`, `IsSyncWait`, `PackageOf`, `SelfExempt`, `SelfMatcher`, `MainModuleFromBuildInfo`, `MainPackageFromBuildInfo`; métodos de vista `BuildFlame`, `Exemplars`, `CarriesLabels`, `ByUserFrame`, `TopCum`, `TopFlat`, `Total`, `UserAttributedRatio`, `Match`, `Site` | Auxiliares del pipeline, usados por los detectores y los renderizadores; no son un punto de entrada estable. |
| `render/html` (auxiliares) | `ScriptSource`, `StyleSource`, `T`, `Langs`, `IndexData`, `LimitsInfo`, `RecipeInfo`, `SessionRow`, `TopRow` | Recursos y modelos de vista de la página HTML; el diseño de la página también queda fuera de la promesa. |
| `report` (auxiliares) | `Codes`, `Key`, `Lookup`, `Message`, `RenderText`, `FormatBytes`, `FormatCount`, `FormatDuration`, `FormatPercent`, `FormatValue`, `FileName`, `Localize`, `Rates` | Auxiliares de presentación del informe; los textos que producen siguen el punto 6 de la sección 2. |
| `detector` (registro) | `Register`, `DeclareSymbols`, `DeclareThreshold`, `Declared`, `CatalogNames`, `Symbols`, `Default`, `Merge`, `NotEvaluable` | Registro global de los detectores, usado por `examples/custom-detector`; su contrato aún se está definiendo. |

Fuente de esta sección: la decisión del owner del 2026-11-29, registrada en la línea de estado de `Arch/Plano/Backend/Tarefas/F4/BE-F4-008.md`, que deja los símbolos auxiliares fuera de la promesa. Los identificadores de arriba son los de `api/*.txt`.

Dentro de la promesa, aunque sean auxiliares: `Event.Parent`, `ActorFrom` y `WithActor`, y los "helpers de disparo" (la fuente no los nombra; en el paquete raíz, `api/gopherscope.txt` trae `WithTrigger` y el tipo `Trigger`). No están en la tabla de arriba, así que la sección 2 les aplica por completo. Fuente: la misma línea de estado de BE-F4-008 (owner, 2026-11-29) y `api/gopherscope.txt`.
