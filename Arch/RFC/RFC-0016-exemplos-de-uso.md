# RFC-0016 — Exemplos de uso: forma de `examples/<nome>/`, relatórios gerados e gate no CI

- **Status:** aceito (owner, 2026-11-26)
- **Data:** 2026-11-26
- **Decisões que implementa:** ADR-0020, ADR-0021, ADR-0002, ADR-0011, ADR-0009, ADR-0005
- **Origem:** pedidos do owner em 2026-11-26 (ADR-0020 e ADR-0021, Origem)
- **Referências:** RFC-0001, RFC-0003, RFC-0004, RFC-0005, RFC-0006, RFC-0007, RFC-0009, RFC-0010, RFC-0011, RFC-0015, DER-02, PRJ-01, PRJ-04 §3, PRJ-05 §3, PRJ-06, PRJ-08 §2, §3

## 1. Problema

Quem avalia o GopherScope quer ver em poucos minutos quatro coisas:

- como ele entra no código;
- que comando rodar;
- que relatório sai quando o serviço está saudável;
- que relatório sai para cada problema que o pprof permite encontrar.

Os exemplos são o primeiro contato (PRJ-01) e o modelo que o usuário copia. Exemplo que não compila, comando que não funciona ou relatório que não bate com a versão atual custa mais do que não ter exemplo.

Este RFC fixa a forma de cada `examples/<nome>/`, como os relatórios de exemplo são gerados e conferidos, e o gate que impede os exemplos de envelhecerem.

## 2. Escopo e fora de escopo

- **Escopo:**
  - a estrutura de pasta e de módulo e o conteúdo do `README.md`;
  - a interface comum dos exemplos de servidor;
  - `output/`, `output-fixed/` e a regravação;
  - o teste de cada exemplo;
  - os alvos `make examples` e `make examples-record` e o passo do CI;
  - os exemplos até a F2: os de ADR-0020 item 8, salvo as linhas `defect-*`, mais `healthy` e os 19 `problem-*` de ADR-0021.
- **Fora de escopo:**
  - o teste ponta a ponta por framework (BE-F2-010, RFC-0009 §9 T7), que usa os binários deste RFC;
  - os exemplos godoc (`example_test.go` nos pacotes, PRJ-08 §7);
  - os exemplos dos guias de `Arch/Runbooks/` (BE-F2-008);
  - os exemplos dos três códigos de trace (F3, RFC-0008), de `otel` (RFC-0014) e de `custom-detector` (F4), que seguem este RFC quando nascerem.

## 3. Modelo

Um exemplo é uma pasta com estes arquivos:

| Arquivo | Obrigatório | Conteúdo |
|---|---|---|
| `go.mod`, `go.sum` | sim | módulo `example.com/gopherscope-examples/<nome>` (domínio reservado para exemplo, fora do caminho da biblioteca; ver I4); `require github.com/fsvxavier/gopherscope v0.0.0` com `replace github.com/fsvxavier/gopherscope => ../..` e, se usar adaptador, o `replace` do satélite; diretiva `go` igual à do raiz (`go 1.26.0`, ADR-0012, RFC-0001 §10.1) |
| `main.go` | sim | programa com cabeçalho de arquivo e comentário de pacote `Command <nome> …` (PRJ-08 §7) |
| `README.md` | sim | seções de §5 R2, em inglês (idioma da documentação do código, `README.md` da raiz) |
| `example_test.go` | sim | invariantes de §5 R4 e comandos de §5 R6 |
| `output/` | sim | gerado por `make examples-record` (§5 R5) |
| `output-fixed/` | `problem-*` e os exemplos de servidor (§10.1) | relatório do modo `-fixed` (ADR-0021 item 3) |
| `input/` | só `analyze-offline` | perfil de entrada em `.pb.gz` (formato gzip do pprof; `.pprof` fica ignorado pelo `.gitignore` da raiz), regravado por `make examples-record` |

Invariantes:

- **I1.** Nenhum arquivo do módulo raiz importa pacote de `examples/`, e nenhum exemplo importa pacote `internal/` do raiz. O Go proíbe essa importação entre módulos, e o teste de arquitetura confere.
- **I2.** `output/` e `output-fixed/` só mudam por `make examples-record`. O teste não exige igualdade de bytes (ADR-0020 item 4).
- **I3.** Todo exemplo de servidor tem autorizador (ADR-0011).
- **I4.** O código que o exemplo mostra no relatório (o defeito plantado) fica no pacote `main` do exemplo (ADR-0021 item 4). O caminho de módulo fora de `github.com/fsvxavier/gopherscope/` garante que esses quadros não caiam na autoexclusão de RFC-0003 §5 R7. Com `go run`, as funções aparecem como `main.<função>`. Dentro de `go test`, aparecem como `example.com/gopherscope-examples/<nome>.<função>`. Nos dois casos, o pacote está sob o módulo principal da `BuildInfo`, e a origem é `user` (RFC-0003 §5 R2). O teste confere pelo sufixo `.<função>` e pelo arquivo (§5 R4).
- **I5.** A regra 6 de PRJ-05 §3 (ADR-0017 item 11) não vale em `examples/`, que representa o código do usuário. A infraestrutura simulada usa só a biblioteca padrão (ADR-0021 item 5). As regras de dependência proibida (ADR-0018) continuam valendo.

