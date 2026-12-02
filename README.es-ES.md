# GopherScope

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

GopherScope es una **biblioteca Go que lee los perfiles de pprof del propio proceso y devuelve una lista de problemas, cada uno con la función y la línea de su código, la evidencia y la corrección sugerida**. Se monta en una línea en `net/http`, chi, gin, echo, fiber y fasthttp, muestra el resultado en una página HTML y exporta en CSV, DOCX y PDF. Una CLI del mismo código analiza archivos de perfil ya recolectados.

> **Estado: v1.0.0, no publicada.** Las fases F0 a F4 están completadas en el código. La fase F5 (dashboards y v1.0) está en curso: 11 de sus 15 tareas están completadas. Las abiertas son BE-F5-010 (p99 del trace), BE-F5-014 (p99 de `rt.sched_latency`), BE-F5-015 (costo de CPU del resumen del trace) y BE-F5-011 (publicación), listadas en [`Arch/Plano/Backend/next_steps.md`](Arch/Plano/Backend/next_steps.md). La publicación depende de esas tareas y del owner, que crea las etiquetas en el orden de [`docs/api-stability.es-ES.md`](docs/api-stability.es-ES.md) §5. El 2026-11-29 el owner confirmó la promesa de compatibilidad, la licencia (Apache-2.0) y la ruta del módulo `github.com/fsvxavier/gopherscope`: ver [`docs/api-stability.es-ES.md`](docs/api-stability.es-ES.md) y [`LICENSE`](LICENSE) (`PLANO_STATUS.md`, `Arch/Plano/Backend/roadmap.md`).

## Instalación

```bash
go get github.com/fsvxavier/gopherscope
```

Requiere Go 1.26 o más reciente (ADR-0012).

API pública, lo que cubre la promesa de compatibilidad y lo que queda fuera de ella: [`docs/api-stability.es-ES.md`](docs/api-stability.es-ES.md).

## Uso desde la API de Go

```go
s, err := gopherscope.New(gopherscope.WithService("checkout"), gopherscope.WithLang("en-US"))
if err != nil {
	log.Fatal(err) // una configuración inválida falla aquí, con el nombre de la opción
}
r, err := s.Run(ctx, collector.Recipe{Name: "full", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
```

`New` no inicia ninguna goroutine. `Run` recolecta la receta en una sesión (una por proceso: una segunda llamada devuelve `ErrBusy`), la analiza y devuelve el `*report.Report`; `Analyze` analiza perfiles ya grabados. El texto legible sale en el idioma de `WithLang` (`pt-BR` por defecto). El ejemplo completo está en `examples/library` (módulo propio, con un `replace` hacia la raíz: `cd examples/library && go run .`). `Handler` y `HandlerAt` sirven la página y la API (F2); sin autorizador, toda ruta responde 403 (ADR-0011).

## Uso con HTTP

Un `http.Handler` monta la página y la API en `net/http` o en el framework que usa la aplicación. Este inicio rápido lo monta en `net/http`:

```go
package main

import (
	"errors"
	"log"
	"net/http"

	"github.com/fsvxavier/gopherscope"
)

// authorize rechaza todo hasta que el servicio reemplace esta función: sesión, token o red interna (docs/security.md).
func authorize(*http.Request) error { return errors.New("configure el autorizador") }

func main() {
	s, err := gopherscope.New(
		gopherscope.WithService("checkout"),
		gopherscope.WithAuthorizer(authorize),
	)
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/debug/gopherscope/", s.HandlerAt("/debug/gopherscope"))
	log.Fatal(http.ListenAndServe("127.0.0.1:8080", mux))
}
```

En `/debug/gopherscope/` la página lista las recetas e inicia una sesión; el informe sale en HTML, JSON y en los formatos exportados.

| Framework | Módulo | Documentación |
|---|---|---|
| `net/http`, chi v5 | `github.com/fsvxavier/gopherscope` | [`docs/integration.es-ES.md`](docs/integration.es-ES.md) |
| gin | `github.com/fsvxavier/gopherscope/adapters/gin` | [`docs/integration.es-ES.md`](docs/integration.es-ES.md) |
| echo v5 | `github.com/fsvxavier/gopherscope/adapters/echo` | [`docs/integration.es-ES.md`](docs/integration.es-ES.md) |
| echo v4 | `github.com/fsvxavier/gopherscope/adapters/echov4` | [`docs/integration.es-ES.md`](docs/integration.es-ES.md) |
| fiber v3 | `github.com/fsvxavier/gopherscope/adapters/fiber` | [`docs/integration.es-ES.md`](docs/integration.es-ES.md) |
| fiber v2 | `github.com/fsvxavier/gopherscope/adapters/fiberv2` | [`docs/integration.es-ES.md`](docs/integration.es-ES.md) |
| fasthttp | `github.com/fsvxavier/gopherscope/adapters/fasthttp` | [`docs/integration.es-ES.md`](docs/integration.es-ES.md) |

