# grpc

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Um servidor gRPC sobre o serviço de saúde padrão de `google.golang.org/grpc`, com o GopherScope em uma porta de diagnóstico no mesmo processo.

## O que mostra

Um serviço que responde gRPC e mantém o GopherScope em uma porta de diagnóstico (RFC-0016 §3, ADR-0024 item 3). O servidor gRPC executa o
serviço de saúde do seu módulo, `google.golang.org/grpc/health`, que não precisa de código gerado próprio. A porta de diagnóstico é uma porta
HTTP, servida com `net/http` e protegida pelo autorizador: sem `-token`, ela responde somente a `127.0.0.1`, e com `-token` exige o token
bearer (RFC-0016 §5 R3, ADR-0011). O módulo gRPC é dependência apenas deste exemplo; o módulo raiz não o importa (ADR-0024 item 3). Ele está
fixado em `google.golang.org/grpc v1.85.0` no `go.mod`, a versão estável mais recente no proxy de módulos do Go quando foi conferida em
2026-11-27 (`go list -m google.golang.org/grpc@latest`).

<!-- verify expect="google\.golang\.org/grpc v1\.85\.0" -->
```sh
grep 'google.golang.org/grpc ' go.mod
```

A verificação de saúde planta um problema, `cpu.regex_compile`: `compileService` compila uma expressão regular a cada `Check` para um nome de
serviço. `-fixed` serve a verificação corrigida, que a compila uma única vez (RFC-0016 §10.1, ADR-0021 itens 2 e 3).

## Integrar em 3 passos

A integração são três passos, escritos em `newService` em `main.go`:

1. Crie o `Scope` com `gopherscope.New`. Ele guarda as sessões, e `WithAuthorizer` decide quem pode chamar a API. Sem autorizador, toda
   requisição é recusada.
2. Sirva o gRPC: registre o serviço de saúde com `healthpb.RegisterHealthServer` em um `grpc.Server`, e execute `gs.Serve` em um listener.
   O `checker` do exemplo valida o nome antes de consultar o servidor de saúde padrão.
3. Monte a API sob um prefixo da porta de diagnóstico com `mux.Handle` e `s.HandlerAt`, e abra a página em `/debug/gopherscope/`. O prefixo
   em `mux.Handle` e em `HandlerAt` deve ser o mesmo.

```go
s, err := gopherscope.New(gopherscope.WithAuthorizer(authorizer(token)))
gs := grpc.NewServer()
healthpb.RegisterHealthServer(gs, checker{Server: hs, fixed: fixed})
mux.Handle("/debug/gopherscope/", s.HandlerAt("/debug/gopherscope"))
// open http://127.0.0.1:<port>/debug/gopherscope/ in a browser
```

## Ler o relatório

A verificação de saúde deste exemplo planta um problema: `compileService` compila uma expressão regular a cada chamada. O relatório gravado
por `-record` tem o seu achado, em `output/report.json`. Os achados são as entradas do array `findings`, então os comandos abaixo leem só
essa parte.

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

**Onde.** `location` informa a função `main.compileService`, o arquivo `main.go` e a linha 55, que é a chamada `regexp.MustCompile` da
verificação. A linha no código-fonte é a mesma:

<!-- verify expect="main\.compileService" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="MustCompile" -->
```sh
sed -n '55p' main.go
```

**Evidência.** `evidence` traz a parcela da CPU que a função tomou na janela de 2 s, e o limiar da regra, `cpu.regex_share`, que é 2%. Os
números são os medidos; a página só os arredonda para exibição.

<!-- verify expect="threshold.{1,4}0\.02" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"threshold"'
```

**Correção.** A correção compila a expressão uma única vez, em uma variável de nível de pacote, e casa com ela. Neste serviço, a "requisição"
do texto do catálogo é uma chamada a `Check`. `-fixed` serve essa versão, e `output-fixed/report.json` não tem achado em `main.go`:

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

O primeiro comando inicia o servidor em portas aleatórias para os dois protocolos e imprime os dois endereços nas duas primeiras linhas. O
`timeout` o para após 2 segundos, e o comando aceita isso como status de saída 124.

<!-- verify expect="(?s)listening on 127\.0\.0\.1:[0-9]+.*grpc on 127\.0\.0\.1:[0-9]+" -->
```sh
timeout 2 ./grpc -addr 127.0.0.1:0 -grpc-addr 127.0.0.1:0 || [ $? -eq 124 ]
```

A coleta pela API, como faz um cliente: inicie o servidor, faça POST em `/sessions`, consulte a sessão com GET até ficar `done` e abra a sua
página de relatório. A sessão só vê o trabalho do serviço quando clientes gRPC o chamam, então o bloco do README inicia o servidor e segue
para a API; a execução gravada tem quatro clientes gRPC que chamam `Check` durante os 2 s da sessão.

<!-- verify expect="(?s)session [0-9a-f]{32} done.*report page: 200" -->
```sh
log=$(mktemp); ./grpc -addr 127.0.0.1:0 -grpc-addr 127.0.0.1:0 >"$log" 2>&1 &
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

O comando que serve imprime `listening on 127.0.0.1:<port>` para a porta de diagnóstico e `grpc on 127.0.0.1:<port>` para o gRPC, como as
suas duas primeiras linhas, e atende até ser interrompido. O bloco da API imprime `session <id> done` e `report page: 200`.

`-record` executa uma sessão por HTTP enquanto quatro clientes gRPC chamam o serviço de saúde, e grava o relatório no diretório informado. O
relatório completo da execução gravada está em [output/report.json](output/report.json) e a sua página em `output/report.html`; a saída de
cada comando está em [output/commands.txt](output/commands.txt). Com `-fixed`, `output-fixed/` guarda o relatório da verificação corrigida,
sem nenhum achado em `main.go`. Com `-token`, a porta de diagnóstico responde `403` a uma requisição sem o token bearer, e `200` com ele.

## Regenerar

```sh
make examples-record EXAMPLE=grpc
```
