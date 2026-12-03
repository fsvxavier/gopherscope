# Architecture.es-ES.md — GopherScope

[English](Architecture.md) · [Português (Brasil)](Architecture.pt-BR.md) · [Español](Architecture.es-ES.md)

**Versión:** 0.1 (propuesta) · **Fecha:** 2026-11-22 · **Revisión:** 2026-12-02 (F5: dashboards, hallazgos ligados al trace y p99 del trace medido en BE-F5-010, mediana +1,9%; todas las tareas completadas; las etiquetas de la v1.0.0 esperan al owner)

Este documento es el mapa de la arquitectura para quien va a construir la biblioteca: qué existe, cómo se conectan las partes y qué ADR o RFC fija cada punto. Es un **resumen** de PRJ-05, de los ADR y de los RFC. No decide nada nuevo: si diverge de la fuente citada, prevalece la fuente (`ADR > RFC > DER > Projeto > Plano`), y la divergencia es un defecto del acervo. Lo que el producto debe hacer está en `PRD.es-ES.md`.

---

## 1. Visión en una página

- **Biblioteca Go embebible**, con una CLI construida con el mismo código (ADR-0001).
- **Núcleo sin framework:** un `http.Handler`; un módulo Go por adaptador (ADR-0002).
- **Perfiles leídos con `github.com/google/pprof/profile`**, sin subproceso (ADR-0003).
- **Detección determinista por reglas**; ninguna IA en el camino de decisión (ADR-0004).
- **Atribución al marco del usuario:** función, archivo y línea del código del servicio (ADR-0005).
- **Recolección en proceso**, una sesión a la vez, `block` y `mutex` solo en la ventana (ADR-0006).
- **Trace** recolectado por la biblioteca estándar y leído con `golang.org/x/exp/trace`, aislado (ADR-0007).
- **Fuga de goroutines** por el perfil del runtime cuando existe, con una heurística de crecimiento (ADR-0008).
- **HTML autocontenido**, generado en el servidor (ADR-0009).
- **CSV y DOCX** con la biblioteca estándar; **PDF** en un módulo separado (ADR-0010).
- **Cerrado por defecto** (ADR-0011). **Go 1.26** como mínimo (ADR-0012). **Umbrales configurables** (ADR-0013).
- **Texto humanizado:** cada problema se convierte en texto en lenguaje sencillo (qué, dónde, cuánto cuesta, por qué importa, qué hacer), mediante un catálogo determinista con números formateados por idioma (RFC-0015).
- **Observabilidad:** el módulo de OpenTelemetry vincula cada hallazgo al trace y registra el valor de la evidencia como métrica (RFC-0014). Seis dashboards de Grafana, generados desde el catálogo, y una pila local en `examples/dashboards` (ADR-0026, RFC-0017).

## 2. Contexto del sistema (C4 nivel 1)

```mermaid
flowchart LR
  P[Dev, SRE, Tech lead] -->|HTTPS| GS
  subgraph SVC[Servico Go do usuario]
    APP[Aplicacao] -->|monta o handler| GS[GopherScope]
    GS -->|le perfis| RT[Runtime do Go]
  end
  GS -->|pergunta se pode| AUTH[Autenticacao do servico]
  P -->|arquivos de perfil| CLI[gopherscope CLI]
```

Detalle en `Arch/Diagramas/c4/c4-1-contexto.md`.

## 3. Organización del repositorio

El árbol completo y las seis reglas de dependencia están en PRJ-05 §3. En resumen: módulo raíz (`collector`, `analysis`, `detector`, `tracex`, `report`, `render`, `httpapi`), `adapters/<framework>`, `exporters/pdf` e `integrations/otel` como módulos separados, `cmd/gopherscope`, `internal/testprog` y `tools/` (herramientas de desarrollo). El catálogo de texto humanizado está en `report/` (RFC-0015). La pila local de observabilidad y los dashboards de Grafana están en `examples/dashboards`, que es un ejemplo de configuración y no un módulo Go (ADR-0026).

## 4. Pipeline

| Etapa | Paquete | Fuente |
|---|---|---|
| Recolección | `collector` | RFC-0002 |
| Normalización | `analysis` | RFC-0003 |
| Detección | `detector/{cpu,mem,conc,ioint,rt}` | RFC-0004 a RFC-0008 |
| Informe | `report` | DER-02 |
| Presentación | `render/*`, `exporters/pdf` | RFC-0010, RFC-0011 |

Cada etapa depende solo de la anterior. Los detectores no leen el runtime: reciben un `ProfileView`, lo que los hace comprobables con perfiles grabados.

## 5. Ciclo de una sesión por la página

