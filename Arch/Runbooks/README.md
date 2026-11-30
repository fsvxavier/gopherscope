# Guias de diagnóstico do GopherScope

**Última revisão:** 2026-11-22

Esta pasta guarda os guias de diagnóstico: **um arquivo por problema do catálogo** (PRJ-04 §3), com o passo a passo para confirmar, conter, corrigir e verificar. Cada cartão de problema no relatório aponta para o guia correspondente (DER-02 §3, campo `runbook`). Este README é o índice e descreve as regras comuns.

No projeto de origem deste modelo, um runbook responde a um alerta de monitoração. Aqui ele responde a um **problema encontrado pelo GopherScope** (ADR-0014 item 5).

## 1. Para que servem

Um guia existe para que a pessoa que recebeu o relatório resolva o problema sem precisar ser especialista em profiling. Cada guia:

- parte de um gatilho concreto: o código do problema no relatório, ou o sintoma em produção;
- traz passos numerados de diagnóstico, dizendo o que olhar no relatório e no código;
- separa **mitigação imediata** (parar o dano) de **resolução** (corrigir a causa);
- diz como saber que acabou: qual receita rodar de novo e o que esperar;
- cita a fonte de cada fato pelo ID do acervo.

Guia não decide arquitetura nem cria regra de detecção. Se divergir do RFC que cita, vale o RFC (`ADR > RFC > DER > Projeto > Plano`) e a divergência é defeito do guia.

Regras que valem em todo guia:

- Exemplos de código são curtos, mostram antes e depois, e usam só a biblioteca padrão. São a única exceção à regra de não ter código de aplicação no acervo (`Arch/README.md`, restrições).
- Nenhum nome de cliente, de serviço real nem dado pessoal.
- Mudança de configuração do runtime (`GOGC`, `GOMEMLIMIT`, `GOMAXPROCS`) é sempre mitigação, nunca resolução, e pede medição antes e depois.

## 2. Propriedade

Pasta única, `Arch/Runbooks/Backend/`, do mesmo dono do restante do acervo. Não há subpasta de frontend (ADR-0014).

## 3. Do problema ao guia

O detector emite o código; o catálogo liga o código ao guia (PRJ-04 §3, coluna Runbook); a página mostra o link. O nome do arquivo é o identificador, sem extensão.

Um teste do repositório confere que todo código do catálogo tem guia e que todo guia cita um código existente (tarefa BE-F2-008).

## 4. Severidades

As do relatório, definidas em PRJ-04 §2. O guia não redefine severidade; a seção "Impacto" explica a consequência.

## 5. Fluxo geral

1. **Guardar a evidência.** Exporte o relatório antes de reiniciar o processo: as sessões vivem em memória (RFC-0012 §5 R6).
2. **Conferir a confiança.** `high` é prova; `medium` e `low` pedem a confirmação descrita no guia.
3. **Mitigar**, se há dano em curso.
4. **Corrigir** a causa.
5. **Verificar** com a mesma receita e a mesma carga, e comparar as duas sessões (RFC-0010 §5 R8).

## 6. Quando o detector erra

Falso positivo, falso negativo ou linha errada é defeito do produto. Registre uma issue no repositório com: código do problema, versão do Go, o JSON do relatório e, se possível, o perfil bruto. A correção entra como tarefa e ganha um programa-cobaia que reproduz o caso (PRJ-08 §3).

## 7. Modelo obrigatório

Todo guia tem exatamente estas seções, nesta ordem:

<!-- check-ids:off -->
```
# <Título> (`<código>`)
**Problema:** PRJ-04/<ID> · **Detector:** RFC-NNNN §5 Rn · **Receita de coleta:** `<receita>`
## 1. Quando usar
## 2. Impacto
## 3. Diagnóstico
## 4. Mitigação imediata
## 5. Resolução
## 6. Verificação
## 7. Comunicação
## 8. Pós-incidente
## 9. Referências
```
<!-- check-ids:on -->

## 8. Índice

