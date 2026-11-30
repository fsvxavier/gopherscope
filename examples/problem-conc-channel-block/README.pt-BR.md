# problem-conc-channel-block

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Quatro produtores enviam em um canal sem buffer para um consumidor lento, então cada envio espera pelo consumidor durante a maior parte da janela.

## O que mostra

O sintoma é latência em uma passagem entre duas etapas: os produtores ficam ociosos em um envio, e o consumidor é o lento. O código plantado é
`produce` em [main.go](main.go): um envio em um canal sem buffer, cuja linha o relatório aponta, enquanto `consume` leva 5 ms por item. A
biblioteca lê o delta do perfil de bloqueio ao longo da janela e informa `conc.channel_block` em cada ponto onde a espera acumulada por segundo
de janela passa de `chan_wait_ratio` (RFC-0006 §5 R5, ADR-0013). O envio é o subtipo "consumidor lento ou canal sem buffer".

## Ler o relatório

O defeito deste exemplo está plantado em `main.produce`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos
abaixo leem apenas o array `findings`.

<!-- verify expect="conc\.channel_block" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título nomeia a espera: os envios no canal somam 7,9 s na janela de 2 s.

<!-- verify expect="Channel send waits [0-9.]+ s in total" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.produce`, o arquivo `main.go` e a linha 35, que é a linha que envia um valor no canal sem nenhum
`select` sobre um contexto:

<!-- verify expect="main\.produce" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="ch <- i" -->
```sh
sed -n '35p' main.go
```

**Evidência.** `wait_ratio` vale 3,96 frente ao limiar de 1, e `delay` é o tempo total que os envios esperaram. Os números são medidos; a
página só os arredonda.

<!-- verify expect="metric.{1,5}wait_ratio" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção envie dentro de um `select` com `ctx.Done()`, dimensione o consumidor pelo gargalo real e limite a
fila. `output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'conc.channel_block' || true
```

## Executar

<!-- verify expect="conc\.channel_block main\.produce main\.go:[0-9]+" -->
```sh
./problem-conc-channel-block
```

<!-- verify expect="^$" reject="conc\.channel_block" -->
```sh
./problem-conc-channel-block -fixed
```

Com `-fixed` o comando não imprime nada: o canal comporta 64 itens, o consumidor pega um a cada 1 ms, e cada produtor espera 10 ms entre os
envios, então nenhum envio espera por muito tempo.

## Saída esperada

O defeito imprime um achado: `conc.channel_block`, a função `main.produce` e a linha do seu envio em `main.go`. O relatório do defeito está em
[output/report.json](output/report.json), e a saída dos comandos está em [output/commands.txt](output/commands.txt).

A correção é a diferença entre `make(chan int)` com um envio sem pausa e `make(chan int, 64)` com uma pausa de 10 ms após cada envio, e um
consumidor que pega um item em 1 ms.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-conc-channel-block
```
