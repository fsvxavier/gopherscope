# library

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

El ejemplo library usa la API pública de GopherScope en su forma más sencilla: `New`, `Run` y el informe JSON de una sesión de CPU.

## Qué muestra

`gopherscope.New` construye un `Scope` con el idioma del texto, y `Scope.Run` recoge un perfil de CPU durante dos segundos y devuelve el
informe (RFC-0001 §4.1, ADR-0001). El programa planta un bucle ocupado en su propio paquete `main`, en la función `spin`. La biblioteca excluye
los marcos de su propio módulo y conserva los de este, así que el bucle aparece como `cpu.busy_loop` en su línea (RFC-0003 §5 R2 y R7, RFC-0004
§5 R6).

## Integrar en 3 pasos

La integración son tres llamadas, escritas en `scenario` en `main.go`:

1. Crear el `Scope` con `gopherscope.New`, con el idioma del texto. Sin `WithAuthorizer` no necesita autorizador: la biblioteca no tiene API
   propia, y no se sirve nada.
2. Ejecutar una sesión con `Scope.Run` y un `collector.Recipe`: la ventana y los tipos de perfil a recoger. `Run` devuelve el informe.
3. Leer el informe: sus `Findings` son los problemas, cada uno con su código, su función, su archivo y su línea. `exampletest.Record` escribe el
   JSON y la página del ejemplo; un servicio escribe el JSON con `json.Marshal`.

```go
s, err := gopherscope.New(gopherscope.WithLang("en-US"))
r, err := s.Run(context.Background(), collector.Recipe{Name: "library", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
for _, f := range r.Findings { fmt.Println(f.Code, f.Location.Function, f.Location.File, f.Location.Line) }
```

## Leer el informe

El defecto de este ejemplo es el bucle ocupado `spin` en `main.go`. El informe escrito por `-record` tiene su hallazgo en
`output/report.json`; los comandos siguientes leen solo el array `findings`.

<!-- verify expect="cpu\.busy_loop" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título indica la CPU que usa el bucle sin bloquearse: 776% de un núcleo, sumando los bucles de espera de todos los núcleos.

<!-- verify expect="Busy loop with no blocking uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.spin`, el archivo `main.go` y la línea 28, que es la línea que ejecuta la aritmética del cuerpo
del bucle, la espera activa que nunca se bloquea:

<!-- verify expect="main\.spin" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="n = n\*6364136223846793005" -->
```sh
sed -n '28p' main.go
```

**Evidencia.** `core_fraction` vale 7,755 frente al umbral de 0,9: el valor se suma sobre los bucles de espera, uno por núcleo, así que
puede ser mayor que 1.

<!-- verify expect="metric.{1,5}core_fraction" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** La corrección sustituye la espera activa por un canal bloqueante, un `sync.Cond` o un `time.Ticker`, y respeta el contexto.
`output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu.busy_loop' || true
```

## Ejecutar

<!-- verify expect="cpu\.busy_loop main\.spin main\.go:[0-9]+" -->
```sh
./library
```

Cada hallazgo imprime su código, su función y su archivo y línea.

## Salida esperada

El comando anterior imprime una línea: el código `cpu.busy_loop`, la función `main.spin` y la línea del bucle en `main.go`. El informe
completo está en [output/report.json](output/report.json). La salida del comando está en [output/commands.txt](output/commands.txt).

## Regenerar

```sh
make examples-record EXAMPLE=library
```