Guías: [`docs/integration.es-ES.md`](docs/integration.es-ES.md) (montaje en cada framework, prefijo y proxy) y [`docs/security.es-ES.md`](docs/security.es-ES.md) (autorización, límites, enmascaramiento de etiquetas y lo que el informe no trae).

## Exportación y CLI

| Formato | Ruta | Cómo sale |
|---|---|---|
| JSON | `GET /sessions/{id}/report.json` | siempre |
| CSV | `GET /sessions/{id}/report.csv` | predeterminado; 18 columnas (DER-02 §5) |
| DOCX | `GET /sessions/{id}/report.docx` | predeterminado; solo biblioteca estándar |
| PDF | `GET /sessions/{id}/report.pdf` | con `gopherscope.WithExporter(pdf.New())` |

Detalles en [`docs/export.es-ES.md`](docs/export.es-ES.md). La CLI `gopherscope analyze` analiza perfiles ya descargados, en JSON, HTML, CSV, DOCX o PDF, con códigos de salida para pipeline (`--fail-on`); véase [`docs/cli.es-ES.md`](docs/cli.es-ES.md). La integración con OpenTelemetry está en [`docs/opentelemetry.es-ES.md`](docs/opentelemetry.es-ES.md), y la stack local con sus seis dashboards está en [`examples/dashboards`](examples/dashboards/README.es-ES.md).

## Observabilidad y dashboards

El módulo `integrations/otel` (paquete `otelscope`, que usa solo la API de OpenTelemetry) vincula cada hallazgo al trace, en las métricas y en los logs, y registra el valor de la evidencia como métrica ([`docs/opentelemetry.es-ES.md`](docs/opentelemetry.es-ES.md); RFC-0014).

- [`examples/dashboards`](examples/dashboards) es una pila local (OpenTelemetry Collector, Prometheus, Loki, Tempo y Grafana, en `compose.yaml`) con seis dashboards de Grafana generados desde el catálogo de problemas: uno de visión general y uno por área (ADR-0026, RFC-0017).
- [`examples/otel-demo`](examples/otel-demo/README.es-ES.md) ejecuta los 22 códigos con cargas reales y envía su telemetría a OpenTelemetry, a la salida estándar o por OTLP/HTTP.
- `make live-dashboards` levanta la pila con Docker y comprueba que los paneles reciben datos. La pila y los dashboards están documentados en [`examples/dashboards/README.es-ES.md`](examples/dashboards/README.es-ES.md).

## Licencia

Licencia Apache 2.0; ver [`LICENSE`](LICENSE). Ruta del módulo: `github.com/fsvxavier/gopherscope`.

## Idioma de la documentación del código

Los comentarios godoc, los encabezados de archivo `.go` y los `README.md` de paquete están en **inglés**. El owner lo definió el 2026-11-25 (`AGENTS.md` §0, PRJ-08 §7), y la elección no cambia a mitad del proyecto. Los documentos del acervo, los mensajes y la interacción siguen en pt-BR.

## Resumen del producto

- **Qué analiza:** CPU, heap en las cuatro vistas, `allocs`, `goroutine`, `goroutineleak`, `block`, `mutex`, `threadcreate` y el trace de ejecución (PRJ-04 §1).
- **Costo de recolección:** ver [docs/overhead.es-ES.md](docs/overhead.es-ES.md). Con 100 mil goroutines vivas, una sesión de `goroutine` detiene el mundo unos 1,1 a 1,5 s (medido el 2026-11-29, sección 7.2). La página avisa por encima de 100 mil.
- **Qué encuentra:** 22 problemas en cinco áreas (PRJ-04 §3): CPU (función caliente, serialización, regex por solicitud, presión de GC, log, bucle sin bloqueo), memoria (fuga, asignación excesiva, lectura completa del archivo en memoria, escape al heap, concatenación en bucle), concurrencia (fuga de goroutines, bloqueo, contención de mutex, bloqueo en channel, falta de paralelismo, exceso de hilos), I/O (llamada externa lenta, pool de conexiones, N+1) y runtime (latencia de GC y del planificador).
- **Cómo señala:** cada problema trae la función, el archivo y la línea del código del usuario, no del runtime (ADR-0005), con severidad, confianza y la evidencia numérica.
- **Cómo lo explica:** traduce los números de pprof a texto legible, en pt-BR, en-US o es-ES: qué pasa, dónde, cuánto cuesta, por qué importa y qué hacer (RFC-0015).
- **Cómo decide:** por reglas documentadas y reproducibles; ninguna IA en el camino de decisión ni en la redacción del texto (ADR-0004).
- **Qué no es:** no es profiling continuo, no es trazado distribuido y no corrige código (PRJ-01 §5).

