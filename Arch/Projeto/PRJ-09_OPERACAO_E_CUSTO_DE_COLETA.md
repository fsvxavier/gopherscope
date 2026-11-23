# PRJ-09 — Operação e custo de coleta

**Projeto GopherScope** · v0.1 (proposta) · 2026-11-22 · Origem: pedido do owner na thread do projeto

## 1. Custo parado

Com a biblioteca importada e nenhuma sessão ativa, o GopherScope não cria goroutine, não muda taxa de amostragem e não aloca além da própria instância. O perfil de heap do Go já é amostrado por padrão pelo runtime, independente da ferramenta (PRJ-12 §2 V2). A exceção é o flight recorder, quando ligado (ADR-0007).

## 2. Custo de cada perfil

A documentação oficial do Go não dá números de custo; ela só avisa que coletar perfil em produção pode afetar o desempenho e recomenda um perfil por vez (PRJ-12 §2 V11). Os valores abaixo são, portanto, **a medir** na tarefa de benchmark (PRJ-08 §5), e a coluna de cuidado vem do comportamento documentado.

| Perfil | Natureza do custo | Cuidado | Aviso na página |
|---|---|---|---|
| `cpu` | amostragem a 100 Hz durante a janela | janela padrão 30 s, máxima 120 s | não |
| `heap`, `allocs` | leitura de dado que o runtime já mantém | o retrato reflete o último GC concluído; a receita de vazamento pode forçar um GC antes de cada retrato | não |
| `goroutine` | percorre todas as goroutines; para o mundo brevemente `[não verificado]` | com centenas de milhares de goroutines o retrato fica caro | acima de 100 mil goroutines |
| `goroutineleak` | roda um ciclo de GC especial; no pior caso pode custar O(n²) passos em n goroutines | não coletar em sequência; a fonte sugere coleta periódica espaçada (PRJ-12 §2 V4) | sim |
| `block` | registra eventos de bloqueio enquanto a taxa está ligada | ligado só na janela; taxa padrão amostrada, não `1` | sim |
| `mutex` | registra eventos de contenção enquanto a fração está ligada | ligado só na janela | sim |
| `threadcreate` | leitura de dado já mantido | nenhum | não |
| `trace` | registra todo evento do escalonador; gera muito dado | janela padrão 5 s, máxima 30 s | sim |

## 3. Limites de segurança (padrões)

| Limite | Padrão | Fonte |
|---|---|---|
| Sessões simultâneas | 1 | PRJ-03/FR-007 |
| Intervalo mínimo entre sessões | 60 s | RFC-0012 §5 R2 |
| Janela máxima de CPU | 120 s | RFC-0012 §5 R3 |
| Janela máxima de trace | 30 s | RFC-0012 §5 R3 |
| Sessões guardadas em memória | 5, até 64 MiB | RFC-0012 §5 R6 |

Todos configuráveis. Os valores são propostas iniciais.

## 4. Uso em produção

1. **Sob demanda** é o modo principal: alguém autorizado abre a página e dispara uma receita.
2. **Disparo automático** (PRJ-03/FR-073) entra na F4: a biblioteca observa `runtime/metrics` em intervalo longo e dispara uma receita quando um limiar é cruzado, guardando o relatório para leitura posterior.
3. **Vários processos.** Atrás de balanceador, cada requisição cai numa réplica diferente. A página mostra o identificador da instância e a sessão vive só nela; a consulta de estado precisa voltar à mesma réplica (afinidade de sessão, acesso direto ao pod ou `port-forward`). Limite registrado em PRJ-11.

## 5. Observabilidade da própria ferramenta

Log estruturado por sessão (quem, receita, duração, quantidade de problemas) e, opcionalmente, um gancho de eventos (RFC-0012 §8). O módulo raiz não importa cliente de métricas.

Com o módulo `integrations/otel`, o gancho vira spans, métricas e logs do OpenTelemetry, enviados pelo SDK que a aplicação já configurou (ADR-0016; RFC-0014). A correlação entre perfil e trace grava rótulos de pprof a cada span selecionado; o custo dessa troca de rótulos está por medir `[não verificado]` e entra na tabela de §2 pela tarefa de custo da F4.
