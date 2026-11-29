# RFC-0004 — Detectores de CPU

- **Status:** rascunho
- **Data:** 2026-11-22
- **Decisões que implementa:** ADR-0004, ADR-0005, ADR-0013
- **Origem:** lista de problemas enviada pelo owner na thread do projeto
- **Referências:** PRJ-04, PRJ-08, PRJ-12, RFC-0003, DER-02

## 1. Problema

Dado o perfil de CPU de uma janela, apontar onde o tempo de processador é gasto de forma evitável, nos seis problemas de PRJ-04 §3.1.

## 2. Escopo e fora de escopo

- **Escopo:** `cpu.hot_path`, `cpu.serialization`, `cpu.regex_compile`, `cpu.gc_pressure`, `cpu.logging`, `cpu.busy_loop`.
- **Fora de escopo:** latência de GC vista no trace (RFC-0008); N+1 de consultas (RFC-0007).

## 3. Modelo

Entrada: `ProfileView` de `cpu`, valor `cpu/nanoseconds`. Grandezas derivadas:

- `T` = total de CPU amostrado na janela;
- `W` = duração da janela; `T / W` = núcleos ocupados em média;
- `share(x)` = valor de `x` dividido por `T`.

Um perfil com `T` abaixo de `min_cpu_total` (padrão 1 s de CPU) não tem amostras suficientes: os detectores devolvem um problema `info` "processo ocioso na janela" e nada mais.

## 4. Contratos

### 4.1 Ports (assinaturas Go)

Cada detector implementa `detector.Detector` (RFC-0003 §4.1), no pacote `detector/cpu`.

### 4.2 Rotas HTTP

Não se aplica.

### 4.3 Eventos

Não se aplica.

## 5. Algoritmos e regras

- **R1 — `cpu.hot_path`.** Para cada função `user`, calcula `share(flat)`. Dispara quando passa de `hot_flat_share`. O local é a linha com mais amostras dentro da função. Também dispara para um local `user` cujo `share(cum)` passa de `hot_cum_share` **e** cujo tempo cai em funções do runtime de baixo nível (`runtime.memmove`, `runtime.mapaccess*`, `runtime.mapassign*`, comparação e hash), que é a assinatura de laço ineficiente sobre estrutura de dados. Severidade pela fração: `high` acima de 40%, `medium` acima do limiar.
- **R2 — `cpu.serialization`.** Seleciona amostras cuja pilha contém pacote do catálogo `serialization` (`encoding/json`, `encoding/xml`, `encoding/gob`, `reflect`, e bibliotecas de terceiros conhecidas). Soma por quadro do usuário. Dispara quando a soma de um local passa de `serialization_share`. A evidência separa quanto é `reflect`. Uma amostra entra neste detector e não no R1.
- **R3 — `cpu.regex_compile`.** Seleciona amostras com `regexp.Compile`, `regexp.MustCompile`, `regexp.compile` ou `regexp/syntax.Parse`. Dispara quando um local do usuário passa de `regex_share`. Com `Warmup` marcado (RFC-0003 §5 R11), a confiança cai para `low`, porque compilar na inicialização é correto.
- **R4 — `cpu.gc_pressure`.** Soma `share(cum)` do catálogo `gc`: `runtime.gcBgMarkWorker`, `runtime.gcAssistAlloc`, `runtime.gcDrain`, `runtime.bgsweep`, e `runtime.mallocgc` (contado em separado como "custo de alocar"). Dispara quando a soma passa de `gc_share`. O problema é do processo, não de uma linha: o local principal fica vazio e a evidência lista os cinco maiores locais do usuário por `cum` em `runtime.mallocgc`. Se a sessão tem `allocs`, cruza com os maiores de `alloc_space` (RFC-0005 §5 R2) e cita-os.
- **R5 — `cpu.logging`.** Como R2, com o catálogo `logging`: `log`, `log/slog`, `fmt.Sprintf` e `fmt.Fprintf` quando chamados a partir de pacote de log, e bibliotecas conhecidas (`go.uber.org/zap`, `github.com/rs/zerolog`, `github.com/sirupsen/logrus`). Limiar `logging_share`.
- **R6 — `cpu.busy_loop`.** Dispara quando uma função `user` tem `flat` de pelo menos `busy_core_fraction` de um núcleo durante a janela (`flat / W`), a pilha abaixo dela é rasa e constante, e nenhuma amostra dela passa por função de espera. Confiança `medium`: cálculo pesado legítimo tem a mesma forma, e o texto do problema diz isso.
- **R7 — Não contar duas vezes.** A ordem de avaliação é R3, R2, R5, R4, R6, R1. Amostra consumida por um detector de categoria não entra no R1.