| Guia | Código | Problema | Catálogo |
|---|---|---|---|
| [`cpu-hot-path`](Backend/cpu-hot-path.md) | `cpu.hot_path` | Função quente | PRJ-04/P-CPU-01 |
| [`cpu-serialization`](Backend/cpu-serialization.md) | `cpu.serialization` | Serialização ou parsing caro | PRJ-04/P-CPU-02 |
| [`cpu-regex-compile`](Backend/cpu-regex-compile.md) | `cpu.regex_compile` | Regex compilada a cada requisição | PRJ-04/P-CPU-03 |
| [`cpu-gc-pressure`](Backend/cpu-gc-pressure.md) | `cpu.gc_pressure` | Pressão do coletor de lixo | PRJ-04/P-CPU-04 |
| [`cpu-logging`](Backend/cpu-logging.md) | `cpu.logging` | Log em caminho crítico | PRJ-04/P-CPU-05 |
| [`cpu-busy-loop`](Backend/cpu-busy-loop.md) | `cpu.busy_loop` | Laço sem bloqueio | PRJ-04/P-CPU-06 |
| [`mem-leak`](Backend/mem-leak.md) | `mem.leak` | Vazamento de memória | PRJ-04/P-MEM-01 |
| [`mem-alloc-churn`](Backend/mem-alloc-churn.md) | `mem.alloc_churn` | Alocações excessivas | PRJ-04/P-MEM-02 |
| [`mem-read-all`](Backend/mem-read-all.md) | `mem.read_all` | Leitura inteira em memória | PRJ-04/P-MEM-03 |
| [`mem-heap-escape`](Backend/mem-heap-escape.md) | `mem.heap_escape` | Escape desnecessário para o heap | PRJ-04/P-MEM-04 |
| [`mem-string-concat`](Backend/mem-string-concat.md) | `mem.string_concat` | Concatenação de strings em laço | PRJ-04/P-MEM-05 |
| [`conc-goroutine-leak`](Backend/conc-goroutine-leak.md) | `conc.goroutine_leak` | Vazamento de goroutine | PRJ-04/P-CON-01 |
| [`conc-deadlock`](Backend/conc-deadlock.md) | `conc.deadlock` | Deadlock ou travamento parcial | PRJ-04/P-CON-02 |
| [`conc-mutex-contention`](Backend/conc-mutex-contention.md) | `conc.mutex_contention` | Contenção de mutex | PRJ-04/P-CON-03 |
| [`conc-channel-block`](Backend/conc-channel-block.md) | `conc.channel_block` | Bloqueio em channel | PRJ-04/P-CON-04 |
| [`conc-low-parallelism`](Backend/conc-low-parallelism.md) | `conc.low_parallelism` | Falta de paralelismo | PRJ-04/P-CON-05 |
| [`conc-thread-creation`](Backend/conc-thread-creation.md) | `conc.thread_creation` | Criação excessiva de threads | PRJ-04/P-CON-06 |
| [`io-slow-external-call`](Backend/io-slow-external-call.md) | `io.slow_external_call` | Chamada externa lenta | PRJ-04/P-IO-01 |
| [`io-conn-pool`](Backend/io-conn-pool.md) | `io.conn_pool_starvation` | Pool de conexões mal dimensionado | PRJ-04/P-IO-02 |
| [`io-n-plus-one`](Backend/io-n-plus-one.md) | `io.n_plus_one` | N+1 de consultas | PRJ-04/P-IO-03 |
| [`rt-gc-latency`](Backend/rt-gc-latency.md) | `rt.gc_latency` | Latência de GC | PRJ-04/P-RT-01 |
| [`rt-sched-latency`](Backend/rt-sched-latency.md) | `rt.sched_latency` | Latência de escalonador | PRJ-04/P-RT-02 |

## 9. Manutenção

Guia novo nasce junto com o detector, na mesma tarefa. Mudança de limiar padrão ou de regra no RFC obriga a reler o guia correspondente.

### 9.1 Conferência dos guias (`make rbcheck`)

`tools/rbcheck` confere o acervo de guias a cada CI (BE-F2-008):

- **um para um:** todo código de `report/catalog/pt-BR.json` (sem subtipos) tem o arquivo `<código com . e _ trocados por ->.md` nesta pasta, e todo `.md` daqui (exceto este README) corresponde a um código. Falha com `<código>: guia ausente` ou `<arquivo>: sem código no catálogo`.
- **Blocos de código:** um bloco ```` ```go ```` que começa com `package` é compilado com `go build` num módulo temporário, que só pode importar a biblioteca padrão. Um trecho sem `package` passa só pela análise sintática de `go/format` (o mesmo de `gofmt -e`), porque antes e depois não são programas completos.
- **Pular um bloco:** a linha `<!-- rbcheck:skip -->` logo acima da cerca tira o bloco da conferência. Use só quando o exemplo for ilustrativo e não puder compilar, e explique o motivo no texto.
- Cada erro sai como `<guia>:<linha>: <mensagem>`, com a linha do guia.

## 10. Pendências do acervo que afetam os guias

- Os exemplos de código são conferidos pelo `make rbcheck` (§9.1), no CI. O catálogo de textos (BE-F0-009) resume cada guia; mudança no guia que altere o diagnóstico ou a correção atualiza o catálogo na mesma tarefa.
- Valores padrão de limiar citados nos guias são os propostos nos RFCs e mudam com a calibração da F4.

## 11. Referências

PRJ-04; PRJ-08 §3, §7; RFC-0004 a RFC-0008; RFC-0010; RFC-0015 (o texto do catálogo resume o "O que é" e o "Como corrigir" de cada guia); ADR-0014.
