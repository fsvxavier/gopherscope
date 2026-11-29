# problem-mem-alloc-churn

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Um laço monta uma fatia desde o vazio a cada rodada, então o runtime aloca os arrays de cada crescimento de novo e de novo.

## O que mostra

O sintoma é uma taxa de alocação alta em uma função pequena, com pouca memória retida. O código plantado é `defect` em [main.go](main.go). A regra
lê o perfil de alocação e nomeia o subtipo `growslice` pelo quadro do runtime (RFC-0005 §5 R2). A sessão também toma o perfil de CPU, que dá o
subtipo.

## Ler o relatório

O defeito deste exemplo está plantado em `main.defect`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos
abaixo leem apenas o array `findings`.

<!-- verify expect="mem\.alloc_churn" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título informa a memória que o crescimento aloca: até 5,4 GiB. O subtipo `growslice` diz que a fatia cresce por `append`. O relatório
tem um segundo achado, `cpu.gc_pressure`, que esta seção não cobre.

<!-- verify expect="Slice growth without preallocation adds up to [0-9.]+ GiB" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.defect`, o arquivo `main.go` e a linha 32, que é a linha que faz `append` em uma fatia sem capacidade,
então ela é copiada de novo a cada crescimento:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="buf = append\(buf, i\)" -->
```sh
sed -n '32p' main.go
```

**Evidência.** `alloc_space` vale cerca de 5,8 GB frente ao limiar de cerca de 583 MB, e `alloc_share` vale 0,9995 frente a 0,1.

<!-- verify expect="metric.{1,5}alloc_space" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção pré-aloque a fatia com `make([]T, 0, n)` antes do laço, quando `n` é conhecido.
`output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'mem.alloc_churn' || true
```

## Executar

<!-- verify expect="mem\.alloc_churn main\.defect main\.go:[0-9]+" -->
```sh
./problem-mem-alloc-churn
```

<!-- verify expect="(?s).*" reject="mem\.alloc_churn" -->
```sh
./problem-mem-alloc-churn -fixed
```

Com `-fixed` o comando pode imprimir outros códigos, e o teste confere que `mem.alloc_churn` está ausente. O laço corrigido é um laço ocupado por
conta própria, então `cpu.busy_loop` em `corrected` é esperado e não é um problema deste exemplo.

## Saída esperada

O defeito imprime `mem.alloc_churn` na linha do `append` de `main.go`. A mesma execução também imprime `cpu.gc_pressure (process)`: o crescimento da
fatia também é trabalho do coletor.

O relatório do defeito está em [output/report.json](output/report.json), e a saída dos comandos está em
[output/commands.txt](output/commands.txt).

A correção é a diferença entre uma fatia montada a partir de `var buf []int` a cada rodada e um `make([]int, 0, size)` antes do laço, com o
comprimento reiniciado a cada rodada.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-mem-alloc-churn
```