1. `POST /sessions` con la receta; el handler autoriza, verifica los límites y devuelve el identificador (RFC-0009 §4.2; RFC-0012 §5).
2. En segundo plano, el colector activa `block` y `mutex`, inicia la CPU, toma las instantáneas iniciales, espera la ventana, detiene todo, restaura las tasas y recolecta `goroutineleak` al final (RFC-0002 §5).
3. `analysis` arma el `Bundle`; los detectores producen los problemas; el posprocesamiento fusiona y ordena (RFC-0003 §5).
4. La página consulta el estado y, al final, muestra el informe y los botones de exportación (RFC-0010).

Secuencia en `Arch/Diagramas/sequencia/01-sessao-de-diagnostico.md`; estados en `Arch/Diagramas/estados/01-sessao.md`.

## 6. Detectores

| Área | Problemas | Perfiles | RFC |
|---|---|---|---|
| CPU | 6 | `cpu` | RFC-0004 |
| Memoria | 5 | `heap`, `allocs` | RFC-0005 |
| Concurrencia | 5 (+1 por trace) | `goroutine`, `goroutineleak`, `block`, `mutex`, `threadcreate` | RFC-0006 |
| E/S e integración | 3 | `goroutine`, `block`, `cpu` | RFC-0007 |
| Runtime | 2 | `trace` | RFC-0008 |

El catálogo está en PRJ-04 §3. Los nombres de función del runtime que busca cada detector se guardan en un catálogo versionado por versión de Go (RFC-0003 §5 R6), porque cambian: `runtime.scanobject` no existe en Go 1.27 (PRJ-12 §2 V9).

## 7. Integración HTTP

Todos los frameworks evaluados aceptan un `http.Handler` directamente o mediante un conversor oficial; cada adaptador registra la ruta y delega (PRJ-06 §2; RFC-0009 §5 R5). La sesión es asíncrona para no depender de una conexión larga (RFC-0009 §3).

## 8. Datos

Sin base de datos. El modelo es el `Report` (DER-02). Las sesiones se guardan en memoria, con límite; nada se escribe en disco (RFC-0012 §5 R6).

## 9. Seguridad

Cerrado por defecto, autorización provista por el servicio, límites de frecuencia y de ventana, enmascarado de etiquetas, sin línea de comandos ni entorno en el informe, y página sin recursos externos (PRJ-07; RFC-0012).

## 10. Operación

Ningún costo sin sesión activa; los perfiles caros vienen con un aviso; una sesión a la vez; disparo automático opcional en F4 (PRJ-09). El costo se midió en `docs/overhead.es-ES.md`, sección 7.1: el aumento de CPU por fase quedó por debajo del límite de 5 puntos de PRJ-09 §2 en las tres rondas, leído en puntos de un núcleo, como decidió el owner el 2026-11-29. El límite candidato de 10% en p99 no lo cumple el trace (`uso-trace`, ronda r3, +32,3%); el owner envió ese punto a la tarea BE-F5-010, antes de la v1.0.0. El 2026-12-01 esa tarea seguía abierta.

## 11. Calidad

Tres capas de prueba por detector: un perfil sintético, un perfil grabado y un programa de prueba en vivo con la línea esperada marcada (PRJ-08 §3). `-race` en toda prueba y cobertura de 98% (PRJ-08 §2). Mutation testing diario con puerta en `detector/**` (ADR-0019). Documentación godoc obligatoria (PRJ-08 §7).

## 12. Índice de decisiones por tema

| Tema | ADR | RFC |
|---|---|---|
| Forma del producto | ADR-0001 | RFC-0001, RFC-0013 |
| Módulos y frameworks | ADR-0002, ADR-0017 | RFC-0009, RFC-0001 |
| OpenTelemetry | ADR-0016 | RFC-0014 |
| Dashboards y pila local | ADR-0026 | RFC-0017 |
| Proceso de los agentes | ADR-0015 | — |
| Lectura de perfiles | ADR-0003 | RFC-0003 |
| Detección | ADR-0004, ADR-0013 | RFC-0004 a RFC-0008 |
| Función y línea | ADR-0005 | RFC-0003 |
| Recolección | ADR-0006, ADR-0008 | RFC-0002, RFC-0006 |
| Trace | ADR-0007 | RFC-0008 |
| Informe y exportación | ADR-0009, ADR-0010 | RFC-0010, RFC-0011 |
| Texto humanizado de los problemas | ADR-0004, ADR-0005 | RFC-0015 |
| Calidad de las pruebas | ADR-0019 | — |
| Seguridad | ADR-0011 | RFC-0012 |
| Dependencias e infraestructura | ADR-0017, ADR-0018 | RFC-0001 |
| Versión de Go | ADR-0012 | RFC-0001 |
| Acervo documental | ADR-0014 | — |
