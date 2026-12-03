# problem-conc-goroutine-leak

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

As goroutines são iniciadas em ritmo constante, e cada uma fica bloqueada em um envio que ninguém recebe, então a contagem cresce com a janela.

## O que mostra

O sintoma é um processo cuja contagem de goroutines continua subindo enquanto o serviço está no ar. O código plantado é `send` em
[main.go](main.go): uma goroutine envia em um canal sem buffer que nenhuma goroutine recebe, iniciada a cada 5 ms por `leak`. A biblioteca tira
dois instantâneos do perfil de goroutines com um segundo de intervalo e informa `conc.goroutine_leak` para o grupo de goroutines empilhadas na
mesma linha, quando o crescimento entre eles passa de `leak_min_growth` e a contagem final passa de `leak_min_count` (RFC-0006 §5 R2, ADR-0013).
O par de instantâneos é a única evidência usada aqui: o perfil de vazamento do runtime não é necessário.

## Ler o relatório

O defeito deste exemplo está plantado em `main.send`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos
abaixo leem apenas o array `findings`.

<!-- verify expect="conc\.goroutine_leak" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título conta as goroutines que se acumulam entre os dois instantâneos: 193 a mais.

<!-- verify expect="Goroutines pile up: [0-9]+ more between snapshots" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.send`, o arquivo `main.go` e a linha 27, que é a linha que envia em um canal que ninguém recebe, de
modo que a goroutine fica bloqueada depois que a janela termina:

<!-- verify expect="main\.send" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="ch <- 1" -->
```sh
sed -n '27p' main.go
```

**Evidência.** `growth` vale 193 goroutines entre os dois instantâneos, frente ao limiar de 50. `goroutines_first` e `goroutines_second` mostram a
contagem em cada instantâneo.

<!-- verify expect="metric.{1,5}growth" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção dê a cada goroutine uma saída: um contexto cancelável em cada `select`, e um remetente que feche o
canal. `output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'conc\.goroutine_leak' || true
```

## Executar

<!-- verify expect="conc\.goroutine_leak main\.send main\.go:[0-9]+" -->
```sh
./problem-conc-goroutine-leak
```

<!-- verify expect="^$" reject="conc\.goroutine_leak" -->
```sh
./problem-conc-goroutine-leak -fixed
```

Com `-fixed` o comando não imprime nada: as goroutines saem antes do segundo instantâneo, então não há crescimento a relatar.

## Saída esperada

O defeito imprime um achado: `conc.goroutine_leak`, a função `main.send` e a linha do envio em `main.go`. O relatório do defeito está em
[output/report.json](output/report.json), e a saída dos comandos está em [output/commands.txt](output/commands.txt).

A correção é a diferença entre `make(chan int)` e `make(chan int, 1)`: o canal tem espaço para o único valor, então o envio se completa e a
goroutine termina antes do passo seguinte. Nada fica bloqueado, então o segundo instantâneo não cresce. O buffer serve aqui porque há um único
envio e o valor não é necessário depois dele. Com vários envios, ou com um receptor que pode ter desaparecido, um buffer só adia o bloqueio: use
um `select` com `ctx.Done()` no envio, ou garanta que exista um receptor.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

O exemplo libera as goroutines do defeito depois da janela, então o teste e o programa terminam com a contagem de goroutines com que começaram.

## Regenerar

```sh
make examples-record EXAMPLE=problem-conc-goroutine-leak
```
