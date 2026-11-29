# Versiones de Go soportadas y perfiles grabados

[English](go-versions.md) · [Português (Brasil)](go-versions.pt-BR.md) · [Español](go-versions.es-ES.md)

Este documento dice qué versiones de Go soporta GopherScope, qué cambia entre ellas en los perfiles que leen los detectores, y el
procedimiento para añadir una versión nueva. Base: ADR-0012 (versión mínima y política de soporte), RFC-0003 §5 R6 (símbolos
versionados), PRJ-08 §3 (programas de prueba y perfiles grabados) y PRJ-12 §2 V9 (nombres del runtime verificados).

## 1. Versiones soportadas

| Versión | Papel | Perfiles grabados | Toolchain usada en la grabación |
|---|---|---|---|
| go1.26 | mínima (ADR-0012) | `make record` con `GOTOOLCHAIN=go1.26.5` | go1.26.5 |
| go1.27 | soportada | `make record` con `GOTOOLCHAIN=go1.27.4` | go1.27.4 |

La versión mínima es la del ADR-0012. Retirar go1.26 del soporte es decisión del owner, mediante un ADR nuevo; la tarea no hace eso.
La toolchain de grabación es la última corrección disponible de cada línea en el momento de la regrabación (BE-F4-007). Cada entrada
de `MANIFEST.json` registra la versión exacta, con el parche, que grabó el archivo.

## 2. Qué cambia entre las versiones

- **Perfiles disponibles.** El perfil `goroutineleak` existe solo en go1.27, con el experimento del runtime (ADR-0008 §5). En go1.26
  aparece marcado como `unavailable` en `MANIFEST.json`, y no como archivo ausente. Las pruebas por paquete de los detectores leen
  `goroutineleak` solo en la versión que lo tiene (`detector/conc/recorded_test.go`).
- **Nombres del runtime y de la biblioteca estándar.** Los nombres de la tabla V9 (PRJ-12 §2) que muestrean los programas de prueba
  aparecen en los perfiles de las dos versiones. Dos excepciones: `runtime.scanobject`, que no aparece en ninguna de las dos, y
  `queueForIdleConn`, que ningún programa de prueba muestreó (ver el punto siguiente). `internal/sync.(*Mutex)` y `sync.(*Mutex).Lock`
  aparecen en las dos. Ninguna entrada del catálogo tiene hoy límite de versión (`Since` y `Until` vacíos): `symcheck` no encontró
  ningún símbolo que necesite variante por versión.
- **La presencia en un perfil no prueba la ausencia en el binario.** `net/http.(*Transport).queueForIdleConn` no aparece en ningún
  perfil grabado. Eso solo dice que el programa de prueba no lo muestreó. Para un nombre del runtime o de la biblioteca estándar, la
  verificación en el código fuente de la versión (`go doc` o el código de Go) sigue valiendo.

## 3. Grabar, verificar y comprobar

```bash
GOTOOLCHAIN=go1.26.5 make record     # graba los perfiles y trazas de go1.26 y actualiza internal/testprog/MANIFEST.json
GOTOOLCHAIN=go1.27.4 make record     # lo mismo para go1.27
make record-check                    # comprueba los sha256 de MANIFEST y ejecuta go run ./tools/symcheck
go run ./tools/symcheck              # solo los catálogos de símbolos contra los perfiles de cada versión soportada
```

- Un perfil grabado no se edita a mano (AGENTS.md §6). `make record-check` falla si el `sha256` de un archivo no coincide con el de
  `MANIFEST.json`.
- El binario del grabador usa la toolchain con la que fue construido, y `GOTOOLCHAIN` define esa toolchain en `go build`. Verifique la
  versión exacta en `MANIFEST.json` (campo `go`) después de cada grabación.
- `make record` regraba los archivos de todos los programas de prueba. Para un solo programa, `tools/record only <prog>` (BE-F4-006).

### Entradas que symcheck no comprueba

`symcheck` comprueba los símbolos del runtime y de la biblioteca estándar contra los perfiles. Dos situaciones quedan fuera de la
comprobación bloqueante y aparecen en la salida como `não conferido` (no verificado):

- **Bibliotecas de terceros** (`go.uber.org/zap`, `github.com/rs/zerolog`, `github.com/sirupsen/logrus`, `github.com/json-iterator/go`,
  `github.com/goccy/go-json`, `github.com/bytedance/sonic`, `google.golang.org/protobuf`). Ningún programa de prueba las usa.
- **`encoding/xml` y `encoding/gob`** (biblioteca estándar). Ningún programa de prueba las usa. Están en `notSampled` en
  `tools/symcheck/main.go`, con el motivo.

Una entrada sale de esta lista cuando un programa de prueba empieza a llamar a la función. Añadir un programa de prueba es un cambio
del corpus, y se revisa.

## 4. Procedimiento para una versión nueva de Go

1. Obtener la toolchain de la versión nueva por la versión fijada (la misma regla de dependencias de ADR-0015 y AGENTS.md §6: nada de
   `@latest`) y comprobarla con `GOTOOLCHAIN=go1.28.X go version`.
2. Grabar con la versión nueva: `GOTOOLCHAIN=go1.28.X make record`. Compruebe en `MANIFEST.json` que el campo `go` muestra `go1.28.X`.
3. Ejecutar `make record-check`. Si `symcheck` señala un símbolo que no aparece en la versión nueva, cambió de nombre o salió del
   perfil. Compruébelo en el código fuente de la versión (`go doc` o el código del runtime) y cree la variante con `Since` y `Until`
   en el catálogo de `detector/symbols.go`, sin regex (RFC-0003 §5 R6). La regla de un detector no cambia por esto.
4. Ejecutar la matriz: `GOTOOLCHAIN=go1.28.X go test -race -timeout 30s ./...` y `GOTOOLCHAIN=go1.28.X go test -tags=integration -race
   -timeout 30s ./...`. Las pruebas `recorded_test.go` de cada detector deben pasar en la versión nueva.
5. Actualizar `Arch/Projeto/PRJ-12-*.md` §2 V9 con los nombres verificados en la versión nueva, y este documento (la tabla de la
   sección 1).
6. Incluir la versión en:
   - `supportedVersions` en `tools/symcheck/main.go`;
   - `supportedGoVersions` en `internal/testprog/recorded_matrix_test.go`;
   - la matriz `go:` de los jobs `test` y `go-matrix` en `.github/workflows/ci.yml`;
   - la tabla de versiones del README, si existe.
   Las dos listas del código tienen la misma información en dos lugares. Mientras no haya una sola, las dos cambian juntas.
7. Ejecutar los validadores del acervo (`make acervo-check`) y abrir el PR con el ID de la tarea y los ADR y RFC citados.

## 5. Fuera de alcance

Versiones anteriores a la mínima del ADR-0012. El aviso de "versión de Go no soportada" cuando un perfil trae una versión anterior a la
mínima todavía no existe en el código: la tarea BE-F4-007 preveía la prueba, pero el aviso no está en su lista `Arquivos:`.
