# RFC-0005 — Detectores de memória

- **Status:** rascunho
- **Data:** 2026-11-22
- **Decisões que implementa:** ADR-0004, ADR-0005, ADR-0013
- **Origem:** lista de problemas enviada pelo owner na thread do projeto
- **Referências:** PRJ-04, PRJ-08, PRJ-12, RFC-0002, RFC-0003

## 1. Problema

Dados os perfis `heap` e `allocs`, apontar o que retém memória de forma crescente e o que aloca em excesso, nos cinco problemas de PRJ-04 §3.2.

## 2. Escopo e fora de escopo

- **Escopo:** `mem.leak`, `mem.alloc_churn`, `mem.read_all`, `mem.heap_escape`, `mem.string_concat`.
- **Fora de escopo:** memória fora do heap do Go (cgo, mmap), que o perfil não vê; o relatório declara esse limite.

## 3. Modelo

Entrada: `ProfileView` de `heap` (quatro valores, PRJ-12 §2 V15) e, para vazamento, o `Delta` do par de retratos (RFC-0002 §5 R5).

O perfil de heap é **amostrado** (um registro a cada 512 KiB alocados, em média) e reflete o **último GC concluído** (PRJ-12 §2 V2). Consequências que o relatório explicita:

- valores são estimativas; alocação pequena e rara pode não aparecer;
- `alloc_*` é acumulado desde o início do processo: para saber a taxa na janela, usa-se o delta.

O **ponto de alocação** é o quadro do usuário da amostra (RFC-0003 §5 R3).

## 4. Contratos

### 4.1 Ports (assinaturas Go)

Detectores no pacote `detector/mem`, pela interface de RFC-0003 §4.1.

### 4.2 Rotas HTTP

Não se aplica.

### 4.3 Eventos

Não se aplica.

## 5. Algoritmos e regras

- **R1 — `mem.leak`.** Exige o par de retratos de `heap`. Para cada ponto de alocação, `g` = crescimento de `inuse_space` entre os retratos. Dispara quando `g` passa de `leak_min_growth_bytes` **e** de `leak_min_growth_ratio` sobre o valor do primeiro retrato. A evidência traz os dois valores, o intervalo e a taxa em bytes por minuto. Severidade pela projeção: `critical` se, mantida a taxa, o crescimento em uma hora passa de `leak_critical_bytes_per_hour`. Confiança `medium`: cache que ainda está enchendo tem a mesma forma, e o texto recomenda repetir com intervalo maior. Sem par de retratos, o detector emite no máximo um `info` com os maiores retentores (PRJ-04 §6 regra 2).
  Subtipo sugerido pela folha: `runtime.mapassign*` ("map que só cresce"), `runtime.growslice` ("slice que só cresce").
- **R2 — `mem.alloc_churn`.** Usa o delta de `alloc_space` quando há par, senão o acumulado. Dispara para o ponto cujo `alloc_space` passa de `churn_share` do total **e** cuja razão `inuse_space / alloc_space` fica abaixo de `churn_retained_ratio` (aloca muito e retém pouco). Subtipos pela função do runtime na pilha: `runtime.growslice` → "pré-alocar com `make([]T, 0, n)`"; `runtime.slicebytetostring` ou `runtime.stringtoslicebyte` → "evitar conversão entre `string` e `[]byte`"; nenhum → "reutilizar com `sync.Pool`".
- **R3 — `mem.read_all`.** Seleciona amostras com `io.ReadAll`, `os.ReadFile` ou `bytes.(*Buffer).ReadFrom` (catálogo `readall`). Dispara quando o `alloc_space` de um local passa de `readall_min_bytes` e o tamanho médio por objeto (`alloc_space / alloc_objects`) passa de `readall_avg_object_bytes`.
- **R4 — `mem.heap_escape`.** Seleciona amostras cuja folha é `runtime.newobject` com tamanho médio pequeno (abaixo de `escape_max_object_bytes`). Dispara para o local com `alloc_objects` acima de `escape_min_objects`. Confiança sempre `low`: o perfil mostra que o objeto foi para o heap, não que poderia não ir. A sugestão traz o comando `go build -gcflags='-m' ./<pacote>` para a pessoa conferir a análise de escape.
- **R5 — `mem.string_concat`.** Seleciona amostras com `runtime.concatstrings`. Dispara quando o `alloc_objects` de um local passa de `concat_min_objects`. Sugestão: `strings.Builder`.
- **R6 — Não contar duas vezes.** Ordem: R5, R3, R4, R2. R1 é independente (outro valor).

