# Exportación del informe

[English](export.md) · [Português (Brasil)](export.pt-BR.md) · [Español](export.es-ES.md)

El informe de una sesión sale en cuatro formatos, todos por la propia página y por la API HTTP (RFC-0009 §4.2, RFC-0011). La tabla muestra lo que trae cada uno y cómo se obtiene.

| Formato | Ruta | Cómo se registra | Tipo de contenido | Para qué |
|---|---|---|---|---|
| JSON | `GET /sessions/{id}/report.json` | siempre | `application/json` | contrato de máquina (DER-01, DER-02) |
| CSV | `GET /sessions/{id}/report.csv` | predeterminado | `text/csv; charset=utf-8` | una fila por problema, para hoja de cálculo |
| DOCX | `GET /sessions/{id}/report.docx` | predeterminado | `application/vnd.openxmlformats-officedocument.wordprocessingml.document` | documento para leer y adjuntar |
| PDF | `GET /sessions/{id}/report.pdf` | con `gopherscope.WithExporter(pdf.New())` | `application/pdf` | documento de lectura fija |

Sin el exportador de PDF registrado, el enlace al PDF no aparece en la página y `GET report.pdf` responde `404` con el código `exporter_unavailable`. El mensaje de error indica qué importar.

## Registrar el PDF

El PDF vive en un módulo propio, `github.com/fsvxavier/gopherscope/exporters/pdf`, para que el módulo raíz no dependa de la biblioteca de PDF (ADR-0010). Para registrarlo:

```go
import (
	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/exporters/pdf"
)

s, err := gopherscope.New(
	gopherscope.WithService("checkout"),
	gopherscope.WithAuthorizer(auth),
	gopherscope.WithExporter(pdf.New()),
)
```

Los ejemplos en `examples/` hacen esto: `examples/nethttp/main.go`, `examples/gin/main.go` y los otros seis frameworks. La prueba de extremo a extremo (`tools/e2e/export_test.go`) descarga los cuatro formatos de cada ejemplo y falla con `404 exporter_unavailable` en el ejemplo que pierde la línea de `WithExporter`.

## Nombre del archivo

El `Content-Disposition` de la exportación tiene el formato:

```
gopherscope-<serviço>-<AAAAMMDD-HHMMSS>-INTERNO.<extensão>
```

`<serviço>` es el valor de `WithService` en minúsculas, solo con letras y dígitos ASCII (lo demás se convierte en guion, sin guiones en los extremos, hasta 64 caracteres); sin servicio, se usa `unknown`. La fecha es el fin de la sesión en UTC.

El sufijo `-INTERNO` avisa que el archivo es un documento interno: trae nombres de función, de archivo y de línea del código del usuario (ADR-0011, PRJ-07). No lo publique fuera del equipo sin revisar el contenido.

## CSV

El CSV empieza con un BOM UTF-8, para que Excel lea los acentos, y tiene una fila de encabezado con 18 columnas, en este orden (DER-02 §5, que es el contrato: una columna nueva es un nuevo esquema, no una edición):

| # | Columna | # | Columna |
|---|---|---|---|
| 1 | `session_id` | 10 | `line` |
| 2 | `service` | 11 | `attribution` |
| 3 | `finished_at` | 12 | `profile` |
| 4 | `code` | 13 | `metric` |
| 5 | `subtype` | 14 | `value` |
| 6 | `severity` | 15 | `unit` |
| 7 | `confidence` | 16 | `threshold` |
| 8 | `function` | 17 | `title` |
| 9 | `file` | 18 | `fix` |

Cada problema se convierte en una fila, en el orden del informe. Un informe sin problemas genera el archivo con solo el encabezado, y `encoding/csv` lee los dos casos.

Una celda de texto que la hoja de cálculo leería como fórmula (el primer carácter, después de espacios y caracteres de control, es `=`, `+`, `-` o `@`) recibe un apóstrofo al frente, para que no se ejecute. El contenido se mantiene; los números no cambian.

### Tabla de un perfil

`?table=top` cambia el CSV por la tabla de un perfil: hasta 20 funciones, en el orden de `flat` del perfil, con las columnas `function`, `flat`, `flat_pct`, `cum`, `cum_pct` y `origin`. El perfil se elige con `profile`:

```
GET /sessions/{id}/report.csv?table=top&profile=cpu
```

Otro valor de `table` responde `404 not_found`, y un perfil que la sesión no recolectó también responde `404 not_found`.

## Idioma

`?lang=` elige el idioma del texto de cualquier formato (`pt-BR`, `en-US` o `es-ES`); un valor desconocido cae en el idioma del `Scope` (`WithLang`). El JSON guarda los textos ya preparados en el idioma de la sesión y no cambia con `?lang=`.

## Garantías verificadas

- Los bytes del DOCX y del PDF servidos por HTTP son los mismos que la exportación del mismo JSON hecha en el proceso, en los ocho ejemplos de framework (`TestExportAllFrameworks`). El DOCX se arma solo con la biblioteca estándar y tiene las partes `[Content_Types].xml`, `_rels/.rels`, `word/_rels/document.xml.rels`, `word/document.xml` y `word/styles.xml`.
- El PDF empieza con `%PDF-` y termina con `%%EOF`, y el `Content-Type` es `application/pdf`.
- La apertura del DOCX y del PDF en lectores reales es la prueba manual de BE-F3-002 y BE-F3-003; esta guía no la sustituye.