## Pila propuesta

- **Go 1.26 o más reciente** (ADR-0012).
- **Núcleo:** biblioteca estándar, `github.com/google/pprof/profile` y `golang.org/x/exp/trace` (ADR-0003, ADR-0007).
- **HTTP:** un `http.Handler`; adaptadores por framework en módulos Go separados (ADR-0002).
- **Página:** `html/template` y `embed`, autocontenida, sin recursos externos (ADR-0009).
- **Exportación:** CSV y DOCX solo con la biblioteca estándar; PDF en un módulo separado, en Go puro (ADR-0010).

## Reglas que valen en todo el código

- Endpoint cerrado por defecto: sin función de autorización, todo responde `403` (ADR-0011).
- Una sola sesión de recolección a la vez; `block` y `mutex` se encienden solo en la ventana y se restauran después (ADR-0006).
- Todo umbral de detector es configurable y está documentado (ADR-0013).
- Todo detector tiene un programa de prueba que demuestra que encuentra el defecto en la línea correcta (PRJ-08 §3).
- Toda ejecución de `go test` corre con `-race -timeout 30s`; cobertura mínima del 98% (PRJ-08 §2).
- Toda interacción es en portugués de Brasil; los identificadores y los códigos de problema están en inglés.

## Documentos de síntesis

| Documento | Contenido |
|---|---|
| [`PRD.es-ES.md`](PRD.es-ES.md) | requisitos de producto: problema, usuarios, módulos, recorridos, metas y fases |
| [`Architecture.es-ES.md`](Architecture.es-ES.md) | arquitectura de la biblioteca |

Son síntesis del acervo: cada afirmación apunta a su fuente, y la fuente prevalece si divergen.

## Por dónde empezar

1. [`Arch/Projeto/PRJ-04_DOMINIO_CATALOGO_DE_PROBLEMAS.md`](Arch/Projeto/PRJ-04_DOMINIO_CATALOGO_DE_PROBLEMAS.md): qué detecta la herramienta.
2. [`Arch/ADR/README.md`](Arch/ADR/README.md): las decisiones, todas aceptadas por el owner el 2026-11-25.
3. [`Arch/Projeto/PRJ-12_PESQUISA_E_FONTES.md`](Arch/Projeto/PRJ-12_PESQUISA_E_FONTES.md): lo que se verificó en la investigación y lo que quedó sin verificar.
4. [`AGENTS.md`](AGENTS.md): cómo ejecutar el Plan.
5. [`Arch/Plano/Backend/`](Arch/Plano/Backend/): roadmap, cola de 75 tareas y un archivo de ejecución por tarea en `Tarefas/`.

Fases: F0 Fundación → F1 Recolección y detectores (v0.1.0) → F2 HTTP e informe (v0.2.0) → F3 Exportación, trace, CLI y OpenTelemetry (v0.3.0) → F4 Madurez → F5 Dashboards y v1.0 (v1.0.0, en curso).

## Dónde está cada cosa

| Carpeta | Contenido |
|---|---|
| [`Arch/Projeto/`](Arch/Projeto/) | el qué y el porqué (`PRJ-NN`) |
| [`Arch/ADR/`](Arch/ADR/) | decisiones (`ADR-NNNN`) |
| [`Arch/RFC/`](Arch/RFC/) | diseño implementable de cada subsistema (`RFC-NNNN`) |
| [`Arch/DER/`](Arch/DER/) | modelo de datos del informe |
| [`Arch/Plano/`](Arch/Plano/) | roadmap, cola y tareas |
| [`Arch/Runbooks/`](Arch/Runbooks/) | guías de diagnóstico, una por problema |
| [`Arch/Diagramas/`](Arch/Diagramas/) | diagramas C4, de secuencia, de estados y ER |
| [`Arch/Concorrentes/`](Arch/Concorrentes/) | dosieres de herramientas relacionadas |

Regla de autoridad cuando dos documentos divergen: `ADR > RFC > DER > Projeto > Plano`.

## Validadores

```bash
python3 Arch/_tools/check_ids.py Arch
python3 Arch/Plano/check_order.py Arch/Plano/Backend
python3 Arch/Plano/check_tarefas.py Arch/Plano/Backend
```

Estado de las tareas en [`PLANO_STATUS.md`](PLANO_STATUS.md).
