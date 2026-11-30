# RFC-0007 — Detectores de I/O e integração

- **Status:** rascunho
- **Data:** 2026-11-22
- **Decisões que implementa:** ADR-0004, ADR-0005, ADR-0013
- **Origem:** lista de problemas enviada pelo owner na thread do projeto
- **Referências:** PRJ-04, PRJ-08, PRJ-12, RFC-0003, RFC-0006

## 1. Problema

O processo que espera uma dependência externa não gasta CPU, então o perfil de CPU não mostra nada. A espera aparece nas goroutines paradas. Este RFC define como reconhecer, nelas, chamada externa lenta, pool de conexões esgotado e N+1 de consultas (PRJ-04 §3.4).

## 2. Escopo e fora de escopo

- **Escopo:** `io.slow_external_call`, `io.conn_pool_starvation`, `io.n_plus_one`.
- **Fora de escopo:** medir a latência da dependência (o perfil não mede); lentidão de disco (PRJ-04 §5).

## 3. Modelo

Catálogos de símbolos (RFC-0003 §5 R6), conferidos no Go 1.27.4 (PRJ-12 §2 V9):

| Catálogo | Símbolos |
|---|---|
| `netwait` | `internal/poll.runtime_pollWait` |
| `httpclient` | `net/http.(*Transport).roundTrip`, `net/http.(*persistConn).roundTrip` |
| `httppool` | `net/http.(*Transport).getConn`, `net/http.(*Transport).queueForIdleConn` |
| `sqlpool` | `database/sql.(*DB).conn` |
| `sql` | pacote `database/sql` e drivers conhecidos (lista na tarefa) |

Uma goroutine parada em `httppool` ou `sqlpool` está esperando **conexão**; parada em `netwait` com quadro de `httpclient` ou `sql` está esperando **resposta**.

## 4. Contratos

### 4.1 Ports (assinaturas Go)

Detectores no pacote `detector/ioint`.

### 4.2 Rotas HTTP

Não se aplica.

### 4.3 Eventos

Não se aplica.

## 5. Algoritmos e regras

- **R1 — `io.slow_external_call`.** No perfil `goroutine` (e no dump, para o tempo): grupos cuja pilha tem `netwait` e um quadro de `httpclient` ou de `sql`. Dispara quando a contagem do grupo passa de `extcall_min_goroutines`, ou quando o dump mostra espera de pelo menos `extcall_min_minutes`. O local é o quadro do usuário que fez a chamada. A evidência classifica o destino como "HTTP" ou "banco" e, com par de retratos, diz se o grupo cresceu. Espera de minutos em chamada externa indica **falta de timeout**, e o texto diz isso. Confiança `medium`. Goroutines do servidor HTTP esperando requisição (`net/http.(*conn).serve` em leitura) não entram.
- **R2 — `io.conn_pool_starvation`.** Grupos cuja pilha contém `sqlpool` ou `httppool` em espera. Dispara quando a contagem passa de `pool_min_waiters`. Reforço: no delta de `block`, `delay` nos mesmos símbolos. Confiança `high`: esperar em `database/sql.(*DB).conn` significa, por construção, que não havia conexão livre. A sugestão cita `SetMaxOpenConns`, `SetMaxIdleConns` e, para HTTP, `MaxConnsPerHost` e `MaxIdleConnsPerHost`, e lembra de conferir vazamento de conexão (`rows.Close`, `resp.Body.Close`).
- **R3 — `io.n_plus_one`.** No perfil de CPU ou de `allocs`: para cada quadro do usuário, a fração das amostras com pacote `sql` na pilha que passam por ele. Dispara quando um local que **não** é o ponto de entrada do pacote de acesso a dados responde por mais de `nplus_share` dessas amostras e o total de amostras de `sql` passa de `nplus_min_share` do perfil. Confiança sempre `low`: o perfil mostra concentração, não prova o laço. O texto manda conferir se a chamada está dentro de um `for`.

Limiares padrão (ADR-0013), a calibrar:

| Limiar | Padrão |
|---|---|
| `extcall_min_goroutines` | 50 |
| `extcall_min_minutes` | 1 |
| `pool_min_waiters` | 10 |
| `nplus_share` | 60% |
| `nplus_min_share` | 10% |

