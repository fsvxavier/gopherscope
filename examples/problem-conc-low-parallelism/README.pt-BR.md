# problem-conc-low-parallelism

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Dezesseis workers pegam um lock global antes de cada passo curto de trabalho, então só um deles roda por vez e os processadores ficam quase ociosos.

## O que mostra

O sintoma é um serviço com muitos núcleos que usa só uma fração deles enquanto está ocupado. O código plantado é o lock em `work`, em [main.go](main.go): todo worker chama `mu.Lock()` no mesmo `sync.Mutex`, então os dezesseis esperam na fila. A biblioteca rastreia o processo por dois segundos e informa `conc.low_parallelism` quando a utilização dos processadores `u = ProcBusy / (Duration × Procs)` fica abaixo de `conc.parallel_min_util` (0,30) e um ponto de sincronização do usuário concentra mais de `conc.parallel_wait_share` (0,50) do tempo bloqueado. Esse ponto é o local (RFC-0008 §5 R3, ADR-0013).

## Ler o relatório

O defeito está plantado em `main.work`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos abaixo leem apenas o array `findings` e a evidência.

<!-- verify expect="conc\.low_parallelism" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor pode usar.

**Título.** O título dá a fração de ociosidade dos processadores sob carga: 86% ociosos.

<!-- verify expect="Processors are [0-9]+% idle under load" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` dá a função `main.work`, o arquivo `main.go` e a linha 60, que é o lock que todos os workers esperam:

<!-- verify expect="main\.work" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="mu\.Lock\(\)" -->
```sh
sed -n '60p' main.go
```

**Evidência.** `utilization` é 0,1387 dos processadores, contra o limiar de 0,30; `wait_share` é 0,8728 do tempo bloqueado nesse lock, contra 0,50. `idle_share` é 1 menos a utilização: 0,8613.

<!-- verify expect="utilization" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** Cada worker tem o seu próprio lock, então os passos de workers diferentes não esperam mais uns pelos outros. `output-fixed/report.json` não tem achado desse código, e o comando abaixo não imprime nada:

<!-- verify expect="^$" reject="conc\.low_parallelism" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep 'conc\.low_parallelism' || true
```

## Executar

<!-- verify expect="conc\.low_parallelism main\.work main\.go:[0-9]+" -->
```sh
./problem-conc-low-parallelism
```

<!-- verify expect="^$" reject="conc\.low_parallelism" -->
```sh
./problem-conc-low-parallelism -fixed
```

Com `-fixed` o comando não imprime nada: os processadores ficam ocupados o bastante, então a regra não dispara.

O exemplo fixa GOMAXPROCS em 16 antes de o trace começar e devolve o valor anterior depois que a carga termina, para que o trace leia o mesmo valor em qualquer máquina. A sessão roda só a carga deste exemplo. No BE-F5-005 (examples/otel-demo), uma carga de GC na mesma janela levou a utilização a 0,285 a 0,299 contra 0,30, por isso este exemplo tem uma sessão própria.

## Saída esperada

O defeito imprime um achado: `conc.low_parallelism`, a função `main.work` e a linha 60 de `main.go`. O relatório do defeito está em [output/report.json](output/report.json), e a saída dos comandos está em [output/commands.txt](output/commands.txt).

A correção é a diferença de um `sync.Mutex` compartilhado por todos os workers para um `sync.Mutex` por worker (`var own sync.Mutex` dentro de cada goroutine). O trabalho de cada passo é o mesmo; só muda o lock, então os workers rodam em paralelo. O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regravar

```sh
make examples-record EXAMPLE=problem-conc-low-parallelism
```
