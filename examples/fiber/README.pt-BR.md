# fiber

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Um pequeno serviço fiber v3 com o GopherScope montado em `/debug/gopherscope` pelo adaptador do fiber, atrás de um autorizador real.

## O que mostra

A API servida sob um prefixo público no fiber v3 pelo adaptador `adapters/fiber` (RFC-0009 §4.1, §5 R5, ADR-0002). `gsfiber.Mount` registra
o prefixo e o seu curinga `/*` no roteador do fiber, e entrega as requisições ao handler do Scope por `adaptor.HTTPHandler`; o handler
remove o prefixo, e os links da página e os cabeçalhos `Location` carregam o prefixo. O prefixo sem barra final redireciona para o prefixo
com barra. O fiber é dependência apenas deste módulo de exemplo e do adaptador, não da biblioteca (ADR-0002). Sem `-token`, o servidor
responde somente a `127.0.0.1`; com `-token`, exige o token bearer (RFC-0016 §5 R3, ADR-0011). A rota `/slug` planta um problema,
`cpu.regex_compile`: ela compila uma expressão regular a cada requisição, e `-fixed` serve a rota corrigida, que a compila uma única vez
(RFC-0016 §10.1, ADR-0021 itens 2 e 3).

## Integrar em 3 passos

A integração são três chamadas, escritas em `newService` em `main.go`:

1. Crie o `Scope` com `gopherscope.New`. Ele guarda as sessões, e `WithAuthorizer` decide quem pode chamar a API. Sem autorizador, toda
   requisição é recusada.
2. Monte a API sob um prefixo da sua aplicação fiber com `gsfiber.Mount`. O prefixo é o que o Scope serve, e o adaptador registra o prefixo
   e o seu curinga para você.
3. Abra a página em `/debug/gopherscope/`. A página inicial lista as receitas e tem o formulário que inicia uma sessão.

```go
s, err := gopherscope.New(gopherscope.WithAuthorizer(authorize))
gsfiber.Mount(app, "/debug/gopherscope", s)
// open http://127.0.0.1:8080/debug/gopherscope/ in a browser
```

## Ler o relatório

A rota `/slug` deste exemplo planta um problema: ela compila uma expressão regular a cada requisição. O relatório gravado por `-record`
tem o seu achado, de `output/report.json`:

<!-- verify expect="cpu\.regex_compile" -->
```sh
grep '"code"' output/report.json
```

Um achado tem quatro partes que um desenvolvedor júnior consegue agir.

**Título.** O título nomeia o problema: uma expressão regular compilada enquanto o programa roda, e a sua parcela da CPU.

<!-- verify expect="Regex compilation" -->
```sh
grep '"title"' output/report.json
```

**Onde.** `location` informa a função `main.compileSlug`, o arquivo `main.go` e a linha 100, que é a chamada `regexp.MustCompile` da rota.
A linha no código-fonte é a mesma:

<!-- verify expect="main\.compileSlug" -->
```sh
grep -A4 '"location"' output/report.json
```

<!-- verify expect="MustCompile" -->
```sh
sed -n '100p' main.go
```

**Evidência.** `evidence` traz a parcela da CPU que a função tomou na janela de 2 s, e o limiar da regra, `cpu.regex_share`, que é 2%. Os
números são os medidos; a página só os arredonda para exibição.

<!-- verify expect="threshold[^0-9]*0\.02" -->
```sh
grep '"threshold"' output/report.json
```

**Correção.** A correção compila a expressão uma única vez, em uma variável de nível de pacote, e casa com ela. `-fixed` serve essa versão,
e `output-fixed/report.json` não tem achado com este código:

<!-- verify expect="(?m)^0$" -->
```sh
grep -c '"cpu.regex_compile"' output-fixed/report.json || true
```

O exemplo grava logo após o processo começar, então o relatório marca o perfil como tomado durante o aquecimento: o subtipo é `warmup` e
a confiança é `low`, como dizem RFC-0003 §5 R11 e RFC-0004 §5 R3. Fora do aquecimento, a mesma regra informa o achado com confiança alta,
e a correção não muda.

<!-- verify expect="warmup" -->
```sh
grep '"subtype"' output/report.json
```

## Executar

<!-- verify expect="listening on 127\.0\.0\.1:[0-9]+" -->
```sh
./fiber -record "$(mktemp -d)"
```

<!-- verify expect="listening on 127\.0\.0\.1:[0-9]+" -->
```sh
timeout 2 ./fiber -addr 127.0.0.1:0 || [ $? -eq 124 ]
```

A coleta pela API, como faz um cliente: inicie o servidor, faça POST em `/sessions`, consulte a sessão com GET até ficar `done` e abra a
sua página de relatório.

<!-- verify expect="(?s)session [0-9a-f]{32} done.*report page: 200" -->
```sh
log=$(mktemp); ./fiber -addr 127.0.0.1:0 >"$log" 2>&1 &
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

`-record` imprime `listening on 127.0.0.1:<port>`, executa uma sessão por HTTP e grava `report.json` e `report.html` no diretório
informado; os comandos deste README gravam em um diretório temporário, então `output/` muda somente com `make examples-record`. A saída de
cada comando está em `output/commands.txt`. Sem `-record`, o servidor imprime a mesma primeira linha e atende até ser interrompido; o
`timeout` o para após 2 segundos, e o segundo comando aceita isso como status de saída 124. O bloco da API imprime `session <id> done` e
`report page: 200`.

Com `-fixed`, `-record` grava a rota corrigida em `output-fixed/`: `report.json` e `report.html` sem nenhum achado de
`cpu.regex_compile`. A rota é atingida pelo cliente de gravação durante os 2 s da sessão, então o achado vem do trabalho das requisições.

## Ao lado do middleware de pprof

O fiber tem um middleware, `github.com/gofiber/fiber/v3/middleware/pprof`, que serve os perfis brutos do Go por HTTP sob `/debug/pprof`. O
GopherScope não precisa dele: ele lê os perfis dentro do processo e serve a análise, com a localização e a evidência de cada achado, sob
`/debug/gopherscope`. Os dois podem rodar lado a lado. O middleware de pprof entrega os dados brutos a quem os lê com `go tool pprof`; o
GopherScope entrega a leitura. Este exemplo não monta o middleware de pprof.

O adaptador `adapters/fiber` entrega as requisições ao handler do Scope por `adaptor.HTTPHandler`, porque o núcleo é um handler de
`net/http` (ADR-0002). O `net/http` fica dentro do adaptador e no tipo do autorizador. O cliente que este exemplo usa para chamar a própria
API é o cliente do fiber.

## Regenerar

```sh
make examples-record EXAMPLE=fiber
```
