# worker

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Um serviço sem rota HTTP própria: um laço de trabalho consulta os seus jobs, e o GopherScope lê o processo por uma porta de diagnóstico, ou por
um arquivo de relatório.

## O que mostra

Um worker que não tem API para o seu trabalho (RFC-0016 §3, ADR-0024 item 2). O seu laço pega jobs até o programa parar; o GopherScope fica em
uma porta de diagnóstico sob `/debug/gopherscope`, atrás do autorizador (RFC-0016 §5 R3, ADR-0011). Sem `-token`, a porta responde somente a
`127.0.0.1`; com `-token`, exige o token bearer. O laço planta um problema, `cpu.regex_compile`: `compileRule` compila uma expressão regular a
cada job, e `-fixed` executa a verificação corrigida, que a compila uma única vez (RFC-0016 §10.1, ADR-0021 itens 2 e 3).

O exemplo mostra as duas formas de ler um relatório sem uma página: o arquivo que `-report` grava, e uma linha de log por problema com
`log/slog` (ADR-0024 item 2).

## Integrar em 3 passos

A integração são três chamadas, escritas em `newDiag` e `main` em `main.go`:

1. Crie o `Scope` com `gopherscope.New`. Ele guarda as sessões, e `WithAuthorizer` decide quem pode chamar a API. Sem autorizador, toda
   requisição é recusada.
2. Monte a API sob um prefixo do seu servidor com `mux.Handle` e `s.HandlerAt`. O prefixo em `mux.Handle` e em `HandlerAt` deve ser o mesmo.
   Um serviço que não tem servidor pode chamar `s.Run` e gravar o relatório por conta própria, como faz `-report`.
3. Abra a página em `/debug/gopherscope/`, ou leia o arquivo de relatório e as linhas de log que `-report` grava.

```go
s, err := gopherscope.New(gopherscope.WithAuthorizer(authorizer(token)))
mux.Handle("/debug/gopherscope/", s.HandlerAt("/debug/gopherscope"))
// open http://127.0.0.1:<port>/debug/gopherscope/ in a browser
```

## Ler o relatório

O laço deste exemplo planta um problema: `compileRule` compila uma expressão regular a cada job. O relatório gravado por `-record` tem o seu
achado, em `output/report.json`. Os achados são as entradas do array `findings`, então os comandos abaixo leem só essa parte.

<!-- verify expect="cpu\.regex_compile" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título nomeia o problema: uma expressão regular compilada enquanto o programa roda, e a sua parcela da CPU.

<!-- verify expect="Regex compilation during warm-up uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Onde.** `location` informa a função `main.compileRule`, o arquivo `main.go` e a linha 51, que é a chamada `regexp.MustCompile` da
verificação. A linha no código-fonte é a mesma:

<!-- verify expect="main\.compileRule" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="MustCompile" -->
```sh
sed -n '51p' main.go
```

**Evidência.** `evidence` traz a parcela da CPU que a função tomou na janela de 2 s, e o limiar da regra, `cpu.regex_share`, que é 2%. Os
números são os medidos; a página só os arredonda para exibição.

<!-- verify expect="threshold.{1,4}0\.02" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"threshold"'
```

**Correção.** A correção compila a expressão uma única vez, em uma variável de nível de pacote, e casa com ela. Em um worker, a "requisição"
do texto do catálogo é um job do laço. `-fixed` serve essa versão, e `output-fixed/report.json` não tem achado em `main.go`:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c '"code"' || true
```

O exemplo grava logo após o processo começar, então o relatório marca o perfil como tomado durante o aquecimento: o subtipo é `warmup` e a
confiança é `low`, como dizem RFC-0003 §5 R11 e RFC-0004 §5 R3. Fora do aquecimento, a mesma regra informa o achado com confiança alta, e a
correção não muda.

<!-- verify expect="warmup" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"subtype"'
```

## Executar

O primeiro comando executa uma sessão do laço e grava `report.json` no arquivo informado. Ele registra uma linha por problema e termina.

<!-- verify expect="level=WARN msg=problem code=cpu\.regex_compile function=main\.compileRule file=main\.go line=51" -->
```sh
./worker -report "$(mktemp -d)/report.json"
```

O segundo comando serve a porta de diagnóstico até ser interrompido. O `timeout` o para após 2 segundos, e o comando aceita isso como status de
saída 124.

<!-- verify expect="listening on 127\.0\.0\.1:[0-9]+" -->
```sh
timeout 2 ./worker -addr 127.0.0.1:0 || [ $? -eq 124 ]
```

A coleta pela API, como faz um cliente: inicie o worker, faça POST em `/sessions`, consulte a sessão com GET até ficar `done` e abra a sua
página de relatório. O worker não precisa de requisição própria: o laço é o trabalho que a sessão vê.

<!-- verify expect="(?s)session [0-9a-f]{32} done.*report page: 200" -->
```sh
log=$(mktemp); ./worker -addr 127.0.0.1:0 >"$log" 2>&1 &
pid=$!; trap 'kill $pid' EXIT
for i in $(seq 1 50); do grep -q '^listening on' "$log" && break; sleep 0.1; done
base="http://$(sed -n 's/^listening on //p' "$log")/debug/gopherscope"
# 1. POST /sessions starts the session and answers 202 with its id
id=$(curl -s -X POST -H 'Content-Type: application/json' -d '{"recipe":"cpu-high","window":"2s"}' "$base/sessions" | sed 's/.*"id":"\([0-9a-f]*\)".*/\1/')
# 2. GET /sessions/{id} until the state is done
for i in $(seq 1 100); do curl -s "$base/sessions/$id" | grep -q '"state":"done"' && break; sleep 0.2; done
echo "session $id done"
# 3. the report page of the session opens
curl -s -o /dev/null -w 'report page: %{http_code}\n' -H 'Accept: text/html' "$base/sessions/$id/report"
```

## Saída esperada

`-report` imprime uma linha para o achado, `level=WARN msg=problem code=cpu.regex_compile function=main.compileRule file=main.go line=51`, e
grava o relatório no arquivo informado. O relatório completo da execução gravada está em [output/report.json](output/report.json) e a sua página
em `output/report.html`; a saída de cada comando está em [output/commands.txt](output/commands.txt).

O comando que serve imprime `listening on 127.0.0.1:<port>` como sua primeira linha e atende até ser interrompido; o `timeout` o para após 2
segundos, e o segundo comando aceita isso como status de saída 124. O bloco da API imprime `session <id> done` e `report page: 200`.

Com `-fixed`, `-record` grava a verificação corrigida em `output-fixed/`: o relatório não tem achado em `main.go`. Uma execução sem `-token`
atende somente 127.0.0.1; com `-token`, a porta responde `403` a uma requisição sem o token bearer, e `200` com ele.

## Regenerar

```sh
make examples-record EXAMPLE=worker
```
