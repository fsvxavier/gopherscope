# problem-conc-mutex-contention

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Dezesseis workers pegam um mutex, e quem o segura dorme antes de liberá-lo, então os demais formam fila atrás dele durante a maior parte da janela.

## O que mostra

O sintoma é latência que cresce com o número de requisições em voo, enquanto a CPU fica baixa: as goroutines esperam pelo lock, não pelo
trabalho. O código plantado é `critical` em [main.go](main.go): ele dorme 2 ms enquanto segura o mutex, e o seu `Unlock` é a linha que o
relatório aponta. A biblioteca tira o delta do perfil de mutex ao longo da janela e informa `conc.mutex_contention` em cada ponto onde a espera
acumulada por segundo de janela passa de `mutex_wait_ratio` (RFC-0006 §5 R4, ADR-0013). O texto do achado diz que a linha é o `Unlock`, e que a
seção crítica termina ali.

## Ler o relatório

O defeito deste exemplo está plantado em `main.critical`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos
abaixo leem apenas o array `findings`.

<!-- verify expect="conc\.mutex_contention" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título informa o tempo que as goroutines esperaram pelo mutex na janela: até 30 s.

<!-- verify expect="Mutex waiting adds up to [0-9]+ s in the window" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.critical`, o arquivo `main.go` e a linha 37, que é a linha que libera o mutex depois de dormir
enquanto o segura, de modo que os outros workers formam fila atrás dele:

<!-- verify expect="main\.critical" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="mu\.Unlock\(\)" -->
```sh
sed -n '37p' main.go
```

**Evidência.** `wait_ratio` vale 14,98 frente ao limiar de 0,5, e `contentions` conta 929 vezes em que uma goroutine precisou esperar pelo lock.

<!-- verify expect="metric.{1,5}wait_ratio" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção encurte a seção crítica, divida o lock por chave e use `sync/atomic` para contadores e flags.
`output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'conc\.mutex_contention' || true
```

## Executar

<!-- verify expect="conc\.mutex_contention main\.critical main\.go:[0-9]+" -->
```sh
./problem-conc-mutex-contention
```

<!-- verify expect="^$" reject="conc\.mutex_contention" -->
```sh
./problem-conc-mutex-contention -fixed
```

Com `-fixed` o comando não imprime nada: a espera fica fora do lock, e o lock cobre apenas a atualização, então os workers raramente esperam por ele.

## Saída esperada

O defeito imprime um achado: `conc.mutex_contention`, a função `main.critical` e a linha do seu `Unlock` em `main.go`. O relatório do defeito está
em [output/report.json](output/report.json), e a saída dos comandos está em [output/commands.txt](output/commands.txt).

O exemplo liga o perfil de mutex, em toda contenção, antes de os workers começarem, e o devolve a 0 quando o cenário termina. O motivo é uma
ordem de execução na biblioteca. A janela de um perfil de mutex liga a fração quando começa, depois que os workers já disputam o lock
(`collector/contention.go:84-90`, `110-113`), e uma espera que já estava enfileirada antes de a fração ser ligada não é amostrada (RFC-0006 §10.1,
2026-11-27, BE-F1-018). Se a janela registra alguma espera depende, então, do escalonador; por isso o exemplo define a fração por conta própria. A
biblioteca mantém uma fração que a aplicação definiu (ADR-0006 §3), então a própria biblioteca não muda.

A correção é a diferença entre `mu.Lock(); time.Sleep(hold); mu.Unlock()` e `time.Sleep(hold); mu.Lock(); n.Add(1); mu.Unlock()`: a espera fica
fora da seção crítica, e a seção é apenas a atualização.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-conc-mutex-contention
```
