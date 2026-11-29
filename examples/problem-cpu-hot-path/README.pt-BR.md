# problem-cpu-hot-path

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Um laço em uma função ocupa quase toda a CPU da janela, e o relatório aponta a sua linha.

## O que mostra

O sintoma é um serviço cuja CPU está ocupada em uma função de usuário. O código plantado é `Hot` em [main.go](main.go): um gerador multiplicativo
que roda até a janela terminar, chamado por meio de seis quadros de `deep`. A biblioteca informa `cpu.hot_path` no laço (RFC-0004 §5 R1, limiar
`cpu.hot_path_share`, ADR-0013). Os seis quadros mantêm a pilha mais profunda que `cpu.busy_max_depth`, então `cpu.busy_loop` não reclama as mesmas
amostras (RFC-0004 §5 R6).

## Ler o relatório

O defeito deste exemplo está plantado em `main.Hot`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos abaixo
leem apenas o array `findings`.

<!-- verify expect="cpu\.hot_path" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título informa a parcela da CPU que a função toma: 100%.

<!-- verify expect="Function uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.Hot`, o arquivo `main.go` e a linha 30, que é a linha que executa a aritmética do laço quente, a função
que toma toda a CPU:

<!-- verify expect="main\.Hot" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="x = x\*6364136223846793005" -->
```sh
sed -n '30p' main.go
```

**Evidência.** `flat_share` vale 0,9953 frente ao limiar de 0,15: o tempo é gasto no código da própria função, não nas funções que ela chama.

<!-- verify expect="metric.{1,5}flat_share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção procure laços aninhados, buscas lineares e conversões repetidas neste código; o guia mostra como
confirmar isso com um benchmark. `output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu.hot_path' || true
```

## Executar

<!-- verify expect="cpu\.hot_path main\.Hot main\.go:[0-9]+" -->
```sh
./problem-cpu-hot-path
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-hot-path -fixed
```

Com `-fixed` o relatório não tem `cpu.hot_path` neste arquivo, e o comando não imprime nada.

## Saída esperada

O defeito imprime um achado: `cpu.hot_path`, a função `main.Hot` e a linha do laço em `main.go`.

O relatório do defeito está em [output/report.json](output/report.json), e a saída dos comandos está em
[output/commands.txt](output/commands.txt).

A correção é a diferença entre `Hot` em um laço `for ctx.Err() == nil` e um laço limitado seguido de `<-ctx.Done()`.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-cpu-hot-path
```
