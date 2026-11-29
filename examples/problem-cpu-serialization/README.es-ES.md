# problem-cpu-serialization

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Un bucle codifica la misma carga útil a JSON otra vez en cada ronda, así que la ventana se gasta en `encoding/json`.

## Qué muestra

El síntoma es un servicio cuya CPU se va en la serialización. El código plantado es `defect` en [main.go](main.go): llama a `json.Marshal` sobre una
carga útil de 512 registros en cada ronda. La biblioteca suma el `cum` de los paquetes de serialización y lo atribuye al llamador de usuario
(RFC-0004 §5 R2, umbral en ADR-0013), así que el informe señala `defect`.

## Leer el informe

El defecto de este ejemplo está plantado en `main.defect`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los comandos
siguientes leen solo el array `findings`.

<!-- verify expect="cpu\.serialization" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título indica la parte de la CPU que toma la serialización: 94%.

<!-- verify expect="Serialization uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.defect`, el archivo `main.go` y la línea 50, que es la línea que serializa la misma carga útil a JSON en
cada pasada del bucle:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="json\.Marshal\(payload\)" -->
```sh
sed -n '50p' main.go
```

**Evidencia.** `share` vale 0,9386 frente al umbral de 0,15. `reflect_share` (0,0877) muestra que parte del tiempo se va en la reflexión, que una
struct tipada evita.

<!-- verify expect="metric.{1,5}share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección serialice una vez y reutilice los bytes, y use una struct tipada en lugar de
`map[string]any` en el camino caliente. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu.serialization' || true
```

## Ejecutar

<!-- verify expect="cpu\.serialization main\.defect main\.go:[0-9]+" -->
```sh
./problem-cpu-serialization
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-serialization -fixed
```

Con `-fixed` el comando no imprime nada: la versión corregida no tiene hallazgo.

## Salida esperada

El defecto imprime un hallazgo: `cpu.serialization`, la función `main.defect` y la línea de la llamada `json.Marshal` en `main.go`.

El informe del defecto está en [output/report.json](output/report.json), y la salida de los comandos está en
[output/commands.txt](output/commands.txt).

La corrección es la diferencia entre `json.Marshal` dentro del bucle y un único `json.Marshal` antes de él: los bytes se conservan, y el bucle no
vuelve a codificar. La ventana sigue entonces ocupada con una ordenación que no es serialización.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-cpu-serialization
```