Limiares padrão (ADR-0013), a calibrar:

| Limiar | Padrão |
|---|---|
| `min_cpu_total` | 1 s |
| `hot_flat_share` | 15% |
| `hot_cum_share` | 30% |
| `serialization_share` | 15% |
| `regex_share` | 2% |
| `gc_share` | 25% |
| `gc_pressure_hint_top` | 3 sítios de `alloc_space` (R4; RFC-0004 §10.1, 2026-11-27) |
| `logging_share` | 10% |
| `busy_core_fraction` | 0,9 |
| `hot_high_share` | 40% (severidade `high` de R1; RFC-0004 §10.1, 2026-11-26) |
| `busy_max_depth` | 4 quadros abaixo da função (R6 "rasa"; RFC-0004 §10.1, 2026-11-26) |
| `busy_max_stacks` | 3 pilhas distintas abaixo da função (R6 "constante"; RFC-0004 §10.1, 2026-11-26) |

## 6. Estados e erros

Sem perfil de CPU na sessão, os detectores não rodam e o relatório registra "não avaliado: perfil `cpu` ausente".

## 7. Segurança

Não se aplica além de RFC-0003 §7.

## 8. Observabilidade

Por detector: amostras examinadas, amostras consumidas, problemas emitidos.

## 9. Plano de teste

Para cada regra, os três casos de PRJ-08 §3 (dispara, não dispara, limiar exato) com perfil sintético, mais:

- **T1.** Programa-cobaia `hotpath`: busca linear em laço; aponta a linha do laço.
- **T2.** Programa-cobaia `jsonheavy`: `json.Marshal` de estrutura grande por requisição; aponta a chamada.
- **T3.** Programa-cobaia `regexloop`: `regexp.MustCompile` dentro do handler; aponta a linha. Versão corrigida (variável de pacote) não dispara.
- **T4.** Programa-cobaia `gcpressure`: aloca em laço; `cpu.gc_pressure` dispara e cita o alocador.
- **T5.** Programa-cobaia `logspam`; **T6.** `busyloop` (`for {}` com contador).
- **T7.** R7: amostra de `encoding/json` não gera `cpu.hot_path`.
- **T8.** Perfil ocioso gera só o `info`.
- **T9.** Perfis gravados no Go 1.26 e no 1.27 produzem os mesmos problemas.

## 10. Abertos

- Lista inicial de bibliotecas de terceiros nos catálogos `serialization` e `logging`: dono construtor, na tarefa de cada detector.

### 10.1 Revisões registradas

