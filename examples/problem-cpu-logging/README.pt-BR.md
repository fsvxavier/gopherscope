# problem-cpu-logging

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Um laço escreve uma linha de log por item no caminho quente, e o tempo vai para a formatação do logger.

## O que mostra

O sintoma é CPU gasta em `log/slog` em um caminho que roda para cada requisição. O código plantado é `defect` em [main.go](main.go). Os
argumentos são strings e inteiros, então o custo é do logger, e não da reflexão (RFC-0004 §5 R5). A regra tem confiança e severidade `medium`,
como lhe dá PRJ-04 §3.1.

## Ler o relatório

O defeito deste exemplo está plantado em `main.defect`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos
abaixo leem apenas o array `findings`.

<!-- verify expect="cpu\.logging" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título informa a parcela da CPU que o logging consome no caminho crítico: 94%.

<!-- verify expect="Logging on a critical path uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.defect`, o arquivo `main.go` e a linha 35, que é a linha que escreve uma linha de log para cada item
do laço, no caminho que o programa mais percorre:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="logger\.Info\(.item" -->
```sh
sed -n '35p' main.go
```

**Evidência.** `share` vale 0,9439 frente ao limiar de 0,1: a chamada de logging toma quase todas as amostras do laço.

<!-- verify expect="metric.{1,5}share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção tire o logging do laço, use campos estruturados no lugar de `fmt.Sprintf`, e proteja as mensagens
caras com uma checagem de nível. `output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu.logging' || true
```

## Executar

<!-- verify expect="cpu\.logging main\.defect main\.go:[0-9]+" -->
```sh
./problem-cpu-logging
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-logging -fixed
```

Com `-fixed` o comando não imprime nada.

## Saída esperada

O defeito imprime um achado: `cpu.logging`, a função `main.defect` e a linha do `logger.Info` em `main.go`.

O relatório do defeito está em [output/report.json](output/report.json), e a saída dos comandos está em
[output/commands.txt](output/commands.txt).

A correção é a diferença entre um `logger.Info` por item e uma única linha no início. O restante da janela faz o mesmo trabalho de CPU, sem
logging.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-cpu-logging
```
