# custom-detector

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

O exemplo custom-detector mostra um detector do usuário: uma regra que não está no catálogo, registrada com `WithDetectors`, que lê o
perfil de CPU pela API pública da biblioteca e informa o seu próprio achado (RFC-0003 §4.1, BE-F4-002).

## O que mostra

`detector.go` declara a regra `acme.big_response`. Ela informa uma função cujo tempo de CPU plano está acima do limiar `acme.max_body`, de
1 ms por padrão. O limiar é declarado com `detector.DeclareThreshold` em `init`, então uma chamada a `WithThresholds` pode alterá-lo
(ADR-0013). O programa planta uma função ocupada `render` no seu próprio pacote `main`; a regra a encontra, e o achado traz o título, o
porquê e a correção que a própria regra fornece, porque o catálogo não tem texto para um código do usuário. O relatório não tem guia para
esse código, então o seu `runbook` fica vazio.

## Integrar em 3 passos

1. Escreva um tipo com os quatro métodos de `detector.Detector`: `Code`, `Needs`, `Detect`, e a regra em `Detect`. Declare o seu limiar em
   `init` com `detector.DeclareThreshold`, quando a regra tiver um limite que a pessoa deva poder alterar.
2. Registre-o junto aos nativos com `gopherscope.WithDetectors(append(detector.Default(), bigResponse{})...)` ao construir o `Scope`; os
   dois executam juntos, ordenados por código. `WithDetectors` sozinho substitui o catálogo. Um código do usuário não pode ser um código do
   catálogo: `New` o recusa, e recusa também um código repetido.
3. Leia o relatório: os achados do usuário trazem o código da regra, e os silenciados (`WithSuppression`, ou `--suppress` na CLI) vão para
   `Report.Suppressed` com a sua justificativa.

```go
s, err := gopherscope.New(gopherscope.WithLang("en-US"), gopherscope.WithDetectors(append(detector.Default(), bigResponse{})...))
r, err := s.Run(context.Background(), collector.Recipe{Name: "custom-detector", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
```

## Ler o relatório

O defeito deste exemplo é a função ocupada `render` em `main.go`. O relatório gravado por `-record` tem o achado da regra em
`output/report.json`; os comandos abaixo o leem.

<!-- verify expect="acme\.big_response" -->
```sh
grep -n '"code": "acme.big_response"' output/report.json
```

O título é o que a regra traz, não um texto do catálogo.

<!-- verify expect="Resposta grande montada em um laço" -->
```sh
grep -n '"title"' output/report.json
```

A evidência é o tempo de CPU plano da função, em nanossegundos, comparado ao limiar.

<!-- verify expect="cpu\.flat" -->
```sh
grep -n '"metric": "cpu.flat"' output/report.json
```

O runbook fica vazio: o código não tem guia no catálogo.

<!-- verify expect="(?m)^1$" -->
```sh
grep -c '"runbook": ""' output/report.json
```

## Executar

<!-- verify expect="acme\.big_response main\.render main\.go" -->
```sh
./custom-detector
```

Cada achado imprime o seu código, a sua função e o seu arquivo e linha.

## Saída esperada

O comando acima imprime uma linha por achado: o código `acme.big_response`, a função `main.render` e o arquivo `main.go`. O relatório
completo está em [output/report.json](output/report.json), e a página, em [output/report.html](output/report.html).

## Regenerar

```sh
make examples-record EXAMPLE=custom-detector
```
