# ADR-0022 — Testes ao vivo que precisam de servidor externo rodam em Docker com testcontainers-go, num módulo satélite `tests/live`

- **Status:** ✅ Aceito (owner, 2026-11-26)
- **Data:** 2026-11-26
- **Decisores:** Owner (Fabricio) · Tech Lead (agente de análise)
- **Origem:** decisão do owner em 2026-11-26, em três pontos: escopo (só servidor externo real), módulo satélite próprio e os testes em processo continuam, com alvo `make live` e job de CI com Docker. Os detalhes de implementação da seção Decisão (itens 4 a 9) são a proposta do agente de análise, conferida na fonte em 2026-11-26 (seção Versões conferidas).
- **Referências:** ADR-0002 · ADR-0006 · ADR-0012 · ADR-0015 · ADR-0017 (itens 5, 9, 10 e 11) · ADR-0020 · RFC-0007 (§3, §9 e §10.1) · PRJ-04 §3.4 · PRJ-05 §3 · PRJ-08 §2 e §3 · BE-F1-014 · BE-F1-019 · `AGENTS.md` §2, §3, §6 · documentação oficial do testcontainers-go, https://golang.testcontainers.org/ (consultada em 2026-11-26)
- **Nota de revisão (2026-11-29, ADR-0026, vigente desde o aceite do ADR-0026 em 2026-11-29):** o item 1 ganha a stack de observabilidade de `examples/dashboards/compose.yaml` no escopo do container, e o item 6 ganha `github.com/testcontainers/testcontainers-go/modules/compose` na mesma versão do `testcontainers-go` (teste em `tests/live/dashboards`, RFC-0017 §9). Os demais itens não mudam.

## Contexto

Os detectores de I/O de RFC-0007 leem goroutines paradas: pool de conexões esgotado (`database/sql.(*DB).conn`, `net/http.(*Transport).getConn`), chamada externa lenta (`internal/poll.runtime_pollWait` sob `net/http.(*persistConn).roundTrip`) e N+1 de consultas. Os testes em processo da BE-F1-014 provam a lógica com `httptest` e com um driver falso em memória (`pkg/sqltest`). Eles não provam que um pool real de `database/sql` com um driver real de Postgres, ou um `http.Transport` contra um servidor que de fato demora, produz os quadros que o detector procura. O owner pediu esse teste contra servidor real.

Restrições que a solução tem de respeitar:

- o módulo raiz importa só a biblioteca padrão, `github.com/google/pprof/profile` e `golang.org/x/exp/trace` (PRJ-05 §3, regra 1);
- driver, cliente ou SDK de infraestrutura só entra por wrapper em `pkg/` (ADR-0017 §11; PRJ-05 §3, regra 6);
- cada `go test` roda com `-race -timeout 30s`, e a subida de um container conta nesse tempo (`AGENTS.md` §2);
- as cobaias de CPU, memória e concorrência medem o próprio processo (ADR-0006), e não podem sair dele.

**Escopo.** Só entram os testes que dependem de servidor externo: banco SQL (cobaias `sqlpool` e `nplus`, de BE-F1-014) e servidor HTTP lento (cobaias `slowhttp` e `httppool`, de BE-F1-014). As demais cobaias ficam em processo.

## Decisão