## 4. Contratos

### 4.1 Ports (assinaturas Go)

Exemplos não exportam API. O contrato está na linha de comando:

```go
// Todo exemplo:
// -record dir   roda o cenário uma vez, grava os relatórios em dir e sai com 0 (R5)
// -lang  tag    idioma do texto humanizado: "en-US" (padrão) ou "pt-BR" (RFC-0015)
// Exemplos problem-* e de servidor (§10.1):
// -fixed        roda a versão corrigida do defeito (ADR-0021 item 3)
// Exemplos que sobem servidor (R3):
// -addr  string endereço de escuta; padrão "127.0.0.1:0"
// -token string se não vazio, exige "Authorization: Bearer <token>"; se vazio, só 127.0.0.1
```

Em exemplo de servidor, `-record` sobe o servidor em `127.0.0.1:0`, faz por HTTP o que o README mostra (cria a sessão, espera o fim, baixa os relatórios), grava, derruba o servidor e sai.

### 4.2 Rotas HTTP

Não se aplica. As rotas são as do handler (RFC-0009 §4.2), montadas pelo exemplo.

### 4.3 Eventos

Não se aplica.

## 5. Algoritmos e regras

- **R1 — Nome.** `<nome>` segue `^[a-z][a-z0-9]*(-[a-z0-9]+)*$` e diz o que o exemplo mostra:
  - framework: `gin`;
  - tema: `auth-prefix`;
  - sucesso: `healthy`;
  - problema: `problem-<código>`, com `.` e `_` do código trocados por `-` (ADR-0021 item 2).

  Nome fora do padrão, ou `problem-*` que não corresponde a um código de PRJ-04 §3, reprova `TestExampleLayout` (§9 T1).
- **R2 — README.** Seções, nesta ordem:
  1. `# <nome>`, com uma frase sobre o que mostra;
  2. `## What it shows`: o recurso e o ADR ou RFC que o rege. Nos `problem-*`, o sintoma, o trecho do defeito e o código de problema esperado; no `healthy`, por que nenhum problema deve aparecer;
  3. `## Run`: comandos em blocos `sh`;
  4. `## Expected output`: o que cada comando devolve, com ponteiro para o arquivo de `output/`. Nos `problem-*`, o problema (código, função, arquivo e linha) e o diff da correção, com ponteiro para `output-fixed/`;
  5. `## Regenerate`: `make examples-record EXAMPLE=<nome>`.

  Seção faltando reprova `TestReadmeSections` (§9 T2).
- **R3 — Interface de servidor.** Todo exemplo que sobe servidor:
  - aceita `-addr` e `-token` (§4.1);
  - imprime `listening on <host:porta>` como primeira linha da saída padrão, com a porta real quando `-addr` termina em `:0`;
  - monta o GopherScope em `/debug/gopherscope` (o `auth-prefix` mostra outro prefixo);
  - recusa com `403` o cliente que não seja `127.0.0.1` quando roda sem `-token`, e exige o cabeçalho quando roda com `-token` (ADR-0011);
  - encerra com `SIGINT` chamando `Scope.Close()`.
- **R4 — Invariantes do relatório.** `example_test.go` roda o cenário do exemplo dentro do teste: chama a mesma função que `main` chama, sem compilar outro binário. Confere:
  - (a) o JSON passa em `report.Decode` e `report.Validate` (DER-02);
  - (b) nos `problem-*`, o código esperado aparece com `location.function` terminando em `.<função plantada>` e `location.file` terminando em `main.go` (I4, ADR-0005). A raiz do módulo do exemplo é a própria pasta, e o arquivo do pacote `main` sai com o nome do arquivo. No modo `-fixed`, nenhum problema com esse código aponta para o `main.go` do exemplo (PRJ-08 §3);
  - (c) no `healthy`, `findings` está vazio (ADR-0021 item 1);
  - (d) o HTML, quando existir, não contém `http://` nem `https://` em `src`, `href` de folha de estilo ou `@import` (ADR-0009);
  - (e) o texto humanizado está no idioma pedido (RFC-0015).

  Janela de coleta: 2 s por cenário. O exemplo passa `WithThresholds` só quando o limiar padrão exige mais tempo do que a janela, por exemplo `min_cpu_total` do RFC-0004. A troca fica explicada no README, porque o limiar padrão continua sendo o do RFC (ADR-0013). O teste respeita `-race -timeout 30s` por módulo.