Limiares padrão (ADR-0013), a calibrar:

| Limiar | Padrão |
|---|---|
| `leak_min_growth_bytes` | 8 MiB |
| `leak_min_growth_ratio` | 20% |
| `leak_critical_bytes_per_hour` | 1 GiB |
| `churn_share` | 10% |
| `churn_retained_ratio` | 5% |
| `readall_min_bytes` | 32 MiB |
| `readall_avg_object_bytes` | 1 MiB |
| `escape_max_object_bytes` | 128 B |
| `escape_min_objects` | 1 000 000 |
| `concat_min_objects` | 100 000 |

## 6. Estados e erros

Sem `heap` na sessão, "não avaliado". Com um só retrato, R1 degrada para `info`.

## 7. Segurança

Não se aplica além de RFC-0003 §7.

## 8. Observabilidade

Como em RFC-0004 §8.

## 9. Plano de teste

Três casos por regra com perfil sintético, mais os programas-cobaia:

- **T1.** `leakmap`: map global que só cresce; `mem.leak` aponta a linha da inserção. Versão com limite não dispara.
- **T2.** `leakslice`: subslice que retém array grande.
- **T3.** `churn`: `append` sem pré-alocar em laço; subtipo `growslice`.
- **T4.** `bytesconv`: conversões `string(b)` em laço; subtipo de conversão.
- **T5.** `readall`: `io.ReadAll` de corpo grande; versão com `io.Copy` não dispara.
- **T6.** `concat`: `s += x` em laço; versão com `strings.Builder` não dispara.
- **T7.** `escape`: ponteiro para struct pequena devolvido em laço; confiança `low` e comando sugerido presentes.
- **T8.** Um só retrato: `mem.leak` só emite `info`.

## 10. Abertos

- **Subtipo `map_growth` no Go 1.27.4.** A pilha de uma inserção em map, no perfil de heap, traz só o quadro do usuário: `runtime.mapassign` não aparece (o quadro de `runtime.newobject` aparece em outras amostras, mas não nesta). Com isso o subtipo de map não se lê do perfil nessa versão. Decisão pendente do owner: aceitar a ausência do subtipo de map (o detector segue dando o local) ou buscar outro sinal. A regra de leitura por quadro entre a folha e o quadro do usuário fica como está. **Decidido em 2026-11-26 (orquestrador, §10.1):** aceita-se a ausência. O subtipo `map_growth` só sai quando `runtime.mapassign*` aparece na pilha; sem ele, o vazamento sai sem subtipo, com a mesma evidência. Buscar outro sinal fica fora desta linha de base.

- **Quadros do runtime fora do perfil de heap e de alocações (BE-F1-009).** No Go 1.26.5 e no Go 1.27.4 a pilha de uma amostra de `heap` e de `allocs` não traz os quadros do runtime: `runtime.mallocgc`, `runtime.concatstrings`, `runtime.newobject` e `runtime.growslice` não aparecem (conferido com `go tool pprof -traces` no perfil gravado do cobaia). Efeitos: (a) R5 não tem como selecionar amostras por `runtime.concatstrings`, e `mem.string_concat` não dispara nesses Go; (b) R4 lê a folha `runtime.newobject`, que não existe, e `mem.heap_escape` não dispara; (c) o subtipo de R2 (`growslice`, `bytes_string_conv`) não sai, e todo achado de `mem.alloc_churn` sai como `pool`. O que se lê é o quadro do usuário e os de biblioteca (`io.ReadAll`, que R3 usa, aparece). Decisão pendente do owner: (i) trocar a fonte de R4 e R5, por exemplo pelo perfil de CPU, que traz os quadros do runtime; (ii) declarar `not_evaluated` com o motivo quando a pilha não traz o quadro do runtime; (iii) aceitar `pool` como único subtipo. Achado da implementação, não da regra.
- **Piso de volume de `mem.alloc_churn` (BE-F1-009).** Com o par de retratos, o cobaia `churn` na versão corrigida ganha um achado a partir das alocações do próprio coletor de perfil (`internal/testprog/harness.go`, cerca de 1 MB de 2,5 MB da janela). R2 não define limiar de volume total, e a tarefa pede o caso "total abaixo do mínimo" sem o número. Decisão pendente do owner: um limiar `mem.churn_min_bytes`, com padrão no RFC (ADR-0013), ou não avaliar abaixo de um total.
- **Leitura inteira com o corpo de 8 MiB (BE-F1-009).** Com o padrão `readall_avg_object_bytes` (1 MiB), o `io.ReadAll` de um corpo de 8 MiB dá objetos médios de 771 KB, e `mem.read_all` não dispara. O padrão do limiar não muda, e o cobaia `readall` pede um corpo maior (medido antes da decisão).

