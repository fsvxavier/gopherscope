# analyze-offline

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

La biblioteca analiza un perfil de CPU tomado antes, desde un archivo, sin recolectar nada.

## Qué muestra

`gopherscope.New` y `Scope.Analyze` reciben los perfiles ya tomados, como valores `analysis.Input`, y devuelven el informe (RFC-0001
§4.1, ADR-0020 ítem 8). Aquí la entrada es [input/cpu.pb.gz](input/cpu.pb.gz), un perfil de CPU de un programa con un bucle caliente en su
paquete `main`. El perfil es un archivo pprof comprimido con gzip, el formato que escribe el runtime de Go. La biblioteca informa
`cpu.hot_path` en el bucle (RFC-0004 §5 R1), con la función y la línea del perfil.

La duración del perfil no está en el archivo, así que el ejemplo la indica (dos segundos): `Analyze` da a las reglas de cpu la mayor
duración de sus entradas (RFC-0004 §5 R6).

## Leer el informe

El perfil de este ejemplo tiene un hallazgo, el bucle caliente de `main.Hot`. El informe escrito por `-record` lo tiene en
`output/report.json`; los comandos siguientes leen solo el array `findings`.

<!-- verify expect="cpu\.hot_path" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título indica la parte de la CPU que toma la función: 99%.

<!-- verify expect="Function uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.Hot`, el archivo `main.go` y la línea 39, que es la aritmética del bucle caliente:

<!-- verify expect="main\.Hot" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="x = x\*6364136223846793005" -->
```sh
sed -n '39p' main.go
```

**Evidencia.** `flat_share` vale 0,9862 frente al umbral de 0,15: el tiempo se gasta en el código propio de la función, no en las
funciones que llama. El perfil se lee de `input/cpu.pb.gz`; no se recolectó nada.

<!-- verify expect="metric.{1,5}flat_share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** La corrección busca bucles anidados, búsquedas lineales y conversiones repetidas en este código; la guía muestra cómo
confirmarlo con un benchmark. Este ejemplo no tiene versión corregida, por eso no tiene `output-fixed/`.

## Ejecutar

<!-- verify expect="cpu\.hot_path main\.Hot main\.go:[0-9]+" -->
```sh
./analyze-offline
```

Cada hallazgo imprime su código, su función y su archivo y línea.

## Salida esperada

El comando imprime un hallazgo: `cpu.hot_path`, la función `main.Hot` y la línea del bucle en `main.go`. El informe está en
[output/report.json](output/report.json). La salida del comando está en [output/commands.txt](output/commands.txt).

Para volver a tomar el perfil, se ejecuta `./analyze-offline -collect input` en este directorio. La recolección es el único paso que usa
el profiler de CPU de Go; el análisis lee el archivo.

## Regenerar

```sh
make examples-record EXAMPLE=analyze-offline
```

La regeneración toma un perfil nuevo, así que los números de `input/` y `output/` cambian en cada ejecución. El hallazgo no cambia.
