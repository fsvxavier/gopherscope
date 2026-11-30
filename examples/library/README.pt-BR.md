# library

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

O exemplo library usa a API pública do GopherScope na sua forma mais simples: `New`, `Run` e o relatório JSON de uma sessão de CPU.

## O que mostra

`gopherscope.New` constrói um `Scope` com o idioma do texto, e `Scope.Run` coleta um perfil de CPU durante dois segundos e devolve o
relatório (RFC-0001 §4.1, ADR-0001). O programa planta um laço ocupado no seu próprio pacote `main`, na função `spin`. A biblioteca exclui os
quadros do seu próprio módulo e mantém os deste, então o laço aparece como `cpu.busy_loop` na sua linha (RFC-0003 §5 R2 e R7, RFC-0004 §5
R6).

## Integrar em 3 passos

A integração são três chamadas, escritas em `scenario` em `main.go`:

1. Crie o `Scope` com `gopherscope.New`, com o idioma do texto. Sem `WithAuthorizer` ele não precisa de autorizador: a biblioteca não tem API
   própria, e nada é servido.
2. Execute uma sessão com `Scope.Run` e um `collector.Recipe`: a janela e os tipos de perfil a coletar. `Run` devolve o relatório.
3. Leia o relatório: os `Findings` são os problemas, cada um com o seu código, a sua função, o seu arquivo e a sua linha. `exampletest.Record`
   grava o JSON e a página do exemplo; um serviço grava o JSON com `json.Marshal`.

```go
s, err := gopherscope.New(gopherscope.WithLang("en-US"))
r, err := s.Run(context.Background(), collector.Recipe{Name: "library", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
for _, f := range r.Findings { fmt.Println(f.Code, f.Location.Function, f.Location.File, f.Location.Line) }
```

## Ler o relatório

O defeito deste exemplo é o laço ocupado `spin` em `main.go`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os
comandos abaixo leem apenas o array `findings`.

<!-- verify expect="cpu\.busy_loop" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título informa a CPU que o laço usa sem bloquear: 776% de um núcleo, somando os laços de espera de todos os núcleos.

<!-- verify expect="Busy loop with no blocking uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.spin`, o arquivo `main.go` e a linha 28, que é a linha que executa a aritmética do corpo do laço,
a espera ocupada que nunca bloqueia:

<!-- verify expect="main\.spin" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="n = n\*6364136223846793005" -->
```sh
sed -n '28p' main.go
```

**Evidência.** `core_fraction` vale 7,755 frente ao limiar de 0,9: o valor é somado sobre os laços de espera, um por núcleo, então pode ser
maior que 1.

<!-- verify expect="metric.{1,5}core_fraction" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** A correção substitui a espera ocupada por um canal bloqueante, um `sync.Cond` ou um `time.Ticker`, e respeita o contexto.
`output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu.busy_loop' || true
```

## Executar

<!-- verify expect="cpu\.busy_loop main\.spin main\.go:[0-9]+" -->
```sh
./library
```

Cada achado imprime o seu código, a sua função e o seu arquivo e linha.

## Saída esperada

O comando acima imprime uma linha: o código `cpu.busy_loop`, a função `main.spin` e a linha do laço em `main.go`. O relatório completo está
em [output/report.json](output/report.json). A saída do comando está em [output/commands.txt](output/commands.txt).

## Regenerar

```sh
make examples-record EXAMPLE=library
```
