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
| `logging_share` | 10% |
| `busy_core_fraction` | 0,9 |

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

Nenhuma.