## 6. Estados e erros

Sem `goroutine` na sessão, R1 e R2 não rodam.

## 7. Segurança

Endereço de destino, consulta SQL e cabeçalhos não aparecem no perfil e não entram no relatório.

## 8. Observabilidade

Como em RFC-0004 §8.

## 9. Plano de teste

Três casos por regra com dados sintéticos, mais:

- **T1.** `slowhttp`: chamadas a servidor de teste que demora; R1 aponta a linha do `client.Do`.
- **T2.** `sqlpool`: `database/sql` com driver de teste em memória e `SetMaxOpenConns(1)` sob concorrência; R2 dispara.
- **T3.** `httppool`: `MaxConnsPerHost` baixo sob concorrência; R2 dispara.
- **T4.** `nplus`: consulta dentro de laço com driver de teste; R3 com `low`.
- **T5.** Servidor ocioso: goroutines em `IO wait` do servidor HTTP não geram problema.

## 10. Abertos

- Lista de drivers no catálogo `sql` (pgx, mysql, sqlite, mongo, redis): dono construtor, na tarefa.

### 10.1 Revisões registradas

- **2026-11-26 (BE-F1-014, cobaia `slowhttp` medida no Go 1.26.5 e 1.27.4):** a espera pela resposta de um `http.Client` não fica na mesma
  goroutine que tem o quadro de `httpclient` com `internal/poll.runtime_pollWait`. A goroutine da chamada espera em `select` dentro de
  `net/http.(*persistConn).roundTrip`; a leitura que tem o `netwait` roda na goroutine `net/http.(*persistConn).readLoop`, que não tem
  quadro de `httpclient`. Pela regra de R1 como escrita, o caso HTTP real não dispara. Decisão: R1 também aceita a espera de resposta,
  quando a pilha tem `net/http.(*persistConn).roundTrip` (catálogo `httpresp`), além de `netwait`. A pilha continua exigindo um quadro de
  `httpclient` ou de `sql`, e `net/http.(*conn).serve` continua excluído (T5). A espera de conexão (`getConn`, `queueForIdleConn`) não entra
  em R1: é de R2. Aguarda aceite do owner.
- **2026-11-26 (BE-F1-014):** ponto de entrada do pacote de acesso a dados, lacuna de R3 (linha "Lacuna" do roteiro): é o quadro do
  usuário imediatamente acima do primeiro quadro do catálogo `sql` da pilha (do folha para a raiz). Ele não é acusado; quadros acima dele
  que passam por mais de `io.nplus_share` das amostras de `sql` são acusados, com confiança low. Aguarda aceite do owner.
- **2026-11-26 (BE-F1-014):** severidade de R2 não está fixada no RFC; a implementação usa `medium` (a confiança é `high`, por R2). Aguarda
  aceite do owner.
- **2026-11-26 (BE-F1-014, rodada 2): driver de teste em `pkg/sqltest`.** O Plano (BE-F1-014, "Arquivos") põe o driver em
  `internal/testprog/sqltest`. Não vai para lá: `database/sql` fora de `pkg/` é proibido pelo r6 (ADR-0017 §11; PRJ-05 §3 regra 6), e o
  archtest não foi alterado. O driver é o wrapper `pkg/sqltest`: `Open(Options) (*sql.DB, error)`, driver falso em memória, com latência
  (espera sem CPU, interrompida pelo contexto) e trabalho (CPU) configuráveis por consulta, sem rede. As cobaias `sqlpool` e `nplus` usam
  só o valor retornado, nomeado por `sqltest.DB` (alias de `sql.DB`), sem importar `database/sql`. `tools/checktree.sh` ignora `pkg/` na lista
  de sobras, então aceita o pacote.
- **2026-11-26 (BE-F1-014, rodada 2): crescimento de R1 implementado.** §5 R1 pede que a evidência diga, com par de retratos, se o grupo
  cresceu. A evidência `growth` vem do delta do perfil de goroutine (`Delta(goroutine)`, por local de chamada). Com um retrato só, não há
  evidência `growth` (PRJ-04 §6, regra 2).
