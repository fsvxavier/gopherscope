# problem-mem-string-concat

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Uma string cresce com `+=` a cada passo, então cada passo aloca uma cópia da string inteira.

## O que mostra

O sintoma é uma alocação que cresce com o tamanho da string montada em um laço. O código plantado é `defect` em [main.go](main.go). A regra
nomeia `runtime.concatstrings` na pilha com o número de alocações acima do seu limiar (RFC-0005 §5 R5).

## Ler o relatório

O defeito deste exemplo está plantado em `main.defect`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos
abaixo leem apenas o array `findings`.

<!-- verify expect="mem\.string_concat" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título conta as alocações da concatenação no laço: 180,586.

<!-- verify expect="String concatenation in a loop makes [0-9,]+ allocations" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.defect`, o arquivo `main.go` e a linha 37, que é a linha que acrescenta um pedaço a uma string a cada
passada do laço, copiando a string inteira a cada vez:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="s \+= piece" -->
```sh
sed -n '37p' main.go
```

**Evidência.** `alloc_objects` vale 180586 frente ao limiar de 10000: cada `+=` aloca uma nova string.

<!-- verify expect="metric.{1,5}alloc_objects" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção use `strings.Builder`, com `Grow` quando o tamanho for previsível, ou `strings.Join` para uma lista.
`output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'mem.string_concat' || true
```

## Executar

<!-- verify expect="mem\.string_concat main\.defect main\.go:[0-9]+" -->
```sh
./problem-mem-string-concat
```

<!-- verify expect="^$" -->
```sh
./problem-mem-string-concat -fixed
```

Com `-fixed` o comando não imprime nada.

## Saída esperada

O defeito imprime `mem.string_concat` na linha do `+=` de `main.go`. A mesma execução também imprime `cpu.gc_pressure (process)`: as cópias são
trabalho do coletor.

O relatório do defeito está em [output/report.json](output/report.json), e a saída dos comandos está em [output/commands.txt](output/commands.txt).

A correção é a diferença entre `s += piece` e appends em uma fatia de bytes alocada uma vez, que é reiniciada no mesmo limite.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-mem-string-concat
```
