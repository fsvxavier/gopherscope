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

Nenhum.

### 10.1 Revisões registradas

Nenhuma.
