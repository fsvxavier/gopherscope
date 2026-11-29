# problem-conc-thread-creation

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

As goroutines `readers` bloqueiam em chamadas de sistema brutas (máximo entre 200 e 25 vezes `GOMAXPROCS`), então o runtime cria uma thread de sistema para cada uma.

## O que mostra

O sintoma é um processo cuja contagem de threads cresce com o número de chamadas bloqueantes em voo, enquanto as suas goroutines parecem ociosas.
O código plantado é `block` em [main.go](main.go): um `read` em um descritor de pipe bruto com `syscall.Read`, em que cada chamada mantém a sua
thread de sistema até que o pipe seja escrito. A biblioteca lê o perfil `threadcreate` e informa `conc.thread_creation` quando as threads criadas
passam tanto de `GOMAXPROCS` vezes `threads_factor` quanto de `threads_min` (RFC-0006 §5 R6, ADR-0013).

Este achado não tem local. As pilhas do perfil `threadcreate` estão vazias (cada quadro é `0x0`), então a biblioteca informa o processo como um
todo, com o lugar `(process)`. A verificação do exemplo é, portanto, pelo código, como acontece com `cpu.gc_pressure` (RFC-0016 §10.1,
2026-11-27 item 1, e RFC-0004 §10.1).

## Ler o relatório

O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos abaixo leem apenas o array `findings`.

<!-- verify expect="conc\.thread_creation" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título conta as threads do sistema operacional que o programa criou: 169, acima do esperado.

<!-- verify expect="System threads add up to [0-9]+, above the expected" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** este código não tem função no seu `location`: a regra lê a contagem de threads do runtime, não um quadro do seu código. A evidência
abaixo é a medida que a regra usou.

<!-- verify expect="function.{1,4}\x22\x22" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

**Evidência.** `threadcreate_total` vale 169 frente ao limiar de 80, com `gomaxprocs` em 8. As threads vêm das chamadas bloqueantes que saem do
escalonador do Go, então o código a ler é o que as faz.

<!-- verify expect="metric.{1,5}threadcreate_total" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção ponha um semáforo em volta das chamadas cgo e da E/S de arquivo em massa, e revise o uso de
`runtime.LockOSThread`. `output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'conc\.thread_creation' || true
```

## Executar

<!-- verify expect="conc\.thread_creation \(process\)" -->
```sh
./problem-conc-thread-creation
```

<!-- verify expect="^$" reject="conc\.thread_creation" -->
```sh
./problem-conc-thread-creation -fixed
```

Com `-fixed` o comando não imprime nada: os leitores passam pelo poller de rede de `os.File`, que estaciona cada goroutine sem uma thread.

## Saída esperada

O defeito imprime um achado: `conc.thread_creation` em `(process)`, porque o perfil não tem quadro de usuário para nomear. O relatório do defeito
está em [output/report.json](output/report.json), e a saída dos comandos está em [output/commands.txt](output/commands.txt).

O exemplo espera até que o runtime crie as threads dos leitores antes de a sessão começar, para que o instantâneo as conte. A contagem do perfil é
o total desde que o processo começou, e a espera para quando as threads deste exemplo estiverem três quartos de `readers` acima da contagem
anterior (150 com 200 leitores), o que supera os dois limiares: threads_min (100) e GOMAXPROCS vezes threads_factor (10). Os leitores são
liberados depois da sessão.

A correção é a diferença entre `syscall.Read(fd, ...)` em um descritor bruto e `f.Read(...)` em um `os.File` criado por `os.Pipe`: o arquivo é não
bloqueante, o poller de rede estaciona a goroutine, e nenhuma thread espera no kernel.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-conc-thread-creation
```
