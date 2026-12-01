# problem-rt-sched-latency

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Sessenta e quatro goroutines de trabalho de CPU disputam dois processadores, então cada uma espera muito pela sua vez de rodar.

## O que mostra

O sintoma é um serviço cujas requisições esperam para rodar: as goroutines estão prontas para trabalhar e esperam um processador, e a latência cresce com a carga. O código plantado é o laço de `churn` em [main.go](main.go), iniciado 64 vezes por `defect` com GOMAXPROCS 2. A biblioteca rastreia o processo por dois segundos e relata `rt.sched_latency` quando o percentil 99 do tempo que uma goroutine pronta espera por um processador passa de `rt.sched_p99` (10 ms). O local é a função de usuário cujas esperas prontas somam mais tempo (RFC-0008 §5 R2, BE-F5-013).

## Ler o relatório

O defeito está plantado em `main.churn`. O relatório gravado por `-record` tem o achado em `output/report.json`; os comandos abaixo leem só o array `findings` e a evidência.

<!-- verify expect="rt\.sched_latency" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que o desenvolvedor pode usar.

**Título.** O título dá a espera das goroutines prontas: 907 ms no percentil 99.

<!-- verify expect="Ready goroutines wait [0-9]+ ms for a processor" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` dá a função `main.churn` e a linha 36, que é o trabalho que mantém cada goroutine rodando:

<!-- verify expect="main\.churn" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="s = s\*6364136223846793005" -->
```sh
sed -n '36p' main.go
```

**Evidência.** `runnable_wait_p99` é o percentil 99 das esperas prontas, contra o limiar de 10 ms; `gomaxprocs` é 2.

<!-- verify expect="runnable_wait_p99" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** A versão corrigida roda um trabalhador a menos que os processadores, então um processador fica livre para as goroutines da sessão e do runtime, que de outro modo esperariam por um processador que os dois trabalhadores nunca cedem. `output-fixed/report.json` não tem achado deste código, e o comando abaixo não imprime nada:

<!-- verify expect="^$" reject="rt\.sched_latency" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep 'rt\.sched_latency' || true
```

## Executar

<!-- verify expect="rt\.sched_latency main\.churn main\.go:[0-9]+" -->
```sh
./problem-rt-sched-latency
```

<!-- verify expect="^$" reject="rt\.sched_latency" -->
```sh
./problem-rt-sched-latency -fixed
```

Com `-fixed` o comando não imprime nada: a espera medida da versão corrigida fica abaixo do limiar. A correção não é garantia: a espera depende dos processadores que o host dá ao processo, e foi medida com a máquina livre (BE-F5-013, RFC-0008 §10.1, 2026-12-01).

## Saída esperada

O defeito imprime um achado: `rt.sched_latency`, a função `main.churn` e a linha 36 de `main.go`. O relatório do defeito está em [output/report.json](output/report.json), e a saída dos comandos em [output/commands.txt](output/commands.txt). O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

Nota sobre o ambiente: em um contêiner com cota de CPU menor que o GOMAXPROCS que o exemplo fixa (uma CPU para GOMAXPROCS 2), o defeito continua relatando `rt.sched_latency` e a versão corrigida continua sem relatar nada, medido em 10 execuções de cada (RFC-0008 §10.1, 2026-12-01). A latência é real nesse caso: o pod está subdimensionado.

## Regravar

```sh
make examples-record EXAMPLE=problem-rt-sched-latency
```