1. **Escopo do container.** Testes ao vivo que precisam de servidor externo real rodam contra um container Docker. Isso vale só para banco SQL (`sqlpool`, `nplus`) e servidor HTTP lento (`slowhttp`, `httppool`). Cobaias de CPU, memória, concorrência e as demais continuam em processo e não sobem container.
2. **Módulo satélite `tests/live`.** A dependência de container fica num módulo Go próprio, `github.com/fsvxavier/gopherscope/tests/live`, com `go.mod` próprio e `replace github.com/fsvxavier/gopherscope => ../../`, do mesmo modo que os adaptadores (ADR-0002, ADR-0017). O módulo raiz continua só com a biblioteca padrão e as duas dependências de PRJ-05 §3. O `go test ./...` da raiz não entra em `tests/live`, porque é um módulo aninhado.
3. **Driver de banco só no satélite, atrás de wrapper.** O driver é `github.com/jackc/pgx/v5/stdlib`, usado por `database/sql` (o driver se registra com o nome `pgx`). Ele é importado só por um wrapper em `tests/live/pkg/pgdb/`, que abre a conexão e devolve o tipo `DB = sql.DB`, no mesmo padrão de `pkg/sqltest` (PR #29). As cobaias recebem essa conexão por parâmetro e não importam `database/sql` nem `pgx`. O `database/sql` fica em uso real, para que os quadros dele apareçam no perfil como numa aplicação (ADR-0017 §11).
4. **Banco.** A imagem é a oficial `postgres:18.7-alpine`, com tag fixa. 18.7 é o patch mais recente da linha 18 no Docker Hub em 2026-11-26. A `19.0-alpine` existe, mas tem três dias de publicação nessa data e não é adotada agora (gatilho (c)).
5. **HTTP lento sem terceiro.** O servidor HTTP lento é um programa Go mínimo do próprio repositório, em `tests/live/slowsrv/`, construído por um Dockerfile de dois estágios: `golang:1.27.4-alpine` para compilar e `alpine:3.24` para rodar. As duas são imagens oficiais, com tags fixas. O atraso é um parâmetro da requisição (`?delay=<duração Go>`), com teto máximo definido na tarefa, para que um teste não trave por engano. Com `-timeout 30s`, a imagem é construída antes do teste: `make live` faz o pull e o build das imagens antes do `go test` (item 7).
6. **Versões da biblioteca.** `github.com/testcontainers/testcontainers-go` e `github.com/testcontainers/testcontainers-go/modules/postgres`, ambos na `v0.45.0`, que é a última versão estável listada pelo proxy de módulos em 2026-11-26. A diretiva `go` dos dois é `1.26.0`, compatível com o mínimo do ADR-0012. A API usada é a que a documentação oficial mostra: `testcontainers.Run` (o `GenericContainer` e o `RunContainer` estão marcados como antigos), `postgres.Run` com `WithDatabase`, `WithUsername`, `WithPassword` e `BasicWaitStrategies`, `ConnectionString` e `testcontainers.CleanupContainer`. Toda chamada é conferida com `go doc` na versão fixada antes do uso (`AGENTS.md` §3).
7. **Tempo dentro de `-timeout 30s`.** O alarme de `-timeout` começa em `m.Run`, depois do `TestMain`. Por isso a subida do container no `TestMain` não conta no alarme: o revisor mediu com um `TestMain` que dorme 3 s sob `-timeout 2s`, e o pacote passou em 3,5 s. O que conta são as janelas de coleta dos testes: no plano, 8 testes com coleta de cerca de 2 s cada, o que dá uma estimativa de ~18 s por pacote, com margem pequena. Por isso o container continua subido uma vez por pacote, em `TestMain`, e os testes usam o mesmo container com bases ou tabelas próprias. Além disso, `make live` faz `docker pull` das imagens fixadas (`postgres:18.7-alpine`, `golang:1.27.4-alpine`, `alpine:3.24` e `testcontainers/ryuk:0.14.0`) e a construção da imagem do servidor HTTP antes do `go test`, para que esses passos também fiquem fora das janelas. O aceite da BE-F1-019 mede o tempo das janelas de coleta, não o total do pacote. Se a soma passar de 30 s, a tarefa registra o caso e não aumenta o timeout.
8. **Sem Docker, o teste é pulado com motivo.** A falta de Docker aparece como falha ao subir o container no `TestMain`; não existe checagem separada. O `TestMain` guarda o erro da subida e chama uma função pura, `decide(startErr error, required bool) (skip bool, msg string)`, em `tests/live/pkg/ctr`. Com `startErr` nulo, nada muda. Com `startErr` e `required=false`, cada teste ao vivo chama `t.Skip` com a mensagem `Docker indisponível: <erro>`, e `make live` imprime o aviso com a lista de pulados. Com `required=true` (variável `LIVE_REQUIRED=1`, definida pelo job de CI com Docker), o `TestMain` imprime a mensagem e sai com `os.Exit(1)`. Nenhum teste ao vivo passa sem rodar sem dizer que não rodou. Não se usa `testcontainers.SkipIfProviderIsNotHealthy`: a conferência do revisor sobre a v0.45.0 (`testing.go:25-43`) mostra que ela chama `t.Skipf` com texto fixo em inglês, não honra `LIVE_REQUIRED` e só serve dentro de um teste, não no `TestMain`. A função `decide` tem teste unitário de tabela (erro nulo; erro com `required` falso; erro com `required` verdadeiro).
9. **Testes em processo continuam.** Os testes existentes não mudam: `httptest`, o driver falso `pkg/sqltest` e `make integration` (tag `integration`). `make live` é um alvo novo, com a tag `live`, que roda só os testes de container. O job de CI com Docker roda `make live`. O CI remoto está sendo ignorado pelo owner agora, mas o workflow é atualizado na BE-F1-019.
10. **Cobaias recebem a conexão e a URL por parâmetro.** Cada cobaia de banco (`sqlpool`, `nplus`) exporta `RunDB(ctx context.Context, db *sqltest.DB, q Queries)` e `FixedDB(ctx context.Context, db *sqltest.DB, q Queries)`, com a mesma assinatura. O tipo `Queries` fica na própria cobaia e tem um campo por consulta: `sqlpool` tem `Hold` (a consulta que segura a conexão) e `nplus` tem `ByID` (a consulta por item) e `All` (a consulta única da versão corrigida). As cobaias HTTP (`slowhttp`, `httppool`) exportam `RunURL(ctx context.Context, url string)` e `FixedURL(ctx context.Context, url string)`. Os registros `Run` e `Fixed` feitos em `init` continuam e chamam essas funções com os valores em processo. A cobaia aceita só `*sqltest.DB`: o módulo raiz não importa `tests/live/pkg/pgdb`, e o `pgdb.DB` do satélite é o mesmo `sql.DB` pelo alias, então o satélite passa a própria conexão sem conversão. Nenhuma cobaia importa `database/sql` nem `pgx`. A assinatura muda na BE-F1-019. Se a mudança mover a linha marcada `// gopherscope:expect`, o perfil gravado é regravado com `make record` (`AGENTS.md` §6).
11. **Importação de `internal`.** O satélite importa `github.com/fsvxavier/gopherscope/internal/testprog/...`. Isso é permitido porque o caminho do satélite está dentro da árvore do pai de `internal` (`go help importpath`: código dentro ou abaixo do pai do diretório `internal` pode importá-lo). Conferido em 2026-11-26 com um módulo temporário: um pacote em `github.com/fsvxavier/gopherscope/tests/live` compilou o import, e um módulo `example.com/other` recebeu `use of internal package ... not allowed`.
12. **Regras de arquitetura.** O satélite fica fora das regras r1 e r2, que valem só para o módulo raiz (`internal/archtest/archtest_test.go:191`). As regras r3, r4, r5 e r6 valem em todo módulo sob a raiz, inclusive o satélite. Isso corrige o texto do pedido, que citava r1 e r5: r5 também vale no satélite, mas o satélite não usa biblioteca decimal banida, então nada muda. A regra r6 faz com que `github.com/jackc/pgx` só seja importado de `pkg/` dentro do satélite.
13. **Consultas e esquema ao vivo.** As cobaias não fixam o SQL: ele chega por `Queries`. Ao vivo, `sqlpool` usa `SELECT pg_sleep(5)` como `Hold`, com `SetMaxOpenConns(1)`: a duração de 5 s é o mesmo atraso (`latency`) que o driver falso simula em `internal/testprog/sqlpool/main.go` no PR #29, de modo que a consulta segura a conexão. `nplus` usa `SELECT name FROM items WHERE id = $1` como `ByID` (placeholder do Postgres, não `?`). O `TestMain` do satélite cria o esquema uma vez, na mesma subida do container: `CREATE TABLE items (id int primary key, name text)` e `INSERT` de 50 linhas, igual ao `items = 50` do driver falso. Em processo continuam as consultas atuais do `sqltest`.
14. **Relação com ADR-0017.** ADR-0017 itens 5 e 10 já preveem a forma. O item 5 põe os satélites em módulos próprios, e o satélite `tests/live` é mais um deles, como `adapters/` e `exporters/pdf`. O item 10 põe as cobaias em `internal/testprog`. O ADR-0022 completa os dois sem editá-los: diz que o satélite fica dentro da árvore do pai de `internal` e por isso pode importar `internal/testprog` (item 11), e acrescenta `tests/live` à lista de satélites. ADR-0017 segue aceito e inalterado.

## Estrutura de pastas

A árvore mostra os itens 2, 3 e 5. Os nomes internos ficam para a tarefa.

```
gopherscope/
├── go.mod                          # módulo raiz: só biblioteca padrão e as duas dependências (item 2)
├── internal/testprog/              # cobaias, recebem a conexão (alias `DB`) e a URL por parâmetro (itens 9 e 10)
└── tests/live/                     # módulo satélite com go.mod próprio (item 2)
    ├── go.mod                      # replace para ../../
    ├── pkg/                        # wrappers: driver pgx e harness de container (item 3)
    ├── slowsrv/                    # servidor HTTP lento e Dockerfile de dois estágios (item 5)
    └── *_live_test.go              # testes com build tag live (itens 4 a 8)
```

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Todos os testes em container | Exige Docker para todo `make test` e `make integration`, e tira do ciclo rápido as cobaias de CPU, memória e concorrência. Essas medem o próprio processo (ADR-0006) e não precisam de servidor. |
| Dependência de container e driver no módulo raiz | Viola PRJ-05 §3, regras 1 e 6, e ADR-0017 §11. Todo usuário da biblioteca passaria a trazer testcontainers e pgx no `go.mod`. |
| Container substitui os testes em processo | Os testes em processo rodam sem Docker, dão retorno em segundos e cobrem a lógica por perfil sintético e driver falso (PRJ-08 §3, camada 1). O container prova a integração, e não substitui a lógica. |
| Servidor externo fixo, por `docker compose` ou pelo host | O resultado depende do estado da máquina e não é reproduzível em CI. A imagem fixada e o container efêmero são reprodutíveis. |
| Servidor HTTP lento de imagem de terceiro | Sem imagem de terceiro além das oficiais (owner, 2026-11-26). Um servidor de 30 linhas em Go, construído do próprio repositório, cobre o caso. |

## Consequências

- **Positivas:**
  - T1 a T4 de RFC-0007 §9 passam a rodar contra servidor real, e a prova de que o quadro aparece no perfil deixa de depender de driver falso;
  - o módulo raiz e os usuários da biblioteca não ganham dependência;
  - a versão da imagem e da biblioteca fica fixa e citável.
- **Negativas / custos:**
  - `make live` exige Docker e fica mais lento que `make test`;
  - o número de módulos cresce em um (o satélite), e o job de CI com Docker é mais um a manter;
  - as cobaias de I/O mudam de assinatura (DSN e URL por parâmetro), e a mudança de linha exige regravar perfis.
- **Neutras:** nenhuma regra de detector de RFC-0007 §5 muda; o limite de cobertura de 98% continua valendo só para o módulo raiz (PRJ-08 §2), e `tests/live` não entra nele.
- **Resolvido: `database/sql` continua na regra r6.** A lista `vendorPrefixes` (`internal/archtest/archtest_test.go:153`) segue com `database/sql`, e a regra vale para todo pacote fora de `pkg/`. A BE-F1-014 (PR #29, feat/BE-F1-014) aplica a opção (b): o driver de teste fica em `pkg/sqltest`, que exporta `DB = sql.DB` e é o único pacote que importa `database/sql/driver`; as cobaias `sqlpool` e `nplus` usam `*sqltest.DB` e não importam `database/sql`. O wrapper do driver real do satélite, `tests/live/pkg/pgdb`, segue o mesmo padrão: abre a conexão com pgx pelo `database/sql` e devolve o alias `DB`, e as cobaias não importam `database/sql` nem `pgx`. Essa decisão é do orquestrador e prevalece sobre o Plano (ADR-0017 §11). Não há furo aberto nesta matéria.
- **Impacto em outros documentos:**
  - BE-F1-019 (nova, fim da F1, Plano), que depende de BE-F1-014 na prática;
  - BE-F1-014 (PR #29, mesclado em 2026-11-26): driver de teste em `pkg/sqltest` com alias `DB`, e cobaias `sqlpool` e `nplus` com `*sqltest.DB`; a BE-F1-019 acrescenta o parâmetro de URL em `slowhttp` e `httppool`;
  - RFC-0007 §10.1 (revisão de 2026-11-26 que aponta o caminho dos testes ao vivo);
  - PRJ-05 §3 (árvore com `tests/live/`) e PRJ-08 §2 (gate `make live`);
  - `Makefile` (alvo `live`), `.github/workflows/ci.yml` (job com Docker) e `AGENTS.md` §3 (nota sobre o driver no satélite);
  - `Arch/ADR/README.md` §3, que dizia "não há banco nem serviço a subir" para a migração; o texto passa a distinguir a biblioteca, que não tem banco, dos testes ao vivo, que sobem container.

## Versões conferidas

Conferência feita em 2026-11-26, neste ambiente (WSL2, Docker server 29.9.3, Go local `go1.27.4`).

| Item | Comando | Saída relevante |
|---|---|---|
| testcontainers-go | `go list -m -versions github.com/testcontainers/testcontainers-go` (módulo temporário) | última listada: `v0.45.0` |
| módulo postgres | `go list -m -versions github.com/testcontainers/testcontainers-go/modules/postgres` | última listada: `v0.45.0` |
| pgx | `go list -m -versions github.com/jackc/pgx/v5` | última listada: `v5.13.0` |
| datas e diretiva `go` | `go list -m -json <módulo>@<versão>` | testcontainers-go e postgres `v0.45.0`: `Time 2026-11-05`, `GoVersion 1.26.0`; pgx `v5.13.0`: `Time 2026-11-11`, `GoVersion 1.25.0` |
| API do módulo postgres | `go doc github.com/testcontainers/testcontainers-go/modules/postgres` | `func Run(ctx, img string, opts ...testcontainers.ContainerCustomizer) (*PostgresContainer, error)`; `WithDatabase`, `WithUsername`, `WithPassword`, `BasicWaitStrategies`, `ConnectionString` |
| API do núcleo | `go doc github.com/testcontainers/testcontainers-go.CleanupContainer` e `.TerminateContainer` | `func CleanupContainer(tb testing.TB, ctr Container, options ...TerminateOption)`; `func TerminateContainer(container Container, options ...TerminateOption) error` |
| skip sem Docker | `go doc github.com/testcontainers/testcontainers-go.SkipIfProviderIsNotHealthy` | `func SkipIfProviderIsNotHealthy(t *testing.T)`; não consta no site (`[não verificado no site]`) |
| driver pgx | `go doc github.com/jackc/pgx/v5/stdlib` | "Package stdlib is the compatibility layer from pgx to database/sql" |
| imagem Postgres | `docker manifest inspect postgres:18.7-alpine` | plataforma `linux/amd64` presente; `postgres:17.12-alpine` e `postgres:19.0-alpine` também presentes |
| imagem Postgres (data) | `curl -s https://hub.docker.com/v2/repositories/library/postgres/tags/18.7-alpine` | `last_updated 2026-11-21`; `19.0-alpine`: `2026-11-23` |
| imagens do servidor HTTP | `docker manifest inspect golang:1.27.4-alpine` e `alpine:3.24` | ambas com `linux/amd64` |
| Go local | `go version` | `go1.27.4 linux/amd64` |
| regra de `internal` | `go help importpath` e módulo temporário | import aceito dentro da árvore; recusado em `example.com/other` |
| imagem do Ryuk (coletor de recursos do testcontainers) | `internal/config/config.go:18` da v0.45.0: `const ReaperDefaultImage = "testcontainers/ryuk:0.14.0"`; `docker manifest inspect testcontainers/ryuk:0.14.0` retornou OK | a variável `TESTCONTAINERS_RYUK_DISABLED` aparece na documentação de https://golang.testcontainers.org/features/garbage_collector/ (consultada em 2026-11-26) |

**Documentação consultada (2026-11-26):**

- https://golang.testcontainers.org/ (página inicial, 200)
- https://golang.testcontainers.org/quickstart/ (ponto de partida pedido pelo owner: `testcontainers.Run` com `WithExposedPorts` e `WithWaitStrategy`, `CleanupContainer(t, c)`, `Endpoint(ctx, "")`)
- https://golang.testcontainers.org/modules/postgres/ (`postgres.Run`, `WithDatabase`, `WithUsername`, `WithPassword`, `BasicWaitStrategies`, `ConnectionString(ctx, "sslmode=disable")`, `WithSQLDriver("pgx")`, exemplo com `pgx/v5/stdlib`)
- https://golang.testcontainers.org/features/creating_container/ (`testcontainers.Run`, `wait.ForListeningPort`, `WithDockerfile` com `FromDockerfile`; `GenericContainer` marcado como antigo)
- https://golang.testcontainers.org/features/garbage_collector/ (Ryuk, o coletor que remove containers esquecidos)

O site não confirmou `SkipIfProviderIsNotHealthy`, e a página `features/wait/` respondeu 404 nesta consulta. A estratégia de espera usada na tarefa vem de `creating_container` e do `go doc` de `wait`.

**Não conferido nesta decisão:** a subida real de um container, e o tempo de `make live` (a conferência do revisor sobre o alarme de `-timeout` usou um experimento de `TestMain`, não o plano completo). Também não se sabe se R3 (`io.n_plus_one`) dispara contra Postgres real: com `nplus` ao vivo, a CPU que `database/sql` e pgx gastam pode ficar abaixo de `nplus_min_share` (10%). Se isso acontecer, a BE-F1-019 para e pergunta ao owner. Não se muda o limiar sem decisão, e a mudança, se houver, vai para RFC-0007 §10.1. A conferência acima é de versão, imagem, API e regra de importação. A primeira execução de `make live` é a prova de que o tempo cabe em 30 s, e ela cabe na BE-F1-019.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta. O satélite é removível sem tocar a biblioteca, e os testes em processo continuam sendo a referência da lógica.
- **Gatilhos:**
  - (a) `make live` passa de 10 minutos no job de CI com Docker por três execuções seguidas: avaliar cache de imagens ou divisão do job;
  - (b) um servidor externo novo (cache, fila, storage) é necessário para um teste: vale novo ADR e wrapper em `pkg/` (ADR-0017 §11), não ampliação silenciosa deste;
  - (c) Postgres 19 vira a linha recomendada pela documentação do PostgreSQL, ou a 18 sai de suporte: trocar a tag fixa por nota de revisão ou por novo ADR;
  - (d) testcontainers-go remove `testcontainers.Run`, `CleanupContainer` ou `postgres.Run` da versão fixada: avaliar a troca da API antes de subir de versão.
