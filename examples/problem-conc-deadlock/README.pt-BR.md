# problem-conc-deadlock

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Duas goroutines pegam dois mutexes em ordens opostas e ficam bloqueadas uma na outra, e mais cinquenta esperam pelo primeiro mutex atrás delas.

## O que mostra

O sintoma é um conjunto de requisições que nunca terminam enquanto o processo está no ar, todas esperando o mesmo lock. O código plantado está
em [main.go](main.go): `deadlock` inicia uma goroutine que pega `a` e depois `b`, e outra que pega `b` e depois `a`, de modo que cada uma segura o
mutex que a outra precisa. Cinquenta goroutines iniciadas por `deadlock` esperam por `a` em `wait`. A biblioteca lê o dump de goroutines e
informa `conc.deadlock` para o grupo que espera há mais tempo, quando a parcela de goroutines da aplicação em espera de sincronização passa de
`stuck_fraction` (RFC-0006 §5 R3, ADR-0013).

## Ler o relatório

O defeito deste exemplo está plantado em `main.wait`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos
abaixo leem apenas o array `findings`.

<!-- verify expect="conc\.deadlock" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título diz que todas as goroutines do programa estão presas esperando um lock.

<!-- verify expect="100% of the goroutines are stuck waiting" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.wait`, o arquivo `main.go` e a linha 32, que é a linha que pega o primeiro lock de um par, a espera
que nunca retorna:

<!-- verify expect="main\.wait" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="a\.Lock\(\)" -->
```sh
sed -n '32p' main.go
```

**Evidência.** `stuck_fraction` vale 1 frente ao limiar de 0,5: todas as goroutines do instantâneo estão paradas em um lock.

<!-- verify expect="metric.{1,5}stuck_fraction" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção pegue os locks em uma única ordem, adie cada `Unlock` logo após o seu `Lock`, e não faça E/S
enquanto um lock está preso. `output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'conc\.deadlock' || true
```

## Executar

<!-- verify expect="conc\.deadlock main\.wait main\.go:[0-9]+" -->
```sh
./problem-conc-deadlock
```

<!-- verify expect="^$" reject="conc\.deadlock" -->
```sh
./problem-conc-deadlock -fixed
```

Com `-fixed` o comando não imprime nada: cada goroutine pega `a` antes de `b`, então todas terminam e nenhuma fica bloqueada.

## Saída esperada

O defeito imprime um achado: `conc.deadlock`, a função `main.wait` e a linha do seu `Lock` em `main.go`. O relatório do defeito está em
[output/report.json](output/report.json), e a saída dos comandos está em [output/commands.txt](output/commands.txt).

O exemplo executa a biblioteca com `conc.stuck_min_minutes` em 0, em vez do padrão 1. O runtime grava os minutos que uma goroutine esperou só
depois que o coletor de lixo a varreu, e um instantâneo tirado de imediato não tem esses valores, então o padrão não contaria nada. Com 0, a
regra verifica a forma do problema: a parcela de goroutines presas em uma sincronização, e o grupo que espera. Os próprios minutos são provados
pelos fixtures gravados de `detector/conc` (RFC-0006 §10.1), e não por este exemplo.

A correção é a diferença entre `a.Lock(); b.Lock()` em uma goroutine e `b.Lock(); a.Lock()` na outra para a mesma ordem em todas elas, `a` e
depois `b`: nenhuma goroutine espera por um mutex que outra segura para sempre.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

As goroutines do defeito não são liberadas. O Go permite que uma goroutine desbloqueie um mutex que outra travou, então uma liberação é possível
em princípio, mas um `Unlock` vindo de fora do par deixa os `Unlock` próprios do par desbalanceados, e um `Unlock` desbalanceado é um erro fatal
(`sync: unlock of unlocked mutex`). Por isso as goroutines permanecem bloqueadas até o processo terminar, o que este exemplo aceita. O teste
executa o defeito em um processo filho por esse motivo, de modo que as goroutines do defeito nunca aparecem no dump do teste que confere a versão
corrigida, qualquer que seja a ordem dos testes (`-count`, `-shuffle`).

## Regenerar

```sh
make examples-record EXAMPLE=problem-conc-deadlock
```
