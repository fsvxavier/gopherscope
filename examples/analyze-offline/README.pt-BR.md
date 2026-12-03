# analyze-offline

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A biblioteca analisa um perfil de CPU gravado antes, a partir de um arquivo, sem coletar nada.

## O que mostra

`gopherscope.New` e `Scope.Analyze` recebem os perfis já gravados, como valores `analysis.Input`, e devolvem o relatório (RFC-0001
§4.1, ADR-0020 item 8). Aqui a entrada é [input/cpu.pb.gz](input/cpu.pb.gz), um perfil de CPU de um programa com um laço quente no pacote
`main`. O perfil é um arquivo pprof comprimido com gzip, o formato que o runtime do Go grava. A biblioteca informa `cpu.hot_path` no laço
(RFC-0004 §5 R1), com a função e a linha do perfil.

A duração do perfil não está no arquivo, então o exemplo a informa (dois segundos): `Analyze` dá às regras de cpu a maior duração entre as
suas entradas (RFC-0004 §5 R6).

## Ler o relatório

O perfil deste exemplo tem um achado, o laço quente de `main.Hot`. O relatório gravado por `-record` o tem em `output/report.json`; os
comandos abaixo leem apenas o array `findings`.

<!-- verify expect="cpu\.hot_path" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título informa a parcela da CPU que a função consome: 99%.

<!-- verify expect="Function uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.Hot`, o arquivo `main.go` e a linha 39, que é a aritmética do laço quente:

<!-- verify expect="main\.Hot" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="x = x\*6364136223846793005" -->
```sh
sed -n '39p' main.go
```

**Evidência.** `flat_share` vale 0,9862 frente ao limiar de 0,15: o tempo é gasto no código da própria função, não nas funções que ela
chama. O perfil é lido de `input/cpu.pb.gz`; nada foi coletado.

<!-- verify expect="metric.{1,5}flat_share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** A correção procura laços aninhados, buscas lineares e conversões repetidas neste código; o guia mostra como confirmar isso
com um benchmark. Este exemplo não tem versão corrigida, por isso não tem `output-fixed/`.

## Executar

<!-- verify expect="cpu\.hot_path main\.Hot main\.go:[0-9]+" -->
```sh
./analyze-offline
```

Cada achado imprime o seu código, a sua função e o seu arquivo e linha.

## Saída esperada

O comando imprime um achado: `cpu.hot_path`, a função `main.Hot` e a linha do laço em `main.go`. O relatório está em
[output/report.json](output/report.json). A saída do comando está em [output/commands.txt](output/commands.txt).

Para gravar o perfil de novo, execute `./analyze-offline -collect input` neste diretório. A coleta é o único passo que usa o profiler de
CPU do Go; a análise lê o arquivo.

## Regenerar

```sh
make examples-record EXAMPLE=analyze-offline
```

A regeneração grava um novo perfil, então os números de `input/` e `output/` mudam a cada execução. O achado não muda.