- **2026-11-26 (BE-F1-005), limiares novos de R1 e R6.** R1 fixa a severidade `high` em 40% sem nome, e R6 diz "rasa e constante" sem números. Declarados e registrados na tabela de §5: `cpu.hot_high_share` = 0,40 (fração); `cpu.busy_max_depth` = 4 quadros abaixo da função; `cpu.busy_max_stacks` = 3 pilhas distintas. Os valores são os do roteiro da BE-F1-005, a calibrar com as fixtures gravadas (ADR-0013 §2).
- **2026-11-26 (BE-F1-005), "pelo menos" em R6.** R6 usa "flat de pelo menos `busy_core_fraction`", ou seja, `>=`. O roteiro da BE-F1-005 pedia "0,90 exatos não dispara", o que contradiz R6. Vale R6 (ADR > RFC > Plano): exatamente 0,90 dispara. Registrado como bug do Plano.
- **2026-11-26 (BE-F1-005), local de R1.** "A linha com mais amostras dentro da função" é a linha de maior valor de CPU (com a ordem de `ByUserFrame`: valor, depois linha crescente). No cobaia `hotpath`, medido no registro gravado com go1.27 em 2026-11-26, a linha do corpo do laço (27) leva 79% do valor e a do cabeçalho do `for` (26) leva 21%. A proporção da orientação da tarefa (67% e 33%) não se reproduziu; a decisão de R1 não depende dela, porque a regra manda a linha de maior valor.
- **2026-11-26 (BE-F1-005), leitura de "share(cum)" em R1.** A parte de estrutura de dados mede a fração do valor cujas folhas caem em `lowlevel` (memmove, acesso e escrita de mapa, hash e comparação), cobrada ao quadro `user` mais próximo. Dispara quando passa de `hot_cum_share`. Assim, uma função cujo tempo está em `encoding/json` não dispara por esta parte (TestHotCum). A regra não diz se o cum deve ser o total de quem aparece na pilha; esta leitura é a mais estreita.
- **2026-11-26 (BE-F1-005), idle.** R3 diz que "os detectores" devolvem o `info` de ociosidade. Só `cpu.hot_path` o emite, uma vez, porque T8 exige exatamente um achado. `cpu.busy_loop` não devolve nada quando T < `min_cpu_total`.
- **2026-11-26 (BE-F1-005), T8 contra a prova negativa do cobaia.** T8 exige que um perfil ocioso dê exatamente um achado, o `info` `cpu.hot_path` com subtipo `idle`. A prova negativa de `fixed` (AssertNoFinding do `cpu.hot_path`) falharia com esse achado, porque a versão corrigida quase não usa CPU. A prova negativa filtra o subtipo `idle`, que é informação e não problema. Os dois ficam válidos.
- **2026-11-26 (BE-F1-005), texto do `idle`.** O catálogo de RFC-0015 não tem texto para o subtipo `idle`. Hoje o `info` renderiza o texto de consumo de função ("Função consome 500 ms da CPU") e diz que a ocorrência está fora do código do serviço. A lacuna fica para RFC-0015, sem mexer no catálogo nesta tarefa.
- **2026-11-26 (BE-F1-005), severidade de `cpu.busy_loop`.** R6 não fixa a severidade. Implementada como `medium`, junto com a confiança `medium` que R6 pede.
- **2026-11-26 (BE-F1-005), catálogo `lowlevel` em Go 1.24 ou posterior.** `runtime.mapaccess*` e `runtime.mapassign*` são nomes de função sem prefixo comum que `SymbolEntry` aceite; por isso são listados um a um (Exact). Desde o Go 1.24 os mapas estão em `internal/runtime/maps`, que entra inteiro (PkgPrefix).
- **2026-11-26 (BE-F1-005), ordem de R7 (lacuna para BE-F1-006).** R7 pede a ordem R3, R2, R5, R4, R6, R1. `Run` ordena por `Code`, e então `cpu.hot_path` roda antes de `cpu.logging`, `cpu.regex_compile` e `cpu.serialization`. Nesta tarefa, `claim` e `claimed` são o mecanismo, e o teste TestOrder cobre o consumo marcado. A ordem real fica para a BE-F1-006, que preenche as reivindicações.

