# Próximos pasos

[English](NEXT_STEPS.md) · [Português (Brasil)](NEXT_STEPS.pt-BR.md) · [Español](NEXT_STEPS.es-ES.md)

Este archivo lista lo que viene después de la línea v1.0.0: los pasos de release que faltan, las mediciones que no se hicieron, la deuda
técnica conocida, lo que quedó fuera de la v1 y las mejoras planeadas. El alcance del producto y los riesgos están en
`Arch/Projeto/PRJ-01_VISAO_E_POSICIONAMENTO.md` y `Arch/Projeto/PRJ-11_RISCOS.md`.

**Estado (2026-11-29):** F0 a F4 están completadas. La release no está publicada: la etiqueta `v1.0.0` la crea el owner, después de los
pasos de la §1.

## 1. Pasos de release (owner)

Confirmados por el owner el 2026-11-29: la promesa de compatibilidad (`docs/api-stability.es-ES.md` §2), la licencia (Apache-2.0) y la
ruta del módulo (`github.com/fsvxavier/gopherscope`).

Las etiquetas se crean en este orden:

1. Crear la etiqueta `v1.0.0` del módulo raíz.
2. En cada satélite (`adapters/*`, `exporters/pdf`, `integrations/otel`, `cmd/gopherscope`), cambiar el `go.mod` para exigir
   `github.com/fsvxavier/gopherscope v1.0.0` y quitar la directiva `replace`. `TestNoReplaceInPublishedModules` se ejecuta en este paso
   con `GOPHERSCOPE_RELEASE=1`; sin la variable se omite, porque antes de la etiqueta los satélites todavía necesitan el `replace`.
3. Crear la etiqueta `<módulo>/v1.0.0` de cada satélite.

Antes de la primera etiqueta, verificar que los gates de release pasan (`make test lint archtest doc-check acervo-check coverage-check
rbcheck tidy-check apicheck record-check`) y que el gate de la F4 de `Arch/Plano/Backend/roadmap.md` §4 se cumple.

## 2. Superficie pública

Los identificadores exportados que no forman parte de la promesa de compatibilidad están listados en `docs/api-stability.es-ES.md`
§6. Se mantienen en la v1.0.0, porque eliminar un identificador exportado es un cambio incompatible, y no tienen garantía.

Decidido por el owner el 2026-11-29: `Event.Parent` del paquete raíz (un contexto guardado en un struct), `ActorFrom` y `WithActor`, y
los auxiliares de disparo `Trigger.Condition`, `GoroutinesAbove`, `GrowingFor`, `HeapAbove` y `AnyOf` quedan dentro de la promesa de
compatibilidad de la v1.0.0. Los campos de `report.Text` también están en la promesa.

El módulo de OpenTelemetry exporta `ScopeVersion` como `1.0.0` en esta release.

## 3. Mediciones cerradas en BE-F4-008

Los tres puntos de esta sección (meta de costo, perfiles grandes, pausa del mundo del `goroutine`) se midieron en BE-F4-008, antes del merge, como exige la puerta de la v1.0.0 (roadmap §4). Los números y el método están en [docs/overhead.es-ES.md](docs/overhead.es-ES.md) §7. La sección se mantiene para que los enlaces de los documentos sigan válidos.

- **p99 del trace por encima de 10%, no cumplido (decisión del owner, 2026-11-29).** En la ronda r3 de `docs/overhead.es-ES.md` §7.1 el `uso-trace` llega a +32,3% de p99 sin deriva que lo explique (deriva −5%); también pasa de 10% en la r2, dentro de la deriva. Queda para investigar **antes de la v1**, en la tarea BE-F5-010 (`Investigar e reduzir o p99 do trace`, en `Arch/Plano/Backend/next_steps/F5.md`). La F5 es el gate de la v1.0.0: la BE-F5-011 (`Publicar a v1.0.0`, hito MS-04) depende de la BE-F5-010. Datos: `docs/overhead/uso-r1.json`, `uso-r2.json`, `uso-r3.json`.

## 4. Deuda técnica conocida

- Los textos del catálogo se generan con una plantilla por código de problema. La redacción varía según el idioma y todavía puede
  necesitar revisión de un hablante nativo de cada idioma (RFC-0015).
- El paquete `tracex` depende de `golang.org/x/exp/trace`, que es experimental (ADR-0007). La promesa de `docs/api-stability.es-ES.md`
  lo excluye mientras eso valga.
- El lector del JSON rechaza toda versión de esquema distinta de 1, sin ruta de migración. Una ruta de migración solo hará falta cuando
  exista el esquema 2.
- Los gates de release dependen de marcadores de texto en `docs/` (`internal/archtest.TestNoTODOInPublicDocs`). Detectan puntos
  abiertos en los documentos, pero no comprueban la calidad del texto.
- El gate de mutación de `detector/rt` depende del `--timeout-coefficient` de `tools/mutation/run.sh`. Con el valor por defecto de
  gremlins, los mutantes que alargaban un bucle se contaban como timeout y salían de la eficacia (BE-F4-008).

## 5. Planeado, fuera de la v1

Vienen de `Arch/Projeto/PRJ-06_INTEGRACOES_COM_FRAMEWORKS.md` §4, y no forman parte de la v1.0.0:

- Adaptadores para hertz, beego, go-zero, kratos y GoFrame. Existen y están activos (PRJ-12 §3.4), pero cada uno es un módulo nuevo en
  `adapters/` y entra por pedido.
- Soporte de la señal de profiles de OpenTelemetry. Hoy la integración usa solo trazas, métricas y registros (ADR-0016).
- Persistencia de sesiones e informes en disco. Hoy el almacenamiento que ofrece la API pública es en memoria (`httpapi.NewMemStore`).

Ya decidido o mantenido en la v1, por eso fuera de esta lista: adaptadores para echo v4 y echo v5 (decisión del owner de 2026-11-27,
PRJ-06 §4), y el adaptador de fiber v2, mantenido junto al de fiber v3 (propuesta en PRJ-06 §4).

## 6. Mejoras a considerar después de la v1

- Ejecutar el gate de mutación también sobre `analysis/**`, y no solo sobre `detector/**` (ADR-0019 fija el gate en `detector/**`).
- Medir el costo de la página y de la exportación en un servicio de referencia real, y publicar los números en `docs/overhead.es-ES.md`
  con el comando que los generó.
- Montar una verificación de compatibilidad del JSON del informe contra la versión menor anterior, para que la promesa de
  `docs/api-stability.es-ES.md` §2 la compruebe una herramienta, y no solo el archivo dorado congelado.
