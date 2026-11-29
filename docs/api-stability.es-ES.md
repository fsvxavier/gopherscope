# Estabilidad de la API

[English](api-stability.md) · [Português (Brasil)](api-stability.pt-BR.md) · [Español](api-stability.es-ES.md)

> **Estado: propuesta, pendiente de confirmación del owner.** La sección 2 es la promesa de compatibilidad de la v1.0.0, tal como
> se propone en la BE-F4-008 (laguna 1). No tiene validez hasta que el owner la confirme. La etiqueta `v1.0.0` no se crea antes de
> esa confirmación, y la licencia y la ruta del módulo también deben confirmarse (laguna 3).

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
quien lee, no bibliotecas.

## 2. Promesa de compatibilidad (propuesta)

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
- Números de rendimiento, incluidas las mediciones de costo de `docs/overhead.md`.
- El diseño de la página HTML, del PDF y del DOCX, y el texto de los registros (logs).
- Versiones de Go fuera de la matriz soportada en `docs/go-versions.md`.
- Dependencias de los módulos satélite más allá de las versiones mínimas registradas en el `go.mod` de cada uno.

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
| Satélites publicados sin `replace` y con una versión de la raíz | `internal/archtest.TestNoReplaceInPublishedModules`, `TestModulesRequireSameRoot` |

## 5. Antes de la v1.0.0

La etiqueta solo se crea cuando se cumplen todos estos puntos:

- el owner confirma la sección 2 (este documento);
- el owner responde las preguntas de licencia y de ruta del módulo (laguna 3 de la BE-F4-008);
- los satélites exigen la release de la raíz y no tienen directiva `replace` (`TestNoReplaceInPublishedModules`);
- están tomadas las decisiones sobre la superficie pública listadas en `NEXT_STEPS.md`.
