# healthy

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Un servicio sin defectos, bajo una carga sintética constante, genera un informe sin ningún hallazgo.

## Qué muestra

Este es el ejemplo de éxito: la biblioteca no inventa un problema donde no lo hay (ADR-0021 ítem 1, RFC-0016 §5 R4 c). El servicio de
[main.go](main.go) atiende aproximadamente una solicitud por milisegundo. Cada solicitud es un bucle corto y acotado sobre un búfer asignado
una sola vez, y la goroutine duerme entre una y otra, así que la CPU permanece ociosa la mayor parte del tiempo. Duerme en lugar de esperar
un ticker dentro de un `select`: una goroutine detenida en una operación de canal se contabiliza en el perfil de bloqueo, y la regla
`conc.channel_block` se dispararía en un servicio sano (RFC-0006 §5 R5). La sesión recoge los seis perfiles de la receta completa: `cpu`,
`heap`, `allocs`, `goroutine`, `block` y `mutex`. El perfil de heap se toma dos veces, con 1 s de separación, para que `mem.leak` compare
dos retratos (RFC-0005 §5 R1). Ninguna de las reglas de PRJ-04 §3 se aplica a este programa, así que el informe debe estar vacío.

## Leer el informe

Este ejemplo no tiene hallazgos, y ese es su resultado esperado: el informe es válido y su array `findings` está vacío. Los comandos
siguientes lo leen de `output/report.json`.

<!-- verify expect="findings.{1,3}\[\]" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json
```

Para leer un hallazgo con los mismos comandos, abrir la sección "Leer el informe" de
[problem-cpu-hot-path](../problem-cpu-hot-path/README.es-ES.md): su informe tiene un hallazgo, con código, título, lugar y evidencia.

## Ejecutar

<!-- verify expect="^no findings\n$" -->
```sh
./healthy
```

## Salida esperada

El comando imprime `no findings`. El informe, con los seis perfiles y sus funciones principales, pero sin hallazgos, está en
[output/report.json](output/report.json). La salida del comando está en [output/commands.txt](output/commands.txt).

## Regenerar

```sh
make examples-record EXAMPLE=healthy
```