- **2026-11-26 (BE-F1-014, rodada 2): quadros acima do ponto de entrada em R3.** R3 manda considerar todo quadro do usuário que não é o
  ponto de entrada (§5 R3). Na prática, quadros de chamadores acima do ponto de entrada também recebem a fração das amostras de `sql`: na
  cobaia `nplus`, o `run` do programa e o `harness` (código do repositório) aparecem na lista. A prova negativa do corrigido é, por isso,
  feita por função (`InFunc("nplus.fixed")`), e a do defeituoso pelo local marcado. Lacuna aberta: o perfil de CPU não separa um laço de
  uma chamada única acima do ponto de entrada; o texto de baixa confiança é o que o RFC prevê.
- **2026-11-26 (BE-F1-014, rodada 2): T2 e T4 ao vivo e T5 ao vivo.** Medidos com `internal/iolive`. O goroutine de consulta da cobaia
  `sqlpool` usa `context.Background()`, porque o `Collect` tira o retrato depois de cancelar a janela. A checagem por arquivo (`InFile`)
  separa as amostras que rodam no mesmo processo de teste.
- **2026-11-26 (BE-F1-014):** lista de drivers do catálogo `sql` (§10) segue aberta: nenhum caminho de importação foi conferido no proxy
  de módulos nesta tarefa, e a lista não entra no código. `database/sql` continua proibido fora de `pkg/` pelo r6 (ADR-0017 §11), o que
  foi resolvido na rodada 2 pelo wrapper `pkg/sqltest` (entrada acima).