- **R5 — Regravação.** `make examples-record [EXAMPLE=<nome>]` roda, em cada exemplo, `go run . -record output/` e, nos `problem-*`, também `go run . -fixed -record output-fixed/`. Grava:
  - `report.json`;
  - `report.html`, a página de `render/html` em `en-US` renderizada do próprio JSON gravado (§10.1);
  - os formatos de exportação que existirem na versão (RFC-0011);
  - `commands.txt`, com a saída real de cada bloco `<!-- verify -->` (R6).

  Antes de gravar, o JSON tem estes campos normalizados para valores fixos:
  - `session.id` = `"example"`;
  - `session.started_at` e `session.finished_at` = `"2026-01-01T00:00:00Z"`;
  - `session.uptime_ns`, `session.steps[].duration_ns` e `session.steps[].bytes` = `0`;
  - `session.instance` = `"example"`;
  - `session.go_version`, `session.gomaxprocs` e `session.num_cpu` mantidos.

  Os números da evidência ficam os medidos, porque são a prova (RFC-0015 §5 R3). O diff de `output/` mostra mudanças de conteúdo e de medida, nunca de relógio. O `output/` regravado entra no commit da tarefa que mudou o formato.
- **R6 — Comandos verificáveis.** No README, a linha `<!-- verify expect="<regex RE2>" -->` imediatamente antes de um bloco `sh` marca o bloco como verificável. O teste:
  - compila o exemplo uma vez (`go build -o $TMP/<nome> .`);
  - troca `./<nome>` no bloco pelo binário;
  - roda o bloco com `sh -e` no diretório do exemplo;
  - casa a regex com a saída padrão e a de erro juntas.

  Nos exemplos de servidor, o teste sobe o servidor antes, com `-addr 127.0.0.1:0` e `-token` aleatório, e exporta `GS_ADDR` e `GS_TOKEN` para o bloco. Os blocos usam `$GS_ADDR` e `$GS_TOKEN`, nunca porta ou token fixos. Bloco que sai com código diferente de 0, ou cuja saída não casa, reprova (§9 T4).
- **R7 — Descoberta.** `make examples` percorre `examples/*/go.mod`, sem lista fixa. Em cada módulo roda:
  - `go build -o ../../bin/examples/<nome> .`;
  - `go vet ./...`;
  - `go test -race -timeout 30s ./...`.

  Para no primeiro erro, citando `<nome>`. O CI roda `make examples` em todo PR. A BE-F2-010 consome `bin/examples/<nome>`.
- **R8 — Sem dependência nova no raiz.** `go mod tidy` no raiz depois de `make examples` não muda `go.mod` nem `go.sum` (PRJ-05 §3). O teste de arquitetura reprova `replace` para `examples/` no raiz e não aplica a regra 6 a `examples/` (I5).

Não há limiar de detector neste RFC (ADR-0013 não se aplica).

## 6. Estados e erros

Não se aplica: exemplo não tem estado persistente.

- Erro de linha de comando sai com código 2 e mensagem em `stderr`.
- Erro de coleta ou de análise sai com código 1 e a mensagem do `error`.

## 7. Segurança

- Nenhum exemplo abre endpoint sem autorizador (R3, ADR-0011) nem escuta em `0.0.0.0` por padrão.
- O token de `-token` não aparece em `output/`, em log nem em `commands.txt`. O teste confere a ausência do valor usado (§9 T5).
- No `auth-prefix`, o handler confia em `X-Forwarded-Prefix` só quando a requisição vem do proxy do próprio exemplo, que escuta em outra porta. O handler direto não liga `WithTrustProxy` (RFC-0009 §5 R3).
- Nome de serviço, de cliente ou de host real não entra em exemplo nem em `output/` (`AGENTS.md` §3). O domínio `example.com` é reservado para exemplo.

## 8. Observabilidade

Não se aplica. O exemplo `otel` (F3) é regido por RFC-0014.

## 9. Plano de teste

- **T1 — Layout.** `tools/examples/layout_test.go` confere, para cada `examples/*/`:
  - o nome (R1);
  - os arquivos obrigatórios (§3), inclusive `output-fixed/` nos `problem-*`;
  - o caminho de módulo `example.com/gopherscope-examples/<nome>`;
  - o `replace` para a raiz;
  - a diretiva `go` igual à do raiz;
  - a existência de um `problem-*` para cada um dos 22 códigos de `report.Codes()`, a partir da BE-F5-012, sem exceção desde a BE-F5-013 (seção 10.1 de 2026-12-01).
