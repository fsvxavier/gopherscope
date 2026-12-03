# problem-cpu-gc-pressure

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Um laço aloca a cada passo enquanto um conjunto grande continua alcançável, então o coletor precisa marcá-lo de novo e de novo.

## O que mostra

O sintoma é CPU gasta em `runtime.mallocgc` e no coletor, com um conjunto vivo grande. O código plantado é `defect` em [main.go](main.go): um
laço aloca uma fatia de 256 bytes a cada passo, ao lado de 1<<18 objetos vivos. A biblioteca informa `cpu.gc_pressure` com a parcela do coletor e
do `mallocgc`, e nomeia o maior alocador na sua evidência (RFC-0004 §5 R4).

## Ler o relatório

O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos abaixo leem apenas o array `findings`.

<!-- verify expect="cpu\.gc_pressure" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título informa a parcela da CPU que o coletor de lixo consome: 54%.

<!-- verify expect="Garbage collector \(GC\) uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** este código não tem função no seu `location`: o coletor é o runtime, então a regra nomeia os alocadores na evidência
(`alloc_space_top`) e não um quadro do seu código.

<!-- verify expect="function.{1,4}\x22\x22" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

**Evidência.** `gc_share` vale 0,54 frente ao limiar de 0,25. As suas entradas `alloc_space_top` mostram os alocadores que criam o lixo, o maior
acima de 99% da memória alocada.

<!-- verify expect="metric.{1,5}gc_share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção comece pelo maior alocador da evidência, reutilize buffers com `sync.Pool` e pré-aloque fatias e
mapas com capacidade conhecida. `output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu\.gc_pressure' || true
```

## Executar

<!-- verify expect="cpu\.gc_pressure \(process\)" -->
```sh
./problem-cpu-gc-pressure
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-gc-pressure -fixed
```

Com `-fixed` o comando não imprime nada.

## Saída esperada

O defeito imprime `cpu.gc_pressure (process)`. Este achado é de todo o processo: ele não tem função, arquivo nem linha, por desenho, porque o custo
é do coletor, e não de uma linha (RFC-0004 §5 R4 e §10.1). A sua evidência nomeia o maior alocador, no relatório.

O relatório do defeito está em [output/report.json](output/report.json), e a saída dos comandos está em
[output/commands.txt](output/commands.txt).

A correção é a diferença entre `make([]byte, 256)` dentro do laço e um buffer alocado antes do laço, que é ordenado a cada rodada. O laço não
aloca nada.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-cpu-gc-pressure
```
