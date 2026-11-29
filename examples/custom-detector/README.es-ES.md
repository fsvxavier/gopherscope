# custom-detector

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

El ejemplo custom-detector muestra un detector del usuario: una regla que no está en el catálogo, registrada con `WithDetectors`, que lee el
perfil de CPU a través de la API pública de la biblioteca e informa su propio hallazgo (RFC-0003 §4.1, BE-F4-002).

## Qué muestra

`detector.go` declara la regla `acme.big_response`. Informa una función cuyo tiempo de CPU plano supera el umbral `acme.max_body`, 1 ms por
defecto. El umbral se declara con `detector.DeclareThreshold` en `init`, así que una llamada a `WithThresholds` puede cambiarlo (ADR-0013).
El programa planta una función ocupada `render` en su propio paquete `main`; la regla la encuentra, y el hallazgo trae el título, el
porqué y la corrección que aporta la propia regla, porque el catálogo no tiene texto para un código del usuario. El informe no tiene guía
para ese código, así que su `runbook` queda vacío.

## Integrar en 3 pasos

1. Escribir un tipo con los cuatro métodos de `detector.Detector`: `Code`, `Needs`, `Detect`, y la regla en `Detect`. Declarar su umbral en
   `init` con `detector.DeclareThreshold`, cuando la regla tenga un límite que la persona deba poder cambiar.
2. Registrarlo junto a los nativos con `gopherscope.WithDetectors(append(detector.Default(), bigResponse{})...)` al construir el `Scope`;
   ambos se ejecutan juntos, ordenados por código. `WithDetectors` por sí solo reemplaza el catálogo. Un código del usuario no puede ser un
   código del catálogo: `New` lo rechaza, y rechaza también un código repetido.
3. Leer el informe: los hallazgos del usuario llevan el código de la regla, y los silenciados (`WithSuppression`, o `--suppress` en la CLI)
   pasan a `Report.Suppressed` con su justificación.

```go
s, err := gopherscope.New(gopherscope.WithLang("en-US"), gopherscope.WithDetectors(append(detector.Default(), bigResponse{})...))
r, err := s.Run(context.Background(), collector.Recipe{Name: "custom-detector", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
```

## Leer el informe

El defecto de este ejemplo es la función ocupada `render` en `main.go`. El informe escrito por `-record` tiene el hallazgo de la regla en
`output/report.json`; los comandos siguientes lo leen.

<!-- verify expect="acme\.big_response" -->
```sh
grep -n '"code": "acme.big_response"' output/report.json
```

El título es el que aporta la regla, no un texto del catálogo.

<!-- verify expect="Resposta grande montada em um laço" -->
```sh
grep -n '"title"' output/report.json
```

La evidencia es el tiempo de CPU plano de la función, en nanosegundos, frente al umbral.

<!-- verify expect="cpu\.flat" -->
```sh
grep -n '"metric": "cpu.flat"' output/report.json
```

El runbook queda vacío: el código no tiene guía en el catálogo.

<!-- verify expect="(?m)^1$" -->
```sh
grep -c '"runbook": ""' output/report.json
```

## Ejecutar

<!-- verify expect="acme\.big_response main\.render main\.go" -->
```sh
./custom-detector
```

Cada hallazgo imprime su código, su función y su archivo y línea.

## Salida esperada

El comando anterior imprime una línea por hallazgo: el código `acme.big_response`, la función `main.render` y el archivo `main.go`. El
informe completo está en [output/report.json](output/report.json), y la página, en [output/report.html](output/report.html).

## Regenerar

```sh
make examples-record EXAMPLE=custom-detector
```