- **T2 — README.** As seções de R2 existem e estão na ordem.
- **T3 — Invariantes.** O `example_test.go` de cada exemplo cobre R4 (a) a (e), no que se aplica a ele.
- **T4 — Comandos.** Os blocos `<!-- verify -->` rodam e casam com a regex (R6).
- **T5 — Token fora da saída.** Com `-token` aleatório, o valor não aparece na saída padrão nem em `output/`.
- **T6 — Sem dependência no raiz.** `go mod tidy && git diff --exit-code go.mod go.sum` no raiz, depois de `make examples` (R8).
- **T7 — Provas negativas.**
  - Apagar `README.md` de um exemplo faz T1 falhar.
  - Plantar o defeito também no modo `-fixed` de `problem-cpu-hot-path` faz T3 (b) falhar.
  - Plantar um laço quente no `healthy` faz T3 (c) falhar.
  - Mudar a regex de um `<!-- verify -->` para um texto que não sai faz T4 falhar.

## 10. Abertos

- Formato de exportação em `output/` na F3 (CSV, DOCX, PDF): cada tarefa de exportador da F3 regrava `output/` dos exemplos. Dono: owner, ao abrir a F3. Adiado para depois da v1.0.0 (decisão do owner, 2026-12-02; ver §10.1).
- Exemplo de `rt.sched_latency`: feito na BE-F5-013 (`examples/problem-rt-sched-latency`, seção 10.1 de 2026-12-01). A exceção de `schedExceptions` saiu; T1 cobre os 22 códigos.
- Exemplo de gorilla/mux (lacuna da BE-F2-006): fora desta linha de base. Dono: owner. Adiado para depois da v1.0.0 (decisão do owner, 2026-12-02; ver §10.1).

### 10.1 Revisões registradas

