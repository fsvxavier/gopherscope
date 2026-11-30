# problem-io-conn-pool-starvation

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Trinta requisições compartilham uma conexão com um host, então vinte e nove delas esperam no transporte por essa conexão.

## O que mostra

O sintoma é um serviço cujas chamadas de saída formam fila mesmo com o host remoto saudável: as goroutines não estão lentas, elas esperam por
uma conexão livre. O código plantado é o transporte do defeito em [main.go](main.go): `MaxConnsPerHost` definido como 1, com trinta goroutines
que chamam `fetch` por ele. A biblioteca lê o dump de goroutines e informa `io.conn_pool_starvation` para o grupo que espera em
`net/http.(*Transport).getConn`, quando mais de `pool_min_waiters` goroutines esperam ali (RFC-0007 §5 R2, ADR-0013). Esperar por uma conexão
significa que nenhuma estava livre, então a confiança é alta. O servidor é um servidor local `net/http/httptest` (ADR-0021 item 5).

## Ler o relatório

O defeito deste exemplo está plantado em `main.fetch`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos
abaixo leem apenas o array `findings`.

<!-- verify expect="io\.conn_pool_starvation" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título conta as goroutines que esperam por uma conexão livre: 29. O subtipo `http` diz que a espera é por conexões HTTP.

<!-- verify expect="[0-9]+ goroutines wait for a free connection" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.fetch`, o arquivo `main.go` e a linha 46, que é a linha que recebe uma resposta do transporte, onde as
goroutines entram na fila por uma conexão:

<!-- verify expect="main\.fetch" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="tr\.RoundTrip\(req\)" -->
```sh
sed -n '46p' main.go
```

**Evidência.** `waiting_goroutines` vale 29 frente ao limiar de 10.

<!-- verify expect="metric.{1,5}waiting_goroutines" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção ajuste `SetMaxOpenConns`, `SetMaxIdleConns` e `MaxConnsPerHost` à concorrência real, e feche o corpo
de cada resposta com `defer`. `output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'io.conn_pool_starvation' || true
```

## Executar

<!-- verify expect="io\.conn_pool_starvation main\.fetch main\.go:[0-9]+" -->
```sh
./problem-io-conn-pool-starvation
```

<!-- verify expect="^$" reject="io\.conn_pool_starvation" -->
```sh
./problem-io-conn-pool-starvation -fixed
```

Com `-fixed` o comando não imprime nada: o transporte mantém uma conexão para cada requisição, então nenhuma goroutine espera por conexão.

## Saída esperada

O defeito imprime um achado: `io.conn_pool_starvation`, a função `main.fetch` e a linha da ida e volta em `main.go`. O relatório do defeito está em
[output/report.json](output/report.json), e a saída dos comandos está em [output/commands.txt](output/commands.txt).

A correção é a diferença entre `&http.Transport{MaxConnsPerHost: 1}` e `&http.Transport{MaxConnsPerHost: requests}`: cada requisição pode ter a
sua própria conexão, então nenhuma espera no pool. A correção sugerida pela regra é o mesmo limite, mais a verificação de que os corpos das
respostas são fechados, o que o exemplo faz.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-io-conn-pool-starvation
```
