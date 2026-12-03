# problem-cpu-busy-loop

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Um laço nunca espera e mantém um núcleo ocupado, então o relatório nomeia o laço como um laço ocupado.

## O que mostra

O sintoma é um núcleo a 100% em uma função que nunca bloqueia. O código plantado é `Spin` em [main.go](main.go), chamado de `defect`. A pilha
abaixo do laço é rasa, que é a condição de `cpu.busy_loop` (RFC-0004 §5 R6, `cpu.busy_max_depth`): o relatório aponta para `Spin`.

## Ler o relatório

O defeito deste exemplo está plantado em `main.Spin`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos
abaixo leem apenas o array `findings`.

<!-- verify expect="cpu\.busy_loop" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título informa a CPU que o laço usa sem bloquear: 107% de um núcleo.

<!-- verify expect="Busy loop with no blocking uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.Spin`, o arquivo `main.go` e a linha 29, que é a linha que executa a aritmética do corpo do laço, a
que mantém um núcleo ocupado até o programa parar:

<!-- verify expect="main\.Spin" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="n = n\*6364136223846793005" -->
```sh
sed -n '29p' main.go
```

**Evidência.** `core_fraction` vale 1,065 de um núcleo frente ao limiar de 0,9: o laço nunca espera, então as suas amostras preenchem o perfil.

<!-- verify expect="metric.{1,5}core_fraction" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção substitua a espera ocupada por um canal bloqueante, um `sync.Cond` ou um `time.Ticker`, e respeite
o contexto. `output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu.busy_loop' || true
```

## Executar

<!-- verify expect="cpu\.busy_loop main\.Spin main\.go:[0-9]+" -->
```sh
./problem-cpu-busy-loop
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-busy-loop -fixed
```

Com `-fixed` o comando não imprime nada.

## Saída esperada

O defeito imprime um achado: `cpu.busy_loop`, a função `main.Spin` e a linha do laço em `main.go`.

O relatório do defeito está em [output/report.json](output/report.json), e a saída dos comandos está em
[output/commands.txt](output/commands.txt).

A correção é a diferença entre um laço sem espera e um ticker: a mesma aritmética roda em rajadas limitadas, e a goroutine espera entre elas.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-cpu-busy-loop
```