- **2026-11-26 — idle vira `not_evaluated` (revisão do PR #13, achado A1; substitui a entrada "idle" de BE-F1-005 acima).** O subtipo `idle` (achado `info`, T8) é substituído por avaliação não feita: quando T < `cpu.min_cpu_total`, `cpu.hot_path` e `cpu.busy_loop` não emitem achado e devolvem `detector.NotEvaluable("idle: cpu total <valor> below <limiar>")`, com valor e limiar como duração (ex.: `idle: cpu total 500ms below 1s`). `Run` lista cada regra em `notEvaluated` com esse motivo, sem prefixo `error:`. Motivo: um cartão com "Função consome 500 ms" para um serviço ocioso afirmava um problema sem evidência (PRJ-04 §6; AGENTS.md §3). O contrato é `detector.ErrNotEvaluable` e `detector.NotEvaluable` (exportados). T8 passa a afirmar "nenhum achado e not-evaluated nas duas regras"; a prova negativa de `fixed` deixa de filtrar `idle`, porque não há mais achado idle.

- **2026-11-26 — consumo de R7 entre `cpu.busy_loop` e `cpu.hot_path` (revisão do PR #13, achado M2).** `busyLoop` marca (`claim(b).mark`) as amostras do laço que reporta; `hotPath` ignora as amostras marcadas. `Run` ordena por código, e `cpu.busy_loop` < `cpu.hot_path`, então a marcação chega antes de R1. A ordem completa de R7 (R3, R2, R5, R4, R6, R1) continua para BE-F1-006. Teste: `TestBusyConsumesHotPath` (o conjunto de códigos é só `cpu.busy_loop`).

- **2026-11-26 — cobaia `hotpath` com seis quadros entre `run` e `Hot` (revisão do PR #13, achados M2 e B2).** Com R7, o laço aritmético do `hotpath` (1,10 núcleo, pilha rasa) era reclamado por `cpu.busy_loop` e não sobrava amostra para `cpu.hot_path`. Escolhida a segunda opção da orientação: o cobaia chama `Hot` por seis quadros (`hotDepth = 6`), acima de `cpu.busy_max_depth` (4), e então `cpu.hot_path` é o único código que dispara. Assim cada cobaia prova um código só: `hotpath` → `cpu.hot_path`, `busyloop` → `cpu.busy_loop` (TestHotPathLive e TestBusyLoopLive checam também que o outro código não aparece). O T1 de §9 fala em "busca linear em laço"; o cobaia é um laço aritmético, como o B2 apontou. A divergência fica registrada aqui: o T1 mede a regra, e o cobaia atual prova a regra de CPU alta sem estrutura de dados.

- **2026-11-26 — janela de 2 s do `hotpath` gravado (revisão do PR #13, achado B1).** `tools/record` grava o `hotpath` com 2 s, para que o total fique bem acima de `cpu.min_cpu_total` (antes ficava em ~1,09 s). Os perfis `hotpath.cpu.go1.26.pprof` e `go1.27` foram regravados com `make record` e `GOTOOLCHAIN=go1.26.5 go run -trimpath ./tools/record`.

- **2026-11-26 — escopo do busy_loop em handler (revisão do PR #13, achado B4).** A profundidade de R6 conta todos os quadros abaixo do laço. Um laço sob `net/http` não dispara; é calibração (ADR-0013 §2), registrada no guia `cpu-busy-loop` §1. Caso sintético de handler fica para a calibração com cobaia de handler (BE-F1-016).

- **2026-11-26 — ordem de R7 e registro de consumo (BE-F1-006, fecha a lacuna de BE-F1-005).** A ordem é `Order()` = R3, R2, R5, R4, R6, R1 (`cpu.regex_compile`, `cpu.serialization`, `cpu.logging`, `cpu.gc_pressure`, `cpu.busy_loop`, `cpu.hot_path`). `detector.Run` continua ordenando por código (R10) e não aplica `Order()`: a ordem é imposta dentro de `cpu`. Cada regra que consome amostras (categorias e `cpu.busy_loop`) e `cpu.hot_path` calcula, para si, as cargas das regras anteriores da ordem (`chargeBefore`), em um `claims` novo a cada chamada. Assim o resultado não depende da ordem dada a `Run` nem de rodada anterior. Foi removido o mapa global `claimsOf` (vazava bundles) e o `release` (apagava reivindicações legítimas da mesma rodada). Nenhuma mudança em `analysis/`. Consequência: R7 é propriedade do perfil. `cpu.hot_path` rodado sozinho também não reporta amostra que `cpu.busy_loop` reportaria (um laço de 1,3 núcleo em pilha rasa não é função quente). Testes: `TestOrder`, `TestOrderIndependent`, `TestNoDoubleCount` (com `runtime.memmove` sob `encoding/json`, 35 % de T, mutação sem a marcação fica vermelha) e `TestRunTwiceSameBundle`.
- **2026-11-26 — catálogos de bibliotecas (BE-F1-006, fecha a lista de §10).** Conferidos no proxy de módulos (`https://proxy.golang.org/<módulo>/@v/list`, HTTP 200 em 2026-11-26): `github.com/json-iterator/go`, `github.com/goccy/go-json`, `github.com/bytedance/sonic`, `google.golang.org/protobuf` (`PkgPrefix` cobre os subpacotes, como `google.golang.org/protobuf/proto`, porque o módulo não tem pacote na raiz), `go.uber.org/zap`, `github.com/rs/zerolog`, `github.com/sirupsen/logrus`. Da biblioteca padrão: `encoding/json`, `encoding/xml`, `encoding/gob`, `reflect` (serialização) e `log`, que cobre `log/slog` (logging). `regexp.Compile`, `regexp.MustCompile`, `regexp.compile` e `regexp/syntax.Parse` são nomes exatos (R3). Os catálogos estão em `detector/symbols.go`.
- **Atalho — `gopkg.in/yaml.v3` fica de fora do catálogo de serialização.** `pkgOf` corta o nome da função no primeiro ponto do último elemento do caminho: `gopkg.in/yaml.v3.Marshal` vira o pacote `gopkg.in/yaml`, e `PkgPrefix: gopkg.in/yaml.v3` não casa. O teste `TestYAMLOutOfCatalog` registra o caso. Quando `pkgOf` ler o elemento de versão, o pacote entra.
- **2026-11-26 — lacunas de severidade e de limiar nas categorias (BE-F1-006).** R2, R3 e R5 não fixam a severidade. Implementada `medium` para as três, como `cpu.busy_loop`. A confiança vem de PRJ-04 §3.1 ("confiança típica"): `high` para `cpu.serialization` e `cpu.regex_compile`, `medium` para `cpu.logging`; `cpu.regex_compile` cai para `low` com `Warmup` (R3, R11). A evidência `reflect_share` (R2) não tem limiar; a evidência leva `Threshold` zero e a nota "share of the site with reflect on the stack; no threshold" (em inglês, porque o `Note` vai no JSON e não passa pelo texto). Sob aquecimento, `cpu.regex_compile` sai com `Subtype: "warmup"` (RFC-0015 §10.1, 2026-11-26).
- **2026-11-26 — leitura de R2 e R5 (BE-F1-006).** Um local conta quando é quadro de usuário (`ByUserFrame`, atribuição `user`); um local que só tem quadro de biblioteca (atribuição `nearest`) não é reportado, porque a regra cobra código do usuário. O limiar é estrito (`>`): 15,0 % não dispara `cpu.serialization`, 2,0 % não dispara `cpu.regex_compile`, 10,0 % não dispara `cpu.logging`. R5: `fmt.Sprintf` e `fmt.Fprintf` não são entradas. Com um quadro de log na pilha a amostra já casa pelo catálogo (R2), e sozinhos não são logging (`TestSprintfOutsideLog`).
- **2026-11-26 — idle nas categorias (BE-F1-006).** Como em §10.1 de 2026-11-26 (idle), T abaixo de `cpu.min_cpu_total` devolve `NotEvaluable` com o mesmo motivo. Sem achado.
- **2026-11-26 — prova negativa das cobaias (BE-F1-006).** As versões corrigidas de `jsonheavy` e `logspam` ficavam abaixo de 1 s de T (`idle`), então a prova negativa era vazia. Acrescentada carga que não é o defeito (`sort.Ints` de fatia já ordenada, cujo tempo cai em `sort`, pacote que nenhuma regra cobra), e a `fixed` passa a ser avaliada (sem `notEvaluated`) e sem achado. Os `fixed` de `hotpath` e `busyloop` (anteriores a esta tarefa) continuam em `idle`: a prova negativa deles é vazia. Registrado como dívida, fora desta tarefa.
- **2026-11-26 — decisões de `cpu.gc_pressure` que R4 deixa em aberto (BE-F1-007, revisão M3 do PR #23).** (a) Severidade `medium`, com confiança `high` (PRJ-04 §3.1). (b) Local principal vazio, com `attribution=user`: é a exceção a PRJ-04 §6 escrita em R4. O enum de DER-02 §3 não tem `process`; essa opção fica para BE-F3-007, que tem o mesmo caso. Registrado também em DER-02 §3. (c) A evidência `malloc_share` tem `Threshold` 0, porque `mallocgc` não tem limiar próprio: é informação, e não entra como parcela de `gc_share` (a sobreposição das amostras de assist sob `mallocgc` está em (f)). (d) Assinatura de `topAllocators(v *analysis.ProfileView, value string, samples []analysis.StackSample, n int)`, em vez de `topAllocators(v, n)` de BE-F1-007: sem o nome do valor e as amostras do `mallocgc`, a função não calcula o alocador em `cpu` nem o `alloc_space` em `allocs`. (e) Catálogo `gc` sem variantes por versão: `runtime.gcBgMarkWorker`, `runtime.gcAssistAlloc`, `runtime.gcDrain` e `runtime.bgsweep` existem nas fontes do Go 1.26.5 e do Go 1.27.4 (`runtime/mgc.go`, `mgcmark.go`, `mgcsweep.go`), e nenhum nome do catálogo difere entre as versões nos perfis gravados. A dica do Plano de que `runtime.scanobject` some no 1.27 não confere: `scanObject` existe nas duas. Sem variantes, a prova de limite por versão não tem o que medir. (f) Sobreposição: `runtime.gcAssistAlloc` sob `runtime.mallocgc` (o assist do coletor que o alocador dispara) é uma amostra que conta em `gc_share` e em `malloc_share`. Cada soma testa a pilha inteira, e a regra não muda por isso (`TestMallocOverlapsGC`); a nota da evidência diz isso.
- **2026-11-27 (fix/process-findings-hint), pista de alocação de `cpu.gc_pressure` (correção fora da fila, decisão do owner).** R4 já cita os maiores sítios de `alloc_space` quando a sessão tem `allocs`; faltavam a fração e o limiar. (a) Limiar `cpu.gc_pressure_hint_top` = 3 (`count`, mínimo 1), na tabela de §5; o valor é truncado para inteiro. Substitui a constante `allocSpaceTop` (ADR-0013). (b) Fonte: os `allocs` da sessão; sem eles, o `heap` quando tem `alloc_space` (os dois compartilham os tipos de amostra, `analysis/input.go`). (c) Evidência nova por sítio, `alloc_space_top_share` (ratio): fração do `alloc_space` total da fonte, não do total de CPU, com a nota `função arquivo:linha`. `alloc_space_top` continua em bytes, sem mudar de unidade. (d) Sem `allocs` nem `alloc_space` no heap, `gc_share` leva a nota `collect allocs in the same session to point at the allocator`, a mesma de `rt.gc_latency` (RFC-0008 §5 R1). (e) O local continua vazio (PRJ-04 §6); a pista não é local afirmado. (f) Exemplo numérico: 5 MB de 15 MB alocados dão 0,3333 para o sítio de topo. Testes: `TestHintShare`, `TestHintTopThreshold`, `TestHintFromHeap`, `TestNoAllocsNote`. (g) O texto do catálogo mostra só a fração do primeiro sítio, sem a função (RFC-0015 R2, §7): ver RFC-0015 §10.1 da mesma data.
- **2026-11-29 — calibração dos limiares padrão (BE-F4-006, ADR-0013).** Medida com as cobaias e com o serviço de referência `internal/testprog/reference` (perfis gravados pelo `make record` de go1.26 e go1.27; `TestMargins`, `TestFixedStaysQuiet` em `detector/calibration_integration_test.go`). Margem = valor medido / padrão, para o defeito, e padrão / valor medido, para a referência; a regra é 1,5 dos dois lados (`tools/calibrate`, relatório anexado à entrega). Os padrões não mudam nesta revisão: depois = antes em todas as linhas.
  - `cpu.hot_flat_share`: antes 0,15; depois mantido 0,15; margem do defeito 6,45 (go1.27) e 6,63 (go1.26), da referência 18,45 e 20,10. **Confirmado** nas duas versões.
  - `cpu.regex_share`: antes 0,02; depois mantido 0,02; margem do defeito 41,4 (go1.27) e 42,2 (go1.26), da referência ∞ (sem evidência acima de 0). **Confirmado** nas duas versões.
  - `cpu.logging_share`: antes 0,10; depois mantido 0,10; margem do defeito 9,8 (go1.27) e 9,6 (go1.26), da referência ∞. **Confirmado** nas duas versões.
  - `cpu.gc_share`: antes 0,25; depois mantido 0,25; margem do defeito 1,82 (go1.27) e 1,71 (go1.26), da referência 10,25 e 4,19. **Confirmado** nas duas versões, mas a margem do defeito fica perto de 1,5 em go1.26: a próxima medição tem de conferir antes de qualquer mudança de caminho de coleta.
  - `cpu.serialization_share`: antes 0,15; depois mantido 0,15; margem do defeito 6,6 nas duas versões; margem da referência 0,37 (go1.27) e 0,29 (go1.26), abaixo de 1,5. Nenhum padrão dá 1,5 dos dois lados: a referência codifica JSON em cada chamada, e o padrão que serviria à referência ficaria acima do defeito. **Lacuna PRJ-11** (`PRJ-11/R-DET-05`); a regra não é ajustada para caber.
  - A margem da versão corrigida não é um número medido: com o limiar em 0 (e também com `cpu.min_cpu_total` em 0) a versão corrigida não tem nenhum sítio da métrica (`com evidência: false`), então o valor dela é 0 por construção. O lado quieto vale; a margem não tem valor finito a comparar.
  - Verificação: `go test -tags=integration -race -timeout 30s -run 'TestMargins|TestFixedStaysQuiet|TestNegativeProofHealthy' ./detector/`.
