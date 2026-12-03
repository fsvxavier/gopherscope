# problem-io-n-plus-one

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Uma lista faz uma consulta para cada um dos seus cinquenta itens, em um laço, quando uma consulta para a lista inteira bastaria.

## O que mostra

O sintoma é uma requisição cujo tempo no banco cresce com o número de linhas que ela lista: cada linha custa uma ida e volta. O código plantado é
`listOrders` em [main.go](main.go): um laço que chama `getItem`, o ponto de entrada de acesso a dados, uma vez para cada item. O banco é um driver
em processo de `pkg/sqltest` que gasta 1 ms de CPU em cada consulta, então o custo aparece no perfil de CPU, e nenhuma rede sai do processo
(ADR-0021 item 5). A biblioteca lê o perfil de CPU e informa `io.n_plus_one` na linha do laço que chama `getItem`, quando essa linha toma mais do
que `nplus_share` das amostras que passam por `database/sql` e essas amostras passam de `nplus_min_share` do perfil (RFC-0007 §5 R3, ADR-0013).
A confiança desta regra é sempre `low`: o perfil mostra a concentração, e o README do achado manda o leitor conferir que a chamada está dentro de
um laço.

## Ler o relatório

O defeito deste exemplo está plantado em `main.listOrders`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os
comandos abaixo leem apenas o array `findings`.

<!-- verify expect="io\.n_plus_one" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título diz que uma linha toma todas as amostras das chamadas ao banco: 100%.

<!-- verify expect="One line accounts for [0-9]+% of the CPU samples in database calls" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.listOrders`, o arquivo `main.go` e a linha 66, que é a linha que chama o banco uma vez para cada
pedido, dentro do laço:

<!-- verify expect="main\.listOrders" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="getItem\(ctx, db, id\)" -->
```sh
sed -n '66p' main.go
```

**Evidência.** `sql_share` vale 0,995 frente ao limiar de 0,6, e `sql_total_share` vale 0,8739 frente a 0,1: as chamadas ao banco desta linha são
a maior parte do trabalho.

<!-- verify expect="metric.{1,5}sql_share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção busque tudo de uma vez com `WHERE id = ANY($1)` ou um `JOIN`, e carregue em lotes.
`output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'io.n_plus_one' || true
```

## Executar

<!-- verify expect="io\.n_plus_one main\.listOrders main\.go:[0-9]+" -->
```sh
./problem-io-n-plus-one
```

<!-- verify expect="(?s).*" reject="io\.n_plus_one" -->
```sh
./problem-io-n-plus-one -fixed
```

Com `-fixed` o comando imprime `cpu.busy_loop main.process main.go:<line>` e nada sobre o banco: a lista é lida com uma consulta, e as linhas são
somadas no próprio código do programa.

## Saída esperada

O defeito imprime um achado: `io.n_plus_one`, a função `main.listOrders` e a linha da chamada `getItem` em `main.go`. O relatório do defeito está
em [output/report.json](output/report.json), e a saída dos comandos está em [output/commands.txt](output/commands.txt).

A correção é a diferença entre um `getItem` por item em um laço e um `SELECT value FROM items` para a lista inteira, seguido do trabalho do próprio
programa sobre as linhas (`process`).

A versão corrigida tem outro achado, e isso é esperado. `process` é uma soma de quadrados sobre uma tabela, repetida 10 000 vezes, que é trabalho
de CPU no código do próprio programa, então a biblioteca informa `cpu.busy_loop` nele com severidade `medium` (RFC-0004 §5 R6). Ele não faz parte
do problema N+1 e não é um achado `high` ou `critical`, então o teste do exemplo o permite (RFC-0016 §10.1, 2026-11-27, item 3). Ele está em
[output-fixed/report.json](output-fixed/report.json).

A biblioteca também precisa que as amostras do driver cheguem à análise. Até 2026-11-27 a autoexclusão descartava toda amostra com um quadro de
`pkg/sqltest`, o que deixava este exemplo com cerca de 15 amostras de cerca de 200 (RFC-0003 §10.1, 2026-11-27, BE-F1-018). A isenção agora
mantém `pkg/sqltest`, como mantém `internal/testprog`.

## Regenerar

```sh
make examples-record EXAMPLE=problem-io-n-plus-one
```
