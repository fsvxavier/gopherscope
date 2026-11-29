# problem-cpu-regex-compile

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Un bucle compila la misma expresión regular en cada ronda, así que la ventana se gasta en `regexp.MustCompile`.

## Qué muestra

El síntoma es un servicio cuya CPU y asignaciones se van en construir la misma expresión una y otra vez. El código plantado es `defect` en
[main.go](main.go). La biblioteca informa `cpu.regex_compile` cuando `regexp.MustCompile` está en la pila de un perfil tomado bajo carga (RFC-0004
§5 R3). La regla lee la CPU y las asignaciones, así que la sesión toma ambos.

## Leer el informe

El defecto de este ejemplo está plantado en `main.defect`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los comandos
siguientes leen solo el array `findings`.

<!-- verify expect="cpu\.regex_compile" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título indica la parte de la CPU que toma la compilación: 55%, durante el calentamiento. El informe tiene un segundo hallazgo,
`cpu.gc_pressure`, que esta sección no cubre.

<!-- verify expect="Regex compilation during warm-up uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.defect`, el archivo `main.go` y la línea 31, que es la línea que compila la expresión con
`regexp.MustCompile` en cada pasada del bucle:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="regexp\.MustCompile\(pattern\)" -->
```sh
sed -n '31p' main.go
```

**Evidencia.** `share` vale 0,5549 frente al umbral de 0,02. El subtipo `warmup` y la confianza `low` indican que el perfil se tomó justo después
del inicio, como espera la regla.

<!-- verify expect="metric.{1,5}share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección compile la expresión una vez, en una variable de nivel de paquete, cuando el trabajo se
repite; en el arranque puede quedarse como está. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu\.regex_compile' || true
```

## Ejecutar

<!-- verify expect="cpu\.regex_compile main\.defect main\.go:[0-9]+" -->
```sh
./problem-cpu-regex-compile
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-regex-compile -fixed
```

Con `-fixed` el comando no imprime nada.

## Salida esperada

El defecto imprime `cpu.regex_compile` en la llamada a `regexp.MustCompile` en `main.go`. Algunas ejecuciones también imprimen
`cpu.gc_pressure (process)`: las compilaciones asignan memoria, y la parte del recolector se sitúa cerca del límite de 25% (RFC-0004 §5 R4), así
que ese hallazgo aparece y desaparece entre ejecuciones. No tiene lugar, por diseño (RFC-0004 §10.1). Los archivos grabados de abajo son de una
ejecución sin él.

El informe del defecto está en [output/report.json](output/report.json), y la salida de los comandos está en
[output/commands.txt](output/commands.txt).

La corrección es la diferencia entre `regexp.MustCompile` dentro del bucle y una variable de paquete compilada una vez, con `MatchString` en el bucle.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-cpu-regex-compile
```
