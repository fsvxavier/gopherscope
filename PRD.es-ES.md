# PRD — Product Requirements Document de GopherScope

[English](PRD.md) · [Português (Brasil)](PRD.pt-BR.md) · [Español](PRD.es-ES.md)

**Versión:** 0.1 (propuesta) · **Fecha:** 2026-11-22 · **Dueño:** owner del proyecto

Este PRD reúne en un solo lugar qué es el producto, para quién es, qué debe hacer y cómo se mide el éxito. Es un **resumen**: cada sección apunta al documento de origen del acervo, que es quien manda. Si este texto y la fuente divergen, prevalece la fuente, según la regla `ADR > RFC > DER > Projeto > Plano`; la divergencia se registra como defecto del acervo.

Las rutas entre comillas invertidas (`Arch/...`) son relativas a la raíz del repositorio. El documento hermano es `Architecture.es-ES.md`.

---

## 1. Resumen

| Ítem | Definición | Fuente |
|---|---|---|
| Producto | biblioteca Go embebible que diagnostica problemas de rendimiento a partir de los perfiles de pprof | ADR-0001; PRJ-01 §2 |
| Tesis | lee los perfiles del propio proceso y devuelve una lista de problemas, cada uno con la función y la línea del código del usuario, la evidencia y la corrección sugerida | PRJ-01 §2 |
| Público | equipos que mantienen servicios HTTP en Go | PRJ-01 §3; PRJ-02 §1 |
| Entradas | handler HTTP embebido, API de Go y CLI sin conexión | PRJ-03 §1 |
| Salidas | página HTML, JSON, CSV, DOCX y PDF | PRJ-03 §3.4, §3.5 |
| Lo que no es | perfilado continuo, trazado distribuido, corrector de código | PRJ-01 §5 |

## 2. Problema

`pprof` entrega datos; transformar esos datos en un diagnóstico exige saber qué perfil recolectar, cómo leer los números y qué funciones del runtime son síntoma de qué. Ese conocimiento es escaso y desaparece en el momento del incidente. Las herramientas existentes o solo muestran los datos, o exigen infraestructura o contrato. Fuente: PRJ-01 §1; `Arch/Concorrentes/00_MATRIZ.md`.

## 3. Objetivos y no objetivos

### 3.1 Objetivos de producto

1. Detectar los 22 problemas del catálogo y señalar la función y la línea del código del usuario (PRJ-04 §3; ADR-0005).
2. Cubrir todos los perfiles del runtime: CPU, heap en sus cuatro vistas, `allocs`, `goroutine`, `goroutineleak`, `block`, `mutex`, `threadcreate` y trace (PRJ-04 §1).
3. Integrarse en una línea con `net/http`, chi, gin, echo, fiber y fasthttp (PRJ-06 §2).
4. Mostrar el resultado en una página HTML autocontenida y exportarlo en CSV, DOCX y PDF (ADR-0009, ADR-0010).
5. Ser seguro sin configuración: cerrado por defecto, con límites de uso (ADR-0011; PRJ-07).

### 3.2 No objetivos

- Almacenar historial o serie temporal de perfiles.
- Medir la latencia de una solicitud entre servicios.
- Diagnosticar lo que está fuera del proceso (red, base de datos, disco), más allá de mostrar que el proceso espera.
- Usar IA en el camino de decisión (ADR-0004).
- Depender de un binario externo (ADR-0003, ADR-0010).

## 4. Usuarios

| Persona | Qué quiere | Fuente |
|---|---|---|
| Desarrollador del servicio | encontrar el cuello de botella sin aprender a leer un flame graph | PRJ-02 §1 |
| SRE de guardia | un diagnóstico rápido y un archivo para el incidente | PRJ-02 §1 |
| Tech lead | un informe comparable entre versiones | PRJ-02 §1 |
| Integrador | montarla en cualquier framework y proteger el endpoint | PRJ-02 §1 |

## 5. Modelo de producto

### 5.1 Un pipeline, tres entradas

Recolección → normalización → detectores → informe → exportación. Las tres entradas (handler, API de Go, CLI) producen el mismo `Report` (PRJ-03 §1; DER-02).

### 5.2 Del síntoma a la receta

La persona elige el síntoma, no el perfil: CPU alta, memoria en aumento, latencia con CPU baja, pausas de GC, goroutines en aumento, servicio con bloqueo, o diagnóstico completo (PRJ-04 §4).

### 5.3 Severidad y confianza

Todo problema trae las dos. La confianza `high` es prueba; `medium` y `low` piden confirmación, y la guía del problema indica cómo hacerla (PRJ-04 §2).

## 6. Requisitos funcionales

Los requisitos completos están en PRJ-03 §3. Por módulo:

