# Code Review — PR #99

**PR:** [docs: cria BE-F5-014 (tirar do p99 de rt.sched_latency as esperas do runtime e da coleta)](https://github.com/fsvxavier/gopherscope/pull/99)
**Merge:** `docs/BE-F5-014` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-01 17:52:30

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 5       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **7**.

---

## 🟡 Médio (2)

### [M1] Goroutine do runtime que já existia antes do trace tem a primeira espera pronta sem classificação e ela entra no histograma  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco 3: goroutines sem GoCreate no trace (GoStatus / GoStatusStack)
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-014.md:56 (Passo 4) · Arch/Plano/Backend/Tarefas/F5/BE-F5-014.md:36 (Passo 1a) · Arch/Plano/Backend/Tarefas/F5/BE-F5-014.md:47 (G10) · Arch/Plano/Backend/Tarefas/F5/BE-F5-014.md:28 (Lacuna, fato d)`

**📋 Descrição**

O Passo 4 classifica a goroutine na primeira transição que traz pilha, em fluxo. Para goroutine criada dentro do trace isso funciona: o GoCreate traz new_stack (conferido: events.go args new_g,new_stack,stack; event.go s.Stack = args[1]; traceruntime.go GoCreate chama tl.startPC(pc)). Para goroutine que já existia ao iniciar o trace (bgsweep, bgscavenge, forcegchelper, gcBgMarkWorker, o finalizador) não há GoCreate. O runtime emite GoStatus SEM pilha quando a goroutine aparece pela primeira vez na geração (runtime/traceevent.go:45, 'no stack'; traceruntime.go:493, emitUnblockStatus, 'GoWaiting, 0') e GoStatusStack só no fim da geração, para as goroutines ainda não vistas (runtime/trace.go:733-743). Portanto a sequência típica de uma goroutine do runtime parada é GoStatus(Waiting, sem pilha) -> GoUnblock (sem pilha na StateTransition) -> GoStart. A espera Runnable->Running desse primeiro despertar fecha antes de qualquer pilha, a goroutine fica 'sem classificação' e, pela regra da tarefa (G10), CONTA. Só depois, no primeiro GoBlock/GoStop com pilha, ela é classificada. A ferramenta do Go classifica depois do fato (internal/trace/summary.go:423-431 grava g.Name na primeira pilha; a decisão IsSystemGoroutine é no fim, summary.go:235), então a sonda do RFC (171->126 etc., 'toda goroutine teve pilha em alguma transição') mede uma classificação retroativa, diferente da regra em fluxo do Passo 4. O Passo 1(a) pede 'a classificação da regra do Passo 3', sem dizer qual das duas. A única espera acima de 10 ms dos dois oversub-fixed antigos foi de runtime.bgscavenge (RFC-0008 §10.1), justamente uma goroutine que existe antes do trace.

**💥 Impacto**

Sobra uma espera por goroutine do runtime preexistente por trace (cerca de GOMAXPROCS + 5: gcBgMarkWorker, bgsweep, bgscavenge, forcegchelper, finalizador). Em sessão curta ou pouco ativa, 1 ou 2 dessas esperas lentas entre 100 amostras ainda disparam R2, que é o M3 que a tarefa quer fechar. O N medido na implementação fica diferente do N da sonda (126/128), e a margem sobre rt.sched_min_samples = 100 é pequena. O gate 30 de 30 do Passo 9 pega o problema só depois da implementação inteira (a tarefa para e volta ao orquestrador, O3).

**🔁 Como reproduzir**

Montar no teste do Passo 2 a sequência de bgscavenge: GoStatus (Undetermined->Waiting, sem pilha) em 0, GoUnblock (Waiting->Runnable) em 5, GoStart (Runnable->Running) em 5+20 ms, depois GoBlock com pilha [..., runtime.bgscavenge]. Com a regra em fluxo, a espera de 20 ms entra em RunnableWait. Com a classificação retroativa, não entra.

**✅ Exemplo de correção**

```
Reter a espera sem classificação e decidir quando a classificação chegar. Em accumulator: pending map[GoID]time.Duration limitado por maxEntries (uma espera pendente por goroutine; excedente conta direto). No ramo to==GoRunning, se a goroutine não está classificada, guardar d em pending e não somar. Na primeira transição com pilha da goroutine: se for do runtime, descartar pending[id]; se for do programa, somar pending[id] em RunnableWait. No summary() final, somar o que sobrou em pending (não classificada conta). Alternativa mínima: aceitar o vazamento, mas então o Passo 1(a) deve medir com a regra EM FLUXO e a Lacuna e §10.1 devem dizer que a primeira espera de goroutine preexistente conta.
```

**🧪 Testes de regressão**

TestRunnableWaitProgramOnly: caso G14 (GoStatus sem pilha, GoUnblock, GoStart lento, depois GoBlock com raiz runtime.bgscavenge) => fora; caso G15 (mesma sequência, depois pilha com raiz main.work) => conta, com Total certo; caso G16 (nunca ganha pilha) => conta no summary final.

**🔎 Validação**

Leitura da fonte: golang.org/x/exp/trace@v0.0.0-20261124000051-d6646c509b6d event.go:1060-1100 (StateTransition) e runtime do Go 1.27.4 (traceevent.go:45, traceruntime.go:486-493, trace.go:484-543 e 733-743, internal/trace/summary.go:423-431). Não executei a sonda nem a regra em fluxo sobre os 12 traces.

---

### [M2] Mapa com a classificação de toda goroutine, limitado a 4096, enche em serviço com muitas goroutines e deixa as do runtime sem classificação  ·  🟡 Médio · P2

- **Estado:** Latente
- **Origem:** Foco 2 e 3: limite de memória da tabela de goroutines (RFC-0008 §3, §5 R5)
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-014.md:56 (Passo 4) · Arch/Plano/Backend/Tarefas/F5/BE-F5-014.md:55 (TestGoroutineTableBounded) · tracex/summary.go:29 (maxEntries)`

**📋 Descrição**

O Passo 4 guarda no mapa a classificação de TODA goroutine vista (do programa e do runtime), com teto maxEntries = 4096, e as excedentes 'ficam não classificadas e contam'. Um serviço Go real tem facilmente mais de 4096 goroutines vivas. As do programa chegam primeiro e enchem o mapa; as do runtime classificadas depois (ou criadas depois, como a do leitor do trace e a do traceAdvancer) caem fora do mapa e voltam ao histograma, que é o defeito que a tarefa corrige. O Warning passa a disparar em todo serviço grande. Como 'goroutine do programa' é o padrão para quem não está no mapa, não há motivo para guardar o programa.

**💥 Impacto**

Em serviço com mais de 4096 goroutines, o filtro por goroutine perde parte do efeito justamente onde o p99 de espera pronta é mais sensível, e a sessão ganha aviso permanente de tabela cheia. Não aparece nas cobaias (poucas dezenas de goroutines), então a prova do Passo 9 não pega.

**🔁 Como reproduzir**

Teste com 5000 goroutines do programa criadas com new_stack [main.w] e, depois, uma goroutine runtime.bgscavenge com espera de 30 ms: a do runtime entra no histograma e o Warning acusa o mapa cheio.

**✅ Exemplo de correção**

```
Guardar só o conjunto das goroutines do runtime: systemG map[GoID]struct{}, que tem tamanho da ordem de GOMAXPROCS + 10. Ausente significa programa (mesmo resultado de 'não classificada conta'). Primeira pilha vale: classificar uma vez por goroutine usando um segundo conjunto pequeno só de IDs ainda não decididos, ou, mais simples, decidir a cada transição com pilha (a raiz é imutável, então o resultado é o mesmo, e o G12 passa). Apagar em GoNotExist. O maxEntries do conjunto continua como proteção, e o Warning só dispara se o conjunto do runtime encher.
```

**🧪 Testes de regressão**

TestGoroutineTableBounded: 5000 goroutines do programa e depois uma do runtime com espera lenta => a do runtime sai do histograma; len(systemG) <= maxEntries; sem Warning. Teste de memória constante dos dois constmem_*_test.go cobrindo o conjunto.

**🔎 Validação**

Leitura do plano e de tracex/summary.go:29 (maxEntries compartilhado por todas as tabelas). Não rodei serviço com mais de 4096 goroutines.

---

## 🔵 Baixo (5)

### [B1] Passo 1(a) manda usar 'a classificação da regra do Passo 3', que é o passo de rodar e ver falhar; a regra está no Passo 4  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco 1: modelo e coerência dos passos
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-014.md:36`

**📋 Descrição**

O Passo 3 é 'Rodar e ver falhar'; a regra de classificação é descrita no Passo 4 (e no Passo 7, para o registro). O agente que executa o Passo 1 não tem a regra implementada e a referência o leva ao passo errado.

**💥 Impacto**

Ambiguidade sobre qual regra a sonda aplica (ver M1: em fluxo ou retroativa).

**🔁 Como reproduzir**

Ler a linha 36 e comparar com as linhas 55 e 56.

**✅ Exemplo de correção**

```
Trocar 'regra do Passo 3' por 'regra do Passo 4, em fluxo (primeira pilha vista da goroutine, sem olhar o resto do trace)'.
```

**🧪 Testes de regressão**

Não se aplica (texto). check_tarefas.py continua verde.

**🔎 Validação**

Leitura do arquivo da tarefa.

---

### [B2] Comandos do Passo 1(b) e (c) rodam na raiz, mas TestFixedClean e TestProblemFound estão no módulo aninhado do exemplo; o pipe em tail esconde o código de saída  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco 1: passos executáveis e verificáveis
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-014.md:36 · Arch/Plano/Backend/Tarefas/F5/BE-F5-014.md:68-70`

**📋 Descrição**

examples/problem-rt-sched-latency tem go.mod próprio (conferido: go.mod e go.sum na pasta). O Passo 1(b) roda 'go test ... -run ^TestFixedClean$ -v ./...' sem entrar na pasta; na raiz o './...' não inclui o módulo aninhado e o comando não executa o teste. A seção Verificação faz o cd correto, o Passo 1 não. Além disso, '| tail -20' dentro do for descarta o status do go test.

**💥 Impacto**

A linha de base do Passo 1 pode sair vazia ou sem distinguir falha de teste de achado, e o placar 'cerca de 8 de 30' vira contagem manual.

**🔁 Como reproduzir**

Na raiz do worktree, rodar o comando do Passo 1(b): 'no packages to test' ou pacote não encontrado para o teste.

**✅ Exemplo de correção**

```
Prefixar com '(cd examples/problem-rt-sched-latency && for i in $(seq 30); do go test -race -timeout 30s -count=1 -run ^TestFixedClean$ -v ./... > run-$i.log 2>&1; echo "$i $?"; done)' e extrair N, p99 e o achado dos logs.
```

**🧪 Testes de regressão**

Não se aplica (texto).

**🔎 Validação**

ls da pasta do exemplo (go.mod presente) e leitura da linha 36.

---

### [B3] '[não verificado]' da profundidade da pilha do trace pode ser fechado: o padrão é 128 quadros, e o teste G11 não cobre pilha truncada  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco 2: conferência de fatos na fonte
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-014.md:28 (Lacuna, [não verificado]) · Arch/Plano/Backend/Tarefas/F5/BE-F5-014.md:48 (G11)`

**📋 Descrição**

A pilha do trace usa o buffer m.profStack (runtime/tracestack.go:33), dimensionado por GODEBUG profstackdepth, padrão 128 (runtime/runtime1.go:379). Pilha mais funda perde os quadros do lado da raiz, e o 'quadro raiz' passa a ser um quadro do meio. O G11 usa 20 quadros, abaixo do limite, e não exercita isso.

**💥 Impacto**

Goroutine do programa com recursão funda pode ter raiz espúria. Só vira erro se a raiz espúria for runtime.* fora das exceções, o que é improvável; o erro é para o lado seguro (conta). Documentar evita a dúvida.

**🔁 Como reproduzir**

Não se aplica em teste unitário; é propriedade do runtime.

**✅ Exemplo de correção**

```
Registrar na Lacuna e em §10.1: 'pilha truncada em 128 quadros (profstackdepth), a raiz pode não ser a função de entrada; a classificação erra para o lado do programa'. Manter [não verificado] só para o nome do leitor do trace em outras versões.
```

**🧪 Testes de regressão**

Opcional: caso G11b com 130 quadros, raiz espúria de usuário => conta.

**🔎 Validação**

Leitura de runtime1.go:379 e tracestack.go:33 (Go 1.27.4). Não testei empiricamente a truncagem no trace.

---

### [B4] Critérios de aceite do bloco de next_steps/F5.md não trazem o ramo de --cpus 1 (O4) nem a invalidação por not_evaluated (O3), que estão só no arquivo da tarefa  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco 4: decisões O1 a O5 refletidas no Aceite
- **Área:** `Arch/Plano/Backend/next_steps/F5.md:186 (Critérios de aceite) · Arch/Plano/Backend/next_steps/F5.md:183 (Especificação 6)`

**📋 Descrição**

No arquivo da tarefa O1 a O5 estão nos passos, na Lacuna e no Aceite. No bloco de F5.md, 'placar em Docker registrado (2 e 4 sem achado no -fixed)' não diz que --cpus 1 com achado é registro e não falha (O4), e o ramo 'correção antiga em not_evaluated invalida a prova' (O3) só aparece pelo ponteiro 'ramos no arquivo da tarefa'. AGENTS.md §1.6 diz que, se arquivo e bloco divergirem, vale o bloco.

**💥 Impacto**

Um revisor que leia só o bloco pode reprovar um registro de --cpus 1 que o owner já aceitou.

**🔁 Como reproduzir**

Comparar F5.md:186 com BE-F5-014.md:61 e :34.

**✅ Exemplo de correção**

```
Acrescentar ao critério do bloco: '--cpus 1 com achado no -fixed fica registrado, sem falha (O4); not_evaluated na correção antiga invalida a prova (O3)'.
```

**🧪 Testes de regressão**

check_tarefas.py (já verde) e leitura cruzada.

**🔎 Validação**

Leitura dos dois textos.

---

### [B5] runtime.runFinalizers e runtime.runCleanups contam como do programa, embora a sonda os liste como goroutines de sistema nos traces gravados  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco 2: exceções do runtime (isSystemGoroutine)
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-014.md:28 (fato d) · Arch/Plano/Backend/Tarefas/F5/BE-F5-014.md:56 (Passo 4)`

**📋 Descrição**

Conferido: runtime.isSystemGoroutine (traceback.go:1490-1520) devolve false para runtime.main, corostart e handleAsyncEvent, e para runFinalizers e runCleanups só no modo fixed; no modo dinâmico depende de estar ou não chamando código de usuário. internal/trace.IsSystemGoroutine (summary.go:694-699) NÃO tem essas exceções (só runtime.main). A tarefa adota o modo fixed, o que é defensável, mas o fato (d) lista runFinalizers e runCleanups entre as goroutines de sistema vistas, e a espera delas entra no histograma mesmo quando o código de usuário não roda.

**💥 Impacto**

Espera lenta do finalizador após um GC pesado ainda entra no p99. Efeito pequeno; a decisão fica a registrar com o motivo.

**🔁 Como reproduzir**

Caso G7/G8 do Passo 2 já fixa o comportamento atual.

**✅ Exemplo de correção**

```
Registrar em §10.1 que runFinalizers e runCleanups contam por rodarem código de usuário (finalizadores) e que isso é diferente da ferramenta do Go. Se o owner preferir tirá-los, mover os dois para a lista de runtime.
```

**🧪 Testes de regressão**

G7 e G8 já existem; ajustar o esperado se a decisão mudar.

**🔎 Validação**

Leitura de traceback.go:1490-1520 e summary.go:694-699.

---


## ❌ Descartados (falsos-positivos)

### [D1] StateTransition.Stack do GoCreate seria a pilha do criador

- **Área:** `golang.org/x/exp/trace event.go:1060-1066`

**Motivo:** REFUTADO: é args[1] = new_stack, uma pilha de um quadro com a função de entrada (runtime tl.startPC); Event.Stack() usa StackIDs[0] = o argumento 'stack', do criador. A Lacuna está certa.

---

### [D2] Contagens (74 tarefas, 133 pd) inconsistentes

- **Área:** `roadmap.md:31 · next_steps.md:4 · PRD*.md · README*.md`

**Motivo:** REFUTADO: soma da coluna de estimativa = 133, 74 linhas, fases 14,5+37+24+21,5+13+23 = 133; nenhuma ocorrência restante de 73 ou 131; BE-F5-011 depende de BE-F5-014; check_order e check_tarefas verdes.

---

### [D3] Eventos que trazem pilha listados errado

- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-014.md:28`

**Motivo:** REFUTADO: GoStop, GoBlock, GoSyscallBegin e GoStatus/GoStatusStack recebem e.Stack() (event.go:1075-1100); GoCreateBlocked também traz new_stack (não citado, sem efeito na regra); GoUnblock e GoStart não trazem.

---

### [D4] Passo 5 não falha antes da implementação

- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-014.md:57`

**Motivo:** REFUTADO como defeito: o oversub-fixed gravado já é do ramo A e a tarefa diz expressamente que fica verde antes do Passo 4; a prova vermelho/verde está no placar de 30 execuções do Passo 1 e do Passo 9.

---


## Veredito e conferências (AGENTS.md §5)

- **Veredito: aprovado com ressalvas.** Sem achado Crítico ou Alto. M1 e M2 mudam a regra do Passo 4 e devem ser tratados antes da execução da tarefa (ou registrados em §10.1 como limitação aceita).
- **PR / branch / commit:** #99, `docs/BE-F5-014`, `1e17f2b`; tarefa BE-F5-014 (só acervo).
- **Validadores do acervo:** `make acervo-check` verde (check_ids: 65 IDs, 191 arquivos; check_order: 74 tarefas, 73 dependências; check_tarefas: 74/74).
- **Contagens:** 74 tarefas e 133 pd em roadmap.md, next_steps.md, PRD*.md e README*.md; soma da coluna de estimativa 133; BE-F5-011 depende de BE-F5-014.
- **Fontes conferidas:** `golang.org/x/exp/trace` v0.0.0-20261124000051-d6646c509b6d (`event.go`, `internal/tracev2/events.go`); Go 1.27.4 (`runtime/traceevent.go`, `traceruntime.go`, `trace.go`, `tracestack.go`, `traceback.go` isSystemGoroutine, `runtime1.go` profstackdepth, `internal/trace/summary.go`).
- **Não conferido:** os números da sonda (171 -> 126 etc.) não foram reproduzidos; nome do leitor do trace em outras versões do Go; comportamento empírico da pilha truncada; testes, lint e cobertura não se aplicam (PR sem código Go).
- **Documentação do código (§7):** não se aplica, sem `.go` alterado.
- **Skills aplicadas:** `/anti-hallucination` (conferência na fonte, declaração do que não foi conferido); `.claude/skills/pr-review/SKILL.md` (passos 0 a 8, findings.json, build_report.py, --comment); `.claude/skills/go-pprof-profiling/SKILL.md` (só como referência: flat/cum e aviso de amostragem; não trata de execution trace, então a semântica foi conferida na fonte).
