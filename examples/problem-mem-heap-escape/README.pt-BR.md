# problem-mem-heap-escape

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Um construtor devolve um ponteiro para uma struct de 16 bytes, então cada chamada a aloca no heap.

## O que mostra

O sintoma é uma alocação a cada chamada de uma função pequena, que o compilador poderia manter no quadro do chamador. O código plantado é `newItem`
em [main.go](main.go). A regra tem severidade baixa: ela nomeia a linha que aloca e manda a pessoa conferir o escape com
`go build -gcflags='-m'` (RFC-0005 §5 R4).

## Ler o relatório

O defeito deste exemplo está plantado em `main.newItem`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos
abaixo leem apenas o array `findings`.

<!-- verify expect="mem\.heap_escape" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título conta os objetos pequenos que a linha envia ao heap: 96,601,538.

<!-- verify expect="Line sends [0-9,]+ small objects to the heap" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.newItem`, o arquivo `main.go` e a linha 35, que é a linha que devolve um ponteiro para uma struct pequena,
de modo que a struct é alocada no heap:

<!-- verify expect="main\.newItem" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="return &item\{ID: id\}" -->
```sh
sed -n '35p' main.go
```

**Evidência.** `alloc_objects` vale 96601538 frente ao limiar de 100000, e `avg_object_bytes` vale 16 frente a 128: muitos objetos pequenos, de cerca
de 16 bytes cada um.

<!-- verify expect="metric.{1,5}alloc_objects" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção confira o escape com `go build -gcflags='-m'` antes de mudar qualquer coisa; se for confirmado, a
função devolve um valor no lugar de um ponteiro. `output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'mem.heap_escape' || true
```

## Executar

<!-- verify expect="mem\.heap_escape main\.newItem main\.go:[0-9]+" -->
```sh
./problem-mem-heap-escape
```

<!-- verify expect="^$" -->
```sh
./problem-mem-heap-escape -fixed
```

Com `-fixed` o comando não imprime nada.

## Saída esperada

O defeito imprime um achado: `mem.heap_escape`, a função `main.newItem` e a linha do retorno de `&item` em `main.go`.

O relatório do defeito está em [output/report.json](output/report.json), e a saída dos comandos está em [output/commands.txt](output/commands.txt).

A correção é a diferença entre `return &item{ID: id}` e `return item{ID: id}`: o valor é devolvido por cópia e permanece no quadro do chamador.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-mem-heap-escape
```