- **2026-11-26 (BE-F1-014, revisão do PR #29): `net/http.(*conn).serve` deixa de excluir em R1.** A exclusão da entrada de 2026-11-26 (T5)
  descartava também o handler que espera a resposta de uma chamada de saída: a pilha dele tem `(*conn).serve` na raiz, e o R1 nunca disparava
  para chamada HTTP feita dentro de um servidor. O servidor ocioso (T5) continua sem achado porque a pilha dele não tem quadro de `httpclient`
  nem de `sql`. O catálogo `httpserver` sai do código; `TestExtCallHandlerCall` cobre o handler. Aceita pelo owner em 2026-11-26.
- **2026-11-26 (BE-F1-014, revisão do PR #29, M2): R1 por contagem depende de par de retratos.** Com retrato único, a contagem sozinha sai
  com confiança low: 60 goroutines em voo ainda não são lentidão comprovada. Com minutos acima do limiar, a confiança segue medium. Com par
  de retratos (delta de goroutine com valor), a contagem só dispara se o local cresceu entre os retratos; local ausente no delta conta como
  crescimento 0. Sem crescimento e sem minutos, não há achado. Testes: `TestExtCallPairNoGrowthNoFire` (par sem crescimento, nenhum achado),
  `TestExtCallFires` (retrato único, low) e `TestRecordedBothVersions` (slowhttp, retrato único, low). Aguarda aceite do owner.
- **2026-11-26 (BE-F1-014, revisão do PR #29, B3): R3 lê só CPU.** §5 R3 fala de perfil de CPU ou de allocs; a implementação lê só o valor
  `cpu` (`Needs` = `KindCPU`). Allocs fica de fora desta rodada: a fração de `sql` em allocs mede outra coisa (memória alocada, não tempo),
  e o RFC não define o limiar para ela. A fração medida é a de amostras de CPU nas chamadas ao banco, e não a de consultas. O título do
  catálogo (pt-BR e en-US) passou a dizer "amostras de CPU" no lugar de "consultas". Aguarda aceite do owner.
- **2026-11-26 (BE-F1-014, revisão do PR #29, M3): dumps das cobaias de I/O só com as próprias goroutines.** `make record` roda todas as
  cobaias no mesmo processo, e o dump de `slowhttp`, `httppool` e `sqlpool` trazia 1263 a 1633 goroutines de outras cobaias. O gravador
  (`tools/record/dump.go`, `ownDump`) passa a gravar, para essas três, só os grupos cuja pilha tem um quadro do pacote da própria cobaia
  (`internal/testprog/<cobaia>.`, com o ponto final). O filtro é do gravador; nenhum dump foi editado à mão. Medido: os seis dumps somavam
  6,27 MB (6.268.625 bytes); depois da regravação somam 0,39 MB (387.309 bytes), com 160 goroutines em `slowhttp`, 31 em `httppool` e 30
  em `sqlpool`. A regravação de `nplus` (perfil de CPU) entra no mesmo lote, sem alteração de filtro. Os testes de R1 e R2 gravados seguem
  verdes. Aguarda aceite do owner.
- **2026-11-26 (BE-F1-014, revisão do PR #29, M1): R3 acusa só o primeiro quadro do usuário acima do ponto de entrada.** Esta entrada
  substitui, na parte de quadros acima do ponto de entrada, a entrada de 2026-11-26 (rodada 2, "quadros acima do ponto de entrada"), que
  acusava todos os quadros acima dele. Agora só o primeiro quadro do usuário acima do ponto de entrada recebe a fração das amostras de
  `sql`; os de mais acima não. Medido no perfil gravado de `nplus` (Go 1.26 e 1.27): um achado, `nplus.listOrders:42`, confiança low.
  Testes: `TestNPlusOnlyCallerAboveEntry` (pilha repo.GetItem ← svc.ListOrders ← svc.Run ← svc.Handler: um achado, em ListOrders),
  `TestNPlusNoCallerAbove` (quadro do usuário abaixo do `sql`, sem entrada acima: nenhum achado), e `TestRecordedNPlus` com exatamente um
  achado por versão. **Decisão do orquestrador (2026-11-26), substitui as opções (a) a (c) desta entrada.** O defeito estava na cobaia, não na regra: a versão corrigida de `nplus` só fazia a consulta, então 100% da CPU dela ficava em `database/sql`, e qualquer quadro acima dela disparava. Agora `nplus.fixed` faz uma consulta por rodada e processa as linhas em código do usuário (soma de quadrados sobre uma tabela de 4096 valores, repetida `passes` = 10000 vezes), como nas cobaias corrigidas da BE-F1-006. Fração de CPU em `database/sql` medida: versão corrigida gravada 0,0326 (Go 1.26.5) e 0,0465 (Go 1.27.4), ao vivo 0,0367 (sem race, código final); versão defeituosa gravada 0,8778 e 0,8584. Ambas as cifras abaixo de `io.nplus_min_share` (0,10) na corrigida. A prova negativa afirma que nenhum `io.n_plus_one` sai em nenhum local: ao vivo (`TestNPlusLive`, sob `-race`, zero achados) e no gravado (`TestRecordedNPlusFixed`, um perfil `nplus.fixed` por versão). Limitação mantida: R3 é heurística de CPU. Um caminho único dominado por `database/sql` dispara em qualquer quadro acima dele, e o perfil de CPU não separa um laço de uma chamada única; o texto de confiança baixa é o que o RFC prevê. Aceite do owner: pendente.
- **2026-11-26 (testes ao vivo, ADR-0022):** T1 a T4 de §9 têm também versão ao vivo no módulo satélite `tests/live`, contra Postgres real (T2 e T4) e contra servidor HTTP lento em container Docker (T1 e T3). T5 tem as duas versões. Os testes em processo de §9 continuam como estão. Nenhuma regra de §5 muda.
- **2026-11-29 — calibração dos limiares padrão (BE-F4-006, ADR-0013).** Medida como em RFC-0004 §10.1 de 2026-11-29 (perfis gravados de `nplus`, `nplus.fixed` e da referência `internal/testprog/reference`; `TestMargins`, `TestFixedStaysQuiet` em `detector/calibration_integration_test.go`). Margem = valor medido / padrão, para o defeito, e padrão / valor medido, para a referência; a regra é 1,5 dos dois lados.
  - `io.nplus_share`: antes 60%; depois mantido 60%; métrica `sql_share`; margem do defeito 1,67 (go1.27) e 1,66 (go1.26); versão corrigida e referência sem amostra de `sql` acima de 0 (margem ∞). **Confirmado** nas duas versões, com a margem do defeito perto de 1,5: a próxima medição tem de conferir antes de qualquer mudança da regra R3.
  - `io.nplus_min_share` e os demais limiares de `io.*` não foram medidos nesta revisão; ver `TestMargins` (listados como não calibrados, com o motivo).
  - Verificação: `go test -tags=integration -race -timeout 30s -run 'TestMargins|TestFixedStaysQuiet' ./detector/`.
