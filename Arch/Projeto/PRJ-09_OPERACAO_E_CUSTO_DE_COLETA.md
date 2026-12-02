# PRJ-09 — Operação e custo de coleta

**Projeto GopherScope** · v0.1 (proposta) · 2026-11-22 · Origem: pedido do owner na thread do projeto

## 1. Custo parado

Com a biblioteca importada e nenhuma sessão ativa, o GopherScope não cria goroutine, não muda taxa de amostragem e não aloca além da própria instância. O perfil de heap do Go já é amostrado por padrão pelo runtime, independente da ferramenta (PRJ-12 §2 V2). A exceção é o flight recorder, quando ligado (ADR-0007).

## 2. Custo de cada perfil

A documentação oficial do Go não dá números de custo; ela só avisa que coletar perfil em produção pode afetar o desempenho e recomenda um perfil por vez (PRJ-12 §2 V11). Os valores abaixo foram medidos na tarefa de custo da F4 (BE-F4-005): mediana de três rodadas, cada perfil isolado com a sessão ativa durante 60 s, contra a linha de base da mesma carga sem sessão. O método, a máquina e os limites estão em `docs/overhead.md`. A máquina é de desenvolvimento (VM Linux sobre WSL2, 8 vCPUs visíveis): os números comparam perfis entre si e dão a ordem de grandeza, não garantem produção.

> **Leia isto antes da tabela.** A coluna **Δ CPU, sessão contínua** é um **pior caso artificial**: a ferramenta de medição repete a sessão sem parar durante 60 s. Para `heap`, `allocs`, `goroutine`, `goroutineleak`, `threadcreate` e `stuck` (perfis instantâneos, de poucos milissegundos), isso dá de 1 000 a 29 000 sessões por minuto e os +190 a +270 pontos de CPU. **Esse não é o custo de usar a ferramenta**: ninguém coleta milhares de sessões por minuto (o intervalo mínimo padrão é 60 s, §3). O número que estima o uso real é a coluna **CPU por sessão**, multiplicada pelas sessões que você de fato roda. Exemplo: uma sessão de `heap` por minuto custa 69 ms ÷ 60 000 ms ≈ **0,1 ponto de um núcleo**, e não +196. Δ p99 e heap pico também vêm da sessão contínua: o Δ p99 medido não vale para o uso real, que não foi medido.

Colunas medidas: **Δ CPU** é a CPU do processo com sessão menos a CPU sem sessão, em pontos de um núcleo, com a sessão ativa o tempo todo; **CPU por sessão** é a CPU que cada sessão adiciona (conta sobre o número de sessões da fase); **Δ p99** é a variação da latência de cauda da carga de referência; **Heap pico** é o maior `HeapInuse` da fase. Os perfis com janela (`cpu`, `block`, `mutex`, `trace`) rodaram sessões de 5 s, uma após a outra, ocupação de quase 100%; no padrão (janela de 30 s, intervalo de 60 s) a ocupação é menor.

| Perfil | Natureza do custo | Cuidado | Aviso na página | Δ CPU, sessão contínua (pontos) | CPU por sessão (ms) | Δ p99 | Heap pico com sessão (MB) |
|---|---|---|---|---|---|---|---|
| `cpu` | amostragem a 100 Hz durante a janela | janela padrão 30 s, máxima 120 s | não | +0,4 | 21 | +0,4% | 8,4 |
| `heap`, `allocs` | leitura de dado que o runtime já mantém | o retrato reflete o último GC concluído; a receita de vazamento pode forçar um GC antes de cada retrato | não | heap +196; allocs +190 | heap 69; allocs 96 | heap +69%; allocs +20% | heap 14,3; allocs 17,1 |
| `goroutine` | percorre todas as goroutines; para o mundo na sessão (medido em 2026-11-29, `docs/overhead/stw-goroutine.txt` e `docs/overhead.md` §7.2: 100 mil goroutines, 1,1 a 1,5 s por sessão; aviso da página acima de 100 mil mantido) | com centenas de milhares de goroutines o retrato fica caro | acima de 100 mil goroutines | +223 | 8 | +22% | 10,3 |
| `goroutineleak` | roda um ciclo de GC especial; no pior caso pode custar O(n²) passos em n goroutines | não coletar em sequência; a fonte sugere coleta periódica espaçada (PRJ-12 §2 V4) | sim | +268 | 9,5 | +16% | 6,4 |
| `threadcreate` | leitura de dado já mantido | nenhum | não | +269 | 5,5 | +36% | 9,6 |
| `block` | registra eventos de bloqueio enquanto a taxa está ligada | ligado só na janela; taxa padrão amostrada, não `1` | sim | +1,4 | 70 | +1% | 6,4 |
| `mutex` | registra eventos de contenção enquanto a fração está ligada | ligado só na janela | sim | +1,1 | 55 | +0,4% | 6,3 |
| `trace` | registra todo evento do escalonador; gera muito dado | janela padrão 5 s, máxima 30 s | sim | +3,3 (faixa de +3 a +10 entre rodadas) | 167 | +10% (faixa de 0% a +67%) | 11,6 |

