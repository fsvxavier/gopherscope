# problem-io-slow-external-call

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Oitenta goroutines chamam um servidor que responde tarde, sem prazo, então cada uma espera pela rede durante todo o tempo que o servidor leva.

## O que mostra

O sintoma é um manipulador de requisição que espera por um serviço externo: muitas goroutines se acumulam na espera de rede, e ficam ali enquanto o
serviço estiver lento. O código plantado é `fetch` em [main.go](main.go): uma ida e volta por um `http.Transport` sem prazo, cuja linha o relatório
aponta. A biblioteca lê o perfil de goroutines e informa `io.slow_external_call` para o grupo de goroutines que esperam nessa chamada, quando há
mais do que `extcall_min_goroutines` delas (RFC-0007 §5 R1, ADR-0013). O servidor é um servidor local `net/http/httptest`, então nenhuma rede sai do
processo (ADR-0021 item 5).

## Ler o relatório

O defeito deste exemplo está plantado em `main.fetch`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os comandos
abaixo leem apenas o array `findings`.

<!-- verify expect="io\.slow_external_call" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título conta as goroutines que esperam por uma chamada externa lenta: 80.

<!-- verify expect="[0-9]+ goroutines wait on a slow external call" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.fetch`, o arquivo `main.go` e a linha 49, que é a linha que espera a resposta de um serviço externo sem
timeout:

<!-- verify expect="main\.fetch" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="tr\.RoundTrip\(req\)" -->
```sh
sed -n '49p' main.go
```

**Evidência.** `waiting_goroutines` vale 80 frente ao limiar de 50: as goroutines esperam pela mesma chamada ao mesmo tempo.

<!-- verify expect="metric.{1,5}waiting_goroutines" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Correção.** O catálogo sugere que a correção coloque `context.WithTimeout` em toda chamada externa, defina `Timeout` no `http.Client`, e use
`QueryContext` nas consultas. `output-fixed/report.json` não tem achado deste código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'io.slow_external_call' || true
```

## Executar

<!-- verify expect="io\.slow_external_call main\.fetch main\.go:[0-9]+" -->
```sh
./problem-io-slow-external-call
```

<!-- verify expect="^$" reject="io\.slow_external_call" -->
```sh
./problem-io-slow-external-call -fixed
```

Com `-fixed` o comando não imprime nada: cada requisição tem um prazo de 100 ms, então a sua goroutine termina antes do instantâneo.

## Saída esperada

O defeito imprime um achado: `io.slow_external_call`, a função `main.fetch` e a linha da ida e volta em `main.go`. A sua confiança é `low`, não o
`medium` de RFC-0007 §5 R1: com um instantâneo e nenhum minuto de espera, uma contagem de goroutines em voo ainda não é prova de chamada lenta. A
regra mantém `medium` apenas com os minutos acima de `extcall_min_minutes`, ou com um par de instantâneos, como registra RFC-0007 §10.1
(BE-F1-014, 2026-11-26). O exemplo tira um instantâneo, então a confiança é `low`.

O relatório do defeito está em [output/report.json](output/report.json), e a saída dos comandos está em [output/commands.txt](output/commands.txt).

A correção é a diferença entre `http.NewRequestWithContext(context.Background(), ...)` e `context.WithTimeout(context.Background(), 100 * time.Millisecond)`
na mesma requisição: a ida e volta retorna quando o prazo passa, em vez de esperar por um servidor que não responde a tempo.

O relatório da versão corrigida está em [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-io-slow-external-call
```
