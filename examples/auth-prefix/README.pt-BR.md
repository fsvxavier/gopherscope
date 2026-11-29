# auth-prefix

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Um serviço `net/http` cujo GopherScope é publicado atrás de um proxy reverso em `/svc/gs`, com um token bearer na frente.

## O que mostra

Duas coisas que um serviço precisa acertar antes de expor o GopherScope (ADR-0011, RFC-0009 §5 R3, RFC-0016 §7):

- **Autorização.** A API recusa uma requisição sem o token com `403 unauthorized` e atende uma com ele. Sem `-token`, ela atende somente
  `127.0.0.1`, e `serve` se recusa a iniciar em qualquer outro endereço público sem token.
- **Prefixo atrás de um proxy.** O GopherScope escuta em um endereço interno sob `/internal/gs`, e um proxy reverso o publica em
  `/svc/gs`. O proxy define `X-Forwarded-Prefix: /svc/gs`, e a API só o lê porque `WithTrustProxy` está definido nesse handler. O
  `Location` de `POST /sessions` passa a trazer `/svc/gs`, então um cliente atrás do proxy o segue. Sem `WithTrustProxy` o cabeçalho é
  ignorado, e o `Location` aponta para a montagem interna `/internal/gs`, que o proxy não publica: um cliente atrás do proxy recebe 404
  ao segui-lo.

## Integrar em 3 passos

A integração são três chamadas, escritas em `newBackend` e `newProxy` em `main.go`:

1. Crie o `Scope` com `gopherscope.New`, com `WithAuthorizer` e, somente atrás de um proxy que define o cabeçalho por conta própria,
   `WithTrustProxy`. Sem autorizador, toda requisição é recusada.
2. Monte-o com `s.HandlerAt` sob o prefixo interno, e coloque na frente dele um proxy reverso que reescreva o prefixo público para o
   interno, defina `X-Forwarded-Prefix` (sobrescrevendo qualquer valor que o cliente tenha enviado) e repasse o cabeçalho `Authorization`.
3. Abra a página em `/svc/gs/` pelo proxy. A página inicial lista as receitas e tem o formulário que inicia uma sessão.

```go
s, err := gopherscope.New(gopherscope.WithAuthorizer(authorize), gopherscope.WithTrustProxy())
mux.Handle("/internal/gs/", s.HandlerAt("/internal/gs"))
// the proxy publishes it: /svc/gs/... -> /internal/gs/..., with X-Forwarded-Prefix: /svc/gs
```

## Ler o relatório

Este exemplo não planta nenhum problema, então o relatório próprio dele não tem achado. Para mostrar como é um achado, segue um real, do
relatório gravado de `problem-cpu-busy-loop` (`../problem-cpu-busy-loop/output/report.json`):

<!-- verify expect="cpu\.busy_loop" -->
```sh
grep '"code"' ../problem-cpu-busy-loop/output/report.json
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir:

- **Título:** `Busy loop with no blocking uses 100% of the CPU`. Ele nomeia o problema em uma linha.
- **Onde:** `location` informa a função `main.Spin`, o arquivo `main.go` e a linha 29. Comece por ali.
- **Evidência:** `core_fraction` vale 0,995 frente ao limiar 0,9 em uma janela de 2 s, então a função ocupou quase um núcleo inteiro durante
  a janela. O número é medido; a página só o arredonda para exibição.
- **Correção:** `Replace the busy wait with a blocking channel, sync.Cond or time.Ticker, and respect the context.` O campo `why` diz o que a
  espera ocupada custa: um núcleo é perdido por goroutine nesse estado.

## Executar

Sem token, o endereço público deve ser o de loopback. O `timeout` para o servidor após 2 segundos, e o comando aceita isso como status de
saída 124. A primeira linha é a do proxy público e a segunda é a do ouvinte interno:

<!-- verify expect="(?s)listening on 127\.0\.0\.1:[0-9]+.*internal on 127\.0\.0\.1:[0-9]+" -->
```sh
timeout 2 ./auth-prefix -addr 127.0.0.1:0 || [ $? -eq 124 ]
```

Com token, o servidor recusa uma requisição sem ele e atende uma que o envia. O token é gerado a cada execução, então os comandos nunca o
imprimem:

<!-- verify expect="(?s)without token: 403.*with token: 200" -->
```sh
tok=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
log=$(mktemp); ./auth-prefix -addr 127.0.0.1:0 -token "$tok" >"$log" 2>&1 &
pid=$!; trap 'kill $pid' EXIT
for i in $(seq 1 50); do grep -q '^listening on' "$log" && break; sleep 0.1; done
base="http://$(sed -n 's/^listening on //p' "$log")/svc/gs"
curl -s -o /dev/null -w 'without token: %{http_code}\n' "$base/"
curl -s -o /dev/null -w 'with token: %{http_code}\n' -H "Authorization: Bearer $tok" "$base/"
```

A coleta pelo proxy, como faz um cliente: inicie o servidor, faça POST em `/sessions`, consulte a sessão com GET até ficar `done` e abra a
sua página de relatório. Toda requisição leva o token e passa por `/svc/gs`:

<!-- verify expect="(?s)session [0-9a-f]{32} done.*report page: 200" -->
```sh
tok=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
log=$(mktemp); ./auth-prefix -addr 127.0.0.1:0 -token "$tok" >"$log" 2>&1 &
pid=$!; trap 'kill $pid' EXIT
for i in $(seq 1 50); do grep -q '^listening on' "$log" && break; sleep 0.1; done
base="http://$(sed -n 's/^listening on //p' "$log")/svc/gs"
auth="Authorization: Bearer $tok"
# 1. POST /sessions starts the session and answers 202 with its id
id=$(curl -s -X POST -H "$auth" -H 'Content-Type: application/json' -d '{"recipe":"cpu-high","window":"2s"}' "$base/sessions" | sed 's/.*"id":"\([0-9a-f]*\)".*/\1/')
# 2. GET /sessions/{id} until the state is done
for i in $(seq 1 100); do curl -s -H "$auth" "$base/sessions/$id" | grep -q '"state":"done"' && break; sleep 0.2; done
echo "session $id done"
# 3. the report page of the session opens through the proxy
curl -s -o /dev/null -w 'report page: %{http_code}\n' -H "$auth" -H 'Accept: text/html' "$base/sessions/$id/report"
```

## Saída esperada

`auth-prefix -addr 127.0.0.1:0` imprime `listening on 127.0.0.1:<port>` e `internal on 127.0.0.1:<port>`, e depois atende até ser
interrompido. `-record <dir>` executa uma sessão pelo proxy com um token aleatório, e grava `report.json` e `report.html` em `<dir>`; o
token nunca é impresso.

Os blocos de token imprimem `without token: 403` e `with token: 200`. O bloco de coleta imprime `session <id> done` e `report page: 200`.

A saída real de cada bloco verificado está em `output/commands.txt`. O relatório da execução gravada está em `output/report.json` e
`output/report.html`. Os links da página de relatório se resolvem por `/svc/gs`, e o teste `TestLinksBehindProxy` os confere.

Os comandos deste README não gravam nada no diretório do exemplo, então `output/` muda somente com `make examples-record`.

## Regenerar

```sh
make examples-record EXAMPLE=auth-prefix
```