- **2026-12-01 — BE-F5-012: exemplos dos códigos de trace (parada medida e decisão do owner).** Fecha o furo da F3 (§10) para `conc.low_parallelism` e `rt.gc_latency`; `rt.sched_latency` fica pendente.
  - **(1) Parada em `rt.sched_latency`.** O local sai em `main.scenario` (a linha de `s.Run`, a espera da própria sessão) e não na carga: 8 de 8 execuções do defeito (5 com `-race`, 3 sem), em processos separados. O `-fixed` disparou o mesmo achado em 1 de 2 execuções. Evidência: `runnable_wait_p99` 1 s contra limiar de 10 ms, `p50` 1 µs, `attribution nearest`, `confidence low`. A causa está em `detector/rt/sched.go`, que usa o proxy de `TopWaits` (RFC-0008 §10.1, BE-F3-007). Pelo §5 R2 da RFC-0008, o local deve ser o quadro mais frequente das esperas prontas.
  - **(2) Decisão do owner (2026-12-01).** A correção sai na raiz, na BE-F5-013 (PR #96): `tracex` guarda as pilhas das esperas prontas, e o detector usa o quadro mais frequente. Enquanto isso, `rt.sched_latency` não tem `problem-*` e fica na lista `schedExceptions` de `tools/examples/layout_test.go`, que reprova quando a pasta aparece.
  - **(3) O que a BE-F5-012 entregou.** `problem-conc-low-parallelism` e `problem-rt-gc-latency`, com `-fixed`, `example_test.go`, README em três idiomas, `output/` e `output-fixed/`. Medidos em processos separados, `-race`, 10 execuções por modo: `conc.low_parallelism` 10 de 10 em `main.work main.go:60` (utilização 0,1387 contra 0,30; `wait_share` 0,8728 contra 0,50); `rt.gc_latency` 10 de 10 em `main.defect main.go:47` (`gc_time_share` 0,3105 contra 0,10; `gc_assist_share` 0,2717 contra 0,05). Os dois `-fixed` sem achado em 10 de 10.
  - **(4) Ajuste medido em `rt.gc_latency`.** Com `allocs` antes do trace na receita, o local ficou instável e nunca chegou ao laço: saiu na construção do conjunto vivo (`main.build main.go:32`) ou em `(process)` (revisão do PR #97: 1 de 3 e 2 de 3 execuções); com o trace antes, sai no laço (`main.defect main.go:47`). A receita usa `Kinds: {trace, allocs}`. Nenhum limiar foi alterado (ADR-0013).
  - **(5) `layout_test.go`.** `TestAllProblemCodes` passou a percorrer `report.Codes()` (22 códigos), com a exceção de `rt.sched_latency` descrita em (2).

- **2026-11-27 — correção fora da fila `fix/examples-traceable` (decisões do owner).** Quatro registros, sem mudar regra de R2 a R6 nem limiar (ADR-0013 intacto).
  - **(1) Rota com defeito nos exemplos de servidor.** Os oito exemplos de servidor (`chi`, `echo`, `echov4`, `fasthttp`, `fiber`, `fiberv2`, `gin`, `nethttp`) ganham uma rota de aplicação `GET /slug?name=` com um defeito plantado: `compileSlug` compila a expressão `regexp.MustCompile` em cada requisição (`cpu.regex_compile`, RFC-0004 §5 R3). Escolha única para todos: o detector é só de CPU, a receita `cpu-high` basta, o limiar `regex_share` (2%) é baixo e estável com a pilha HTTP em volta, e a função fica no pacote `main` do exemplo (I4). O `-fixed` compila a expressão uma vez, no pacote (`matchSlug`). A expressão do exemplo tem alternativas e repetição (`^[a-z][a-z0-9]*(?:-[a-z0-9]+){0,3}-(?:v[0-9]+|rc[0-9]+|beta|alpha)$`): a versão mais simples dava parcela de 2% a 6% em `echov4`, perto do limiar, e falhava às vezes; com a expressão atual a parcela medida fica entre 14% e 17% nos três exemplos medidos (`nethttp`, `echov4`, `fiberv2`, duas medições cada). A gravação roda quatro clientes que chamam a rota durante toda a janela de 2 s; o teste roda o mesmo caminho (`runSession`).
  - **(2) Aquecimento.** O processo de exemplo é gravado logo depois de subir, então o relatório sai com `subtype: "warmup"` e `confidence: "low"` (RFC-0003 §5 R11, RFC-0004 §5 R3). É o mesmo estado de `problem-cpu-regex-compile`, medido antes desta correção. O README explica isso no seu `## Read the report` e não esconde o subtipo. O `-fixed` não tem achado em `main.go` para nenhum código (teste `TestFixedClean`).
  - **(3) HTML de todos os exemplos.** `exampletest.Record` grava `report.json` e `report.html`; o HTML é `render/html.Render` com `Lang: "en-US"`, sem caminho-base, aplicado ao JSON normalizado e decodificado de novo. Os exemplos de servidor deixam de gravar a página HTTP: a página da rota tem `BasePath` e o `Instance` da máquina, e a gravação deixa de carregá-los. `tools/examples/output_test.go` falha se o `report.html` faltar ou não for a página do `report.json`, e se o nome da máquina (`os.Hostname()`) aparecer em qualquer arquivo de `output*/`.
  - **(4) `-fixed` nos servidores e regravação.** `output-fixed/` passa a existir também nos exemplos de servidor. `tools/examples/record.sh` roda `-fixed` em todo exemplo cuja `main.go` declare a flag `fixed`, em vez de só nos `problem-*`. A premissa "echo v5 não tem pprof de echo-contrib" do pedido não se confirmou (ver PRJ-06, nota de 2026-11-27): `github.com/labstack/echo-contrib/v5/pprof` existe, com `Register(e *echo.Echo, ...)`.
  - **(5) Nota de pprof nativo.** Cada README de servidor ganha a seção `## Next to the pprof middleware` (o `fiber` já tinha): o middleware nativo do framework, conferido na fonte (`net/http/pprof`; `chi/v5/middleware.Profiler()`; `gin-contrib/pprof` v1.5.8 `Register(r gin.IRouter, ...)`; `echo-contrib/pprof` v0.50.1 `Register(e *echo.Echo, ...)`; `echo-contrib/v5/pprof` v5.0.1 `Register(e *echo.Echo, ...)`; `fiber/v2/middleware/pprof` `New(...)`; `fasthttp/pprofhandler` `PprofHandler(ctx)`). A nota diz que os perfis brutos ficam em `/debug/pprof`, que o GopherScope lê o perfil dentro do processo e entrega a análise, e que os dois convivem. Nenhum módulo de pprof entra em `go.mod`. A tabela de PRJ-06 §5 ganha `echo v5` e `fiber v2`, com nota datada.
  - **Regravação final:** feita depois do merge de `origin/develop` com o PR #58 (lista de limiares de 47 entradas em todos os `report.json`). `make examples` passa em todos os exemplos; `examples/auth-prefix` passa a gravar o HTML por `exampletest.Record` (revisão do PR #59, rodada 1).

- **2026-11-27 — `examples/healthy`: a espera é por `time.Sleep`, não por `select` com ticker (B3 do PR #53, decisão do owner).** O programa saudável ficava parado num `select` de ticker de 1 ms durante toda a janela de 2 s; a goroutine entrava no perfil de bloqueio de canal e `conc.channel_block` disparava em `main.serve` (`main.go:37`), com wait_ratio pouco acima de 1. A correção troca o `select` por `for ctx.Err() == nil { request; time.Sleep(time.Millisecond) }`: o serviço, a carga e o detector ficam iguais, e o exemplo continua sem achado. Fonte: `runtime/time.go` (`timeSleep`) não chama `blockevent`; os eventos de bloqueio vêm de `chan.go`, `sema.go` e `select.go` (Go 1.27.4). **Medição** (binário de teste, `-test.count=1`, execuções seriais): antes, 19 de 20 passaram e 1 falhou com `conc.channel_block main.serve main.go:37`; depois, 20 de 20 sem `-race` e 20 de 20 com `-race`. Os limiares e o detector não mudam (RFC-0006 §5 R5, ADR-0013). `output/` regravado com `make examples-record EXAMPLE=healthy`, sem caminho de máquina. O `report.json` novo traz também o campo `origin` em `top_flat` e `top_cum`, que o registro anterior não tinha: a mudança é do código já mergeado, não desta correção, e as amostras mudam com o tempo de execução.

- **2026-11-26 — ADR-0021 e revisão do PR #7.** Este RFC já incorpora as revisões abaixo, porque elas foram feitas antes de qualquer tarefa consumi-lo:
  - exemplos `healthy` e `problem-*` com `output-fixed/`, no lugar de `defect-*`;
  - caminho de módulo `example.com/gopherscope-examples/<nome>` (I4; achado A1: dentro de `go test` as funções do `main` levam o caminho do módulo e cairiam na autoexclusão);
  - asserção por sufixo e arquivo (R4 b);
  - janela de 2 s, com `WithThresholds` explicado no README (M1);
  - campos normalizados listados (R5, M2);
  - formato e execução dos blocos verificáveis (R6, M3);
  - `-record` também nos exemplos de servidor (§4.1, M4);
  - proxy do `auth-prefix` em outra porta (§7, M5);
  - lugar único do teste de layout (T1, B2);
  - regra 6 fora de `examples/` (I5).
- **2026-11-27 — revisão do PR #37 (BE-F1-017, rodada 2).** (1) R4 b: o `location.file` do pacote `main` sai como o nome do arquivo (`main.go`), porque `analysis/path.go` dá só o nome do arquivo ao pacote `main` sem `Options.MainPackage`; a raiz do módulo do exemplo é a própria pasta. A exigência passa a ser o arquivo terminando em `main.go`. (2) Bloco verificável com `reject="<regex>"`: além de `expect`, o bloco `<!-- verify expect="..." reject="..." -->` falha quando a saída casa com `reject`. Os blocos `-fixed` de exemplos com o código do defeito usam `reject` com o código, e `expect="(?s).*"` (o `(?s).*` sozinho não prova nada). Os blocos `-fixed` que saem vazios usam `expect="^$"`. (3) O `-fixed` não mostra achado de severidade `critical` nem `high`; achados `medium` e `low` podem ficar, citados no README do exemplo. (4) `exampletest` importa `testing` de propósito: o pacote é um auxiliar de exemplos, que roda dentro de `go test` dos módulos de exemplo; por isso `tools/**` (fora do gate de cobertura de `tools/coverage/thresholds.yaml`) não é a medida do pacote.
- **2026-11-27 — BE-F1-018 (exemplos de concorrência e I/O), decisões do owner e divergências.**
  1. **R4 b não se aplica a achado de processo.** Um achado sem localização (`location.function` e `location.file` vazios, impresso como `(process)` por `exampletest.Where`) não tem arquivo para terminar em `main.go`. A checagem passa a ser `exampletest.CountCode` para o código, como em `problem-cpu-gc-pressure`. O precedente é RFC-0004 §10.1 (BE-F1-007, item b) e RFC-0004 §5 R4. Aplica-se a `conc.thread_creation`, cujo perfil `threadcreate` traz as pilhas zeradas (`0x0`): a biblioteca devolve o achado sem função e sem arquivo.
  2. **Driver de `database/sql` em `pkg/sqltest`.** O ADR-0021 item 5 e o Passo 4 do roteiro de BE-F1-018 mandam o driver escrito no próprio exemplo. Os exemplos de I/O usam o wrapper `pkg/sqltest` (`DB` como alias de `*sql.DB`), como manda ADR-0017 §11, o archtest r6 e RFC-0007 §10.1 (BE-F1-014). A divergência é do ADR-0021, que está aceito e não foi alterado: cabe ao owner decidir a revisão.
  3. **Fração do perfil de mutex ligada pela aplicação.** A janela de contenção liga a fração de `mutex` depois que os contendedores já estão rodando (`collector/contention.go:84-90`, `110-113`). Medido: com a fração ligada antes dos workers, a janela grava as esperas nos dois sistemas de arquivos (10 de 10 em `/mnt/e`); com a ligação depois, quase nenhuma. O exemplo liga a fração antes dos workers, e a biblioteca mantém a fração da aplicação (ADR-0006 §3). A causa dentro da biblioteca fica como lacuna para o owner.
  4. **Checagem do `-fixed` por arquivo.** No exemplo `problem-conc-deadlock`, o binário de teste tem a goroutine `main.main` bloqueada em canal, que a regra conta como a única goroutine da aplicação; o achado aparece em `_testmain.go` e não no binário principal. A checagem do `-fixed` no teste confere os achados de `main.go` apenas, e o relatório `output-fixed/` (do programa) não tem achado.
  5. **Deadlock do exemplo não libera as goroutines (desvio do Foco, rodada 2 da revisão da PR #43, B1).** O Foco pedia que o cenário liberasse as goroutines presas ao fim da coleta. O exemplo não as libera: um `Unlock` de fora do par deixa os `Unlock` do próprio par desbalanceados, e `Unlock` desbalanceado é erro fatal (`sync: unlock of unlocked mutex`, `internal/sync/mutex.go:204`, Go 1.27.4). As goroutines ficam presas até o fim do processo, o que o exemplo aceita. Para o teste não depender da ordem (`-count`, `-shuffle`), o defeito roda num processo filho (`TestDefectChild`, o próprio binário de teste), e o `-fixed` roda no processo do teste. O README de `problem-conc-deadlock` corrige a justificativa de liberação.
  6. **`examples/library` lança um spinner por núcleo (rodada 1 da revisão da PR #43, M2).** Com um spinner só, sob carga do host a soma das amostras de `spin` ficava abaixo de `busy_core_fraction` (0,9, RFC-0004 §5 R6) e o achado saía como `cpu.hot_path` em vez de `cpu.busy_loop` (1 de 5 rodadas isoladas). Com um por núcleo, a soma passa do limiar (o valor pode exceder 1). É ajuste do exemplo, não decisão da biblioteca: limiar e regra do RFC-0004 não mudam, e a sensibilidade de R6 à carga do host fica sem tarefa própria.
- **2026-11-27 (ADR-0023):** I5 passa a valer com a revisão do ADR-0023: exemplo que precisa de banco simulado usa o wrapper `pkg/sqltest`, não driver escrito no exemplo; serviço externo segue com `net/http/httptest`.
- **2026-11-27 (ADR-0024).** (1) R2 ganha duas seções de README, depois de `## What it shows`: `## Integrate in 3 steps`, obrigatória nos exemplos de integração (frameworks, `library`, `worker`, `grpc`), e `## Read the report`, obrigatória em todos, que explica título, local, evidência e correção de um problema real da saída gravada; `TestReadmeSections` (T2) passa a exigi-las. (2) Exemplo que sobe servidor mostra no README a coleta completa pela API (`POST /sessions`, acompanhar a sessão, abrir o relatório) em blocos verificados. (3) Exemplos novos: `fiberv2` (BE-F2-009), `worker` e `grpc` (BE-F2-012). `worker` e `grpc` abrem porta de diagnóstico com o handler (R3 vale nela); `worker` também grava `report.json` e loga uma linha por problema com `log/slog`. O módulo gRPC só no `go.mod` do exemplo `grpc`.
- **2026-11-27 (correção fora da fila, `fix/examples-gosum-memleak`).** Dois ajustes em `problem-mem-leak`, sem mudar regra nem limiar (RFC-0005 e ADR-0013 intactos). (a) A sessão liga `ForceGC` no `collector.Recipe`, como o recipe padrão da biblioteca (`collector/recipe.go`): sem ele, o perfil de heap reflete só o último GC, e o trabalho do defeito do teste anterior no mesmo processo aparecia como crescimento de `main.go` na janela de `TestFixedClean` (medido antes da correção: 7 de 20 execuções do pacote, todas com `mem.leak` na linha 34 de `defect` e nenhuma na linha 45). (b) `scenario` espera o worker terminar antes de retornar, e o estado de `bounded` é preenchido com as quatro chaves na inicialização: sem (a) e (b), o `-count=N` tinha escritas concorrentes no mesmo mapa (data race, 6 de 6 rodadas de `-count=10`), e as quatro primeiras inserções (1 MiB, igual ao limiar) caíam dentro da janela (`mem.leak` na linha 45, `corrected`, 4 de 12 no pacote depois de (a) e (b), antes do preenchimento na inicialização). Prova: `-count=20` verde, pacote inteiro sem falha em 40 execuções (plain e `-shuffle`), e `TestProblemFound` continua achando `mem.leak` em `defect`.
- **2026-11-27 (BE-F2-011, rodada 1 da revisão da PR #54).** Três registros sobre o `auth-prefix`, sem mudar regra de R3 nem de §7. (1) **`Location` sem `WithTrustProxy`.** §7 trata o `X-Forwarded-Prefix` como confiável só atrás do proxy do exemplo. O comportamento medido sem a opção: o cabeçalho é ignorado e o `Location` do `POST /sessions` sai relativo (`sessions/<id>/report`), que resolve a partir da página enviada pelo proxy; ele só deixa de nomear `/svc/gs`. Não quebra o link, e o README do exemplo descreve isso. (2) **Código do `403`.** O texto da tarefa fala em `403 forbidden`; o código de erro do `httpapi` é `unauthorized` (RFC-0009 §6; `httpapi/auth.go`). Vale o código do RFC-0009, e o README e o teste do exemplo usam `unauthorized`. (3) **Pendência de R6.** `exampletest.RunReadme` ainda não exporta `GS_ADDR` e `GS_TOKEN` para os blocos (R6, segundo parágrafo); os blocos do `auth-prefix` sobem o próprio servidor com `-token` aleatório, como o `nethttp`. Segue como pendência conhecida desde a BE-F2-006. Reforço do exemplo, fora de R3: `serve` recusa `-addr` que não seja loopback sem `-token`.

- **2026-11-27 — correção do `auth-prefix` após o achado M1 da revisão do PR #54 (corrige o item (1) da entrada BE-F2-011, rodada 1, acima).** (1) O exemplo volta a montar com `s.HandlerAt("/internal/gs")`, sem `http.StripPrefix`, e o `README` perde o parágrafo do contorno. (2) O item (1) acima afirmava que, sem `WithTrustProxy`, o `Location` sai relativo e não quebra o link. Isso deixa de valer: com `HandlerAt` a montagem é o prefixo padrão, então o `Location` sai como `/internal/gs/sessions/<id>`, que o proxy não publica e responde 404 pelo proxy. Com `WithTrustProxy`, o `Location` segue sob `/svc/gs/` e responde 200. O teste `TestWithoutTrustProxy` confere os dois casos. (3) Os itens (2) e (3) da entrada acima não mudam. (4) `output/` foi regravado por `make examples-record EXAMPLE=auth-prefix`: a porta, o id da sessão e os frames de runtime do perfil mudam a cada execução; os achados não mudam (o exemplo não planta problema), e não há caminho de `/home` nem de `/mnt`.
- **2026-11-29 (ADR-0026, vigente desde o aceite do ADR-0026 em 2026-11-29).** `examples/dashboards` é exemplo de configuração, não módulo Go: não tem `go.mod`, `main.go`, `example_test.go` nem `output/`, e por isso fica fora de §3 (conteúdo obrigatório), I4 e R5. O README dele não segue as seções de R2: segue as de RFC-0017 §5 R4 e §7, nos três idiomas. O gate de R7 (`make examples`) não o descobre, porque só olha pastas com `go.mod`, e quem prova a pasta é o teste estático `tools/dashboards` e o teste ao vivo de RFC-0017 §9. Os demais exemplos não mudam.
- **2026-12-01 — BE-F5-013: exemplo `problem-rt-sched-latency` e fim da exceção de `rt.sched_latency`.** Criado `examples/problem-rt-sched-latency` (go.mod, go.sum, main.go, example_test.go, README em três idiomas, `output/` e `output-fixed/` por `-record`), na forma de §3. O defeito são 64 goroutines de CPU em GOMAXPROCS 2 (cobaia `oversub`); a correção usa GOMAXPROCS-1 trabalhadores (ramo A da BE-F5-013, RFC-0008 §10.1, 2026-12-01). O local do defeito é `main.churn`, linha 36. `tools/examples/layout_test.go`: a lista `schedExceptions` sai, e T1 passa a exigir os 22 códigos sem exceção. Passam: `TestAllProblemCodes`, `TestProblemFound`, `TestFixedClean` e `TestReadmeCommands` do exemplo. Medição com a máquina livre (10 de 10 para o par de testes e para `TestLiveOversub`) e em contêiner com CPU limitada (RFC-0008 §10.1, 2026-12-01).
- **2026-12-02 — BE-F5-011: itens abertos ficam para depois da v1.0.0 (decisão do owner).** Na conferência de publicação da v1.0.0 (BE-F5-011, Passo 4, item 7), o owner decidiu manter abertos, com ele como dono, os itens de §10 que ainda não tinham decisão: formato de exportação em `output/` dos exemplos (CSV, DOCX, PDF); exemplo de gorilla/mux (lacuna da BE-F2-006). Nenhum deles muda a API congelada na BE-F4-008 nem o esquema do relatório; cada um vira tarefa só por decisão do owner.