| Módulo | Lo esencial | Requisitos |
|---|---|---|
| M1 Recolección | todos los perfiles, ventana configurable, modo delta, una sesión a la vez, `block` y `mutex` solo en la ventana | PRJ-03/FR-001 a FR-010 |
| M2 Detectores | 22 problemas, atribución al marco del usuario, umbrales configurables | PRJ-03/FR-020 a FR-028 |
| M3 HTTP | un `http.Handler`, adaptadores, sesión asíncrona, prefijo configurable | PRJ-03/FR-030 a FR-034 |
| M4 Informe | página autocontenida, resumen primero, flame graph, dos idiomas, comparación, texto humanizado de cada problema (RFC-0015) | PRJ-03/FR-040 a FR-047 |
| M5 Exportación | JSON, CSV, DOCX, PDF | PRJ-03/FR-050 a FR-053 |
| M6 Trace | ventana corta, grabador de vuelo, tres detectores | PRJ-03/FR-055 a FR-057 |
| M7 CLI y operación | análisis sin conexión, recolección remota, autorización, límites, auditoría, disparo automático | PRJ-03/FR-060 a FR-073 |
| M8 OpenTelemetry | módulo separado, solo la API de OTel; spans, métricas y logs de los hallazgos; correlación con el trace por etiquetas de pprof y, en la F5, por las métricas y los logs; seis dashboards de Grafana y una pila local (ADR-0026) | PRJ-03/FR-080 a FR-084 |

## 7. Recorridos de referencia

J1 API lenta con CPU alta · J2 memoria en aumento hasta OOM · J3 latencia alta con CPU baja · J4 servicio con bloqueo · J5 informe para el incidente · J6 análisis sin conexión (PRJ-02 §2).

## 8. Requisitos no funcionales

| Tema | Requisito | Fuente |
|---|---|---|
| Costo en reposo | ninguna goroutine y ningún muestreo extra sin sesión activa | PRJ-09 §1 |
| Costo en sesión | limitado a la ventana; perfiles caros con aviso | PRJ-09 §2 |
| Dependencias | módulo raíz con dos dependencias externas | PRJ-05 §3 |
| Versión de Go | mínimo 1.26 | ADR-0012 |
| Calidad | `-race` en toda prueba; cobertura de 98% | PRJ-08 §2 |
| Determinismo | los mismos perfiles generan el mismo informe | ADR-0004 |

## 9. Reglas de dominio que el producto nunca rompe

1. Ningún problema sin ubicación y sin evidencia numérica.
2. La fuga solo se establece por comparación entre instantáneas, o por el perfil `goroutineleak`.
3. El perfil `mutex` señala el `Unlock`, y el informe lo dice.
4. Un perfil recolectado durante el calentamiento rebaja la confianza de los detectores de régimen.

Fuente: PRJ-04 §6.

## 10. Posicionamiento

Diagnóstico embebido: entre el visor que no concluye nada y la plataforma que exige infraestructura o contrato. Convive con las plataformas de perfilado continuo en lugar de competir con ellas. Fuente: `Arch/Concorrentes/99_IMPLICACOES.md` §1.

## 11. Fases e hitos de entrega

| Fase | Entrega | Hito |
|---|---|---|
| F0 Fundación | base comprobable | — |
| F1 Recolección y detectores | diagnóstico por la API de Go | MS-01, v0.1.0 |
| F2 HTTP e informe | página en todos los frameworks | MS-02, v0.2.0 |
| F3 Exportación, trace, CLI y OpenTelemetry | CSV, DOCX, PDF, trace, CLI, OpenTelemetry | MS-03, v0.3.0 |
| F4 Madurez | comparación, extensión, disparo automático, recolección remota, costo medido, calibración, matriz de versiones de Go, API y esquema congelados | — (API congelada, sin etiqueta) |
| F5 Dashboards y v1.0 | hallazgo ligado al trace, evidencia como métrica, stack local de observabilidad, demostración de los 22 códigos, dashboards de Grafana, investigación del p99 del trace, ejemplos de los tres códigos de trace, ubicación de `rt.sched_latency` corregida en la raíz, p99 de `rt.sched_latency` solo con las esperas del programa, publicación | MS-04, v1.0.0 (en curso) |

74 tareas, 133,5 personas-día estimadas. El 2026-12-01, 70 de las 74 tareas están completadas: todas las de F0 a F4 y 10 de las 14 de F5. Las abiertas son BE-F5-009 (con el PR abierto), BE-F5-010, BE-F5-014 y BE-F5-011, que publica la v1.0.0. Fuente: `Arch/Plano/Backend/next_steps.md` (encabezado), `Arch/Plano/Backend/roadmap.md` §2, §5 y `PLANO_STATUS.md`.

## 12. Métricas de éxito

Todo defecto sembrado se encuentra en la línea correcta; ningún problema grave en un servicio de referencia sano; menos de dos minutos desde la página hasta el informe; una importación y una línea para adoptarla. Son hipótesis por confirmar. Fuente: PRJ-01 §6.

## 13. Riesgos principales

Falso positivo (PRJ-11/R-DET-01), nombres del runtime que cambian entre versiones de Go (R-DET-03), lector de trace experimental (R-DEP-01), endpoint expuesto (R-SEG-01) y la recolección empeorando el incidente (R-OPE-01). El registro completo está en PRJ-11.

## 14. Dónde está el detalle

| Tema | Documento |
|---|---|
| Qué detecta | PRJ-04 |
| Cómo detecta | RFC-0004 a RFC-0008 |
| Cómo se integra | PRJ-06; RFC-0009 |
| Cómo exporta | RFC-0011 |
| Seguridad | PRJ-07; RFC-0012 |
| Qué se investigó | PRJ-12 |
| Cómo corregir cada problema | `Arch/Runbooks/README.md` |
