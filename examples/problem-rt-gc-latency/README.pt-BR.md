# problem-rt-gc-latency

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Um laço aloca um buffer novo de 512 bytes a cada passo, enquanto um conjunto vivo grande continua alcançável, então o coletor roda quase todo o tempo.

## O que mostra

O sintoma é um serviço cuja latência cresce com o coletor de lixo: uma fração grande do tempo vai para a coleta e para as assistências que as goroutines fazem enquanto a fase de marcação roda. O código plantado é a alocação em `defect`, em [main.go](main.go): `keep = make([]byte, 512)` roda cerca de 4096 vezes por rodada, com GOGC em 10 e um conjunto vivo de 65536 objetos construído por `build`. A biblioteca rastreia o processo por dois segundos, lê o perfil de alocação na mesma sessão e informa `rt.gc_latency` quando a fração do tempo em coleta passa de `rt.gc_time_share` (0,10) ou a fração de assistências de marcação passa de `rt.gc_assist_share` (0,05). O local vem do maior alocador do usuário em `alloc_space` (RFC-0008 §5 R1, ADR-0013).

## Ler o relatório

O defeito está plantado em `main.defect`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos abaixo leem apenas o array `findings` e a evidência.

<!-- verify expect="rt\.gc_latency" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor pode usar.

**Título.** O título dá a fração do tempo de trace gasta com coleta de lixo: 31%.

<!-- verify expect="Garbage collection takes [0-9]+% of the trace time" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` dá a função `main.defect`, o arquivo `main.go` e a linha 47, que é a alocação que alimenta o coletor:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="keep = make\(\[\]byte, 512\)" -->
```sh
sed -n '47p' main.go
```

**Evidência.** `gc_time_share` é 0,3105 do tempo de trace, contra o limiar de 0,10. `gc_assist_share` é 0,2717 do tempo de trace gasto em assistências de marcação pelas goroutines do programa, contra 0,05.

<!-- verify expect="gc_time_share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O buffer é alocado uma vez e reutilizado em cada passo, então o laço não aloca nada e o coletor não tem trabalho. Não usa `sync.Pool`: sob o detector de corrida um pool descarta parte dos `Put` de propósito, e a versão corrigida voltaria a alocar (RFC-0008 §10.1, 2026-11-27). `output-fixed/report.json` não tem achado desse código, e o comando abaixo não imprime nada:

<!-- verify expect="^$" reject="rt\.gc_latency" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep 'rt\.gc_latency' || true
```

## Executar

<!-- verify expect="rt\.gc_latency main\.defect main\.go:[0-9]+" -->
```sh
./problem-rt-gc-latency
```

<!-- verify expect="^$" reject="rt\.gc_latency" -->
```sh
./problem-rt-gc-latency -fixed
```

Com `-fixed` o comando não imprime nada: as frações medidas da versão corrigida ficam abaixo dos limiares.

O exemplo fixa GOGC em 10 enquanto a carga roda e devolve o valor anterior depois. A sessão pega o trace primeiro e o perfil de alocação em seguida. Medido neste exemplo: com o perfil primeiro, o local ficou instável e nunca foi o laço: a construção do conjunto vivo (`main.build main.go:32`) ou `(process)`; com o trace primeiro, é o laço.

## Saída esperada

O defeito imprime um achado: `rt.gc_latency`, a função `main.defect` e a linha 47 de `main.go`. O relatório do defeito está em [output/report.json](output/report.json), e a saída dos comandos está em [output/commands.txt](output/commands.txt).

A correção é a diferença de `keep = make([]byte, 512)` dentro do laço para um `buf := make([]byte, 512)` antes dele. O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regravar

```sh
make examples-record EXAMPLE=problem-rt-gc-latency
```