### 10.1 Revisões registradas

- **2026-11-26 — R2 a R6 na BE-F1-009.** (1) R2 a R5 leem a mesma janela: o delta do par quando há dois retratos de heap, senão o retrato único (que conta desde o início do processo, `WindowNS` zero). R6 exige isso: a amostra cobrada por uma regra tem de ser a que a seguinte vê. (2) R6 é calculada a cada `Detect`, sem estado entre execuções: cada regra roda a cadeia R5, R3, R4 sobre a janela e cobra as amostras que as anteriores cobram (`runChain`, `chargedBy`). Assim um bundle dá o mesmo resultado em rodadas repetidas e com qualquer subconjunto de regras; o mapa global de `detector/cpu` não entra (`TestNoDoubleCount`, `TestRulesRepeatable`). (3) Primeira evidência: `alloc_space` em bytes, com o limite `churn_share` vezes o total; `alloc_share` e `retained_ratio` depois. A evidência de R4 traz a nota `go build -gcflags='-m' ./<diretório do arquivo>`. (4) Confiança segue PRJ-04 §3.2: `high` para churn e concat, `medium` para read_all, `low` para heap_escape. O perfil é `heap` (RFC-0005 §3), e não `allocs` como diz PRJ-04 §3.2. (5) Severidade: `medium` para churn, concat e read_all, e `low` para heap_escape; o RFC não fixa severidade para R2 a R5.
- **2026-11-26 — mem.leak (BE-F1-008).** (1) O delta de dois retratos traz o intervalo por `Bundle.DeltaSpan` (RFC-0003 §10.1, mesma data). (2) Os subtipos saem de dois catálogos, `mem.leak_map` (`runtime.mapassign`, `runtime.mapassign_faststr`, `_fast64`, `_fast64ptr`, `_fast32`, `_fast32ptr`) e `mem.leak_slice` (`runtime.growslice`), com nomes exatos: `SymbolEntry` casa prefixo só por pacote, e `runtime.mapassign*` não é um pacote. Uma amostra é lida pelos quadros acima do quadro do usuário (entre a folha e ele), e não só pela folha, porque no Go 1.27.4 observado a folha pode ser o próprio quadro do usuário. (3) A evidência de `mem.leak` põe `inuse_growth` primeiro: o texto do catálogo (RFC-0015) lê o primeiro item como valor principal. (4) Com um só retrato, a confiança é `low` (não há crescimento a afirmar), e a evidência traz os cinco maiores retentores com a métrica `inuse_retained`. (5) Na coleta (`make record`), um cobaia com `Pair` grava dois arquivos por versão: `<prog>.heap.first.<go>.pprof` (primeiro retrato) e `<prog>.heap.<go>.pprof` (último); `tools/record` foi estendido para isso, e os perfis de `go1.26` saem com `GOTOOLCHAIN=go1.26.5 make record`. (6) Achado de teste, não da regra: o subtipo `map_growth` não aparece no perfil de heap do Go 1.27.4 (ver §10 Abertos); o teste ao vivo de `leakmap` não confere o subtipo por isso. Motivo: achados da implementação da BE-F1-008.
- **2026-11-26 — achados da revisão do PR #14 (BE-F1-008, M1 e B2).** (M1) Com aquecimento (`Bundle.Warmup()`, RFC-0003 R11), a confiança dos achados de crescimento de `mem.leak` cai para `low`; fora do aquecimento continua `medium`. Motivo: o heap de um processo recém-iniciado cresce sozinho (caches, pools), e a regra de regime de PRJ-04 §6 regra 4 pede o rebaixamento; a regra não estava implementada. (B2) Dois retratos com o mesmo instante (intervalo `<= 0`) não têm taxa: o detector devolve `detector.NotEvaluable("zero interval between snapshots")` e não emite a evidência `bytes_per_minute` com zero, que o texto leria como taxa nula. Motivo: evidência enganosa num caso de borda.