**Estimativa de uso real (CPU por sessão × sessões por minuto ÷ 60 000, em pontos de um núcleo, uma sessão por minuto):** `heap` 0,12; `allocs` 0,16; `goroutine` 0,01; `goroutineleak` 0,02; `threadcreate` 0,01; `cpu` 0,04 (janela de 5 s; com 30 s o custo muda e não foi medido); `block` 0,12; `mutex` 0,09; `trace` 0,28. A conta supõe que o custo por sessão se mantém fora do ambiente de medição (carga em loopback, sessões seguidas, mesmo processo), o que não foi verificado; o custo por sessão sob sessão contínua pode estar inflado por disputa com a carga.

**Sobre o limiar de "5% de CPU":** decisão do owner (2026-11-29): o limite é lido em **pontos de um núcleo, sobre o uso real**. Medido em 2026-11-29 (`docs/overhead/uso-r1.json`, `uso-r2.json`, `uso-r3.json`; `docs/overhead.md` §7.1): o maior Δ de CPU é +4,53 pontos (`uso-trace`, r1), abaixo de 5 em todas as rodadas, mas dentro da deriva da própria rodada. O candidato de 10% de p99 é relativo: `uso-trace` o ultrapassa na r2 (+20,9%, dentro da deriva) e na r3 (+32,3%, sem deriva que o explique). A leitura relativa de CPU (B) não foi decidida. O p99 de 10% **não está cumprido** no `uso-trace` (r3, +32,3%, sem deriva que explique): será investigado numa tarefa nova da F5, antes da v1 (decisão do owner, 2026-11-29).

**Custo do `trace` no p99, medido com deriva controlada (BE-F5-010, 2026-12-01):** cinco rodadas aceitas de `uso-trace` (`docs/overhead/uso-trace-r1.json` a `r5`; deriva de p99 de 0,68% a 3,94%, nenhuma descartada; 90 s por segmento). A mediana do Δ p99 de `uso-trace` é **+1,9%** (1,63 ms sem sessão e 1,66 ms com), dentro do limite candidato de 10%: o aceite da tarefa foi cumprido sem decisão do owner. As rodadas por si só dão Δ p99 de −1,1% a +3,0%; o +32,3% da r3 de `docs/overhead.md` §7.1 não se reproduz. A causa com perfil (`docs/overhead.md` §7.4): o custo do `runtime/trace` ligado não foi confirmado; o custo da biblioteca é de cerca de 95 ms de CPU por sessão, na análise do trace (`tracex`), e não aparece como mudança de p99 além do ruído. O valor atípico da BE-F4-008 (2 719 ms na r1) não foi reproduzido e fica sem causa conhecida. A janela padrão de 5 s e o limite de R3 de RFC-0012 não mudaram.

**Custo de análise por megabyte:** medido em 2026-11-29 (`docs/overhead/large-analysis.txt`, `docs/overhead/large-trace.txt`, `docs/overhead.md` §7.3): perfil pprof sintético de 1,28 MB em ~370 ms por análise; traces gravados de 1,39 MB (~125 ms de `tracex.Summarize`) e 1,80 MB (~76 ms). O `.pprof` gravado de 1 MB ou mais continua sem fixture.

**Nota de 2026-12-02 (BE-F5-015) sobre o custo de análise por megabyte:** o `tracex.Summarize` ficou mais barato sem mudar o resumo (mesmos bytes de chave, golden de 16 traces sem diferença). Mediana de três execuções de 20 s, sem `-test.memprofilerate` no perfil de CPU: o trace de 1,39 MB (`serial.trace`) passou de 328,0 ms para 149,3 ms por operação (−54,5%), e o de 1,80 MB (`gcheavy.trace`), de 98,76 ms para 73,69 ms (−25,4%); as alocações caíram 92,3% e 94,4%. Os números de 2026-11-29 acima valem como registro histórico. O método e a correção estão em `docs/overhead.md` §7.5. A parcela de custo que sobra no `tracex` é a decodificação do leitor experimental (ADR-0007).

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

Com o módulo `integrations/otel`, o gancho vira spans, métricas e logs do OpenTelemetry, enviados pelo SDK que a aplicação já configurou (ADR-0016; RFC-0014). A correlação entre perfil e trace grava rótulos de pprof a cada span selecionado; o custo dessa troca de rótulos foi medido em BE-F4-005 (`BenchmarkSpanPlain` e `BenchmarkSpanLabeled`, em `integrations/otel`): cerca de 15,2 µs a mais por span raiz amostrado (15,7 µs contra 0,46 µs), com 12 alocações e 680 B a mais; ver `docs/overhead.md` §4.
