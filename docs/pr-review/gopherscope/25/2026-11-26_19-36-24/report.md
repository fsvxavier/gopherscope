# Code Review — PR #25

**PR:** [BE-F1-013: detectores conc.mutex_contention e conc.channel_block](https://github.com/fsvxavier/gopherscope/pull/25)
**Merge:** `feat/BE-F1-013` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 19:36:24

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 3       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **7**.

---

## 🟡 Médio (3)

### [M1] detector.Merge funde o info runtime_lock no achado de mutex do mesmo local e apaga o subtipo  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco de revisão (R4 runtime) / ponto 3 do owner
- **Área:** `detector/merge.go:17-41 · detector/conc/mutex.go:123-143`

**📋 Descrição**

Merge (e portanto detector.Run) usa a chave código+Location, sem Subtype. O achado info conc.mutex_contention/runtime_lock, emitido por runtimeLockFindings, tem o mesmo Code e, quando o quadro do usuário da pilha do runtime é a linha do Unlock já acusada, o mesmo Location do achado de mutex. Merge mantém os campos do primeiro (subtipo vazio, severidade medium) e anexa a evidência do segundo.

**💥 Impacto**

A nota 'contenção em lock interno do runtime' some do relatório, e o achado do usuário ganha uma segunda evidência delay (9 s) que não é espera em lock do usuário; um leitor soma 8 s + 9 s ou acha que o mutex do usuário tem 17 s. TestRuntimeLockInfo não pega: só testa o runtime_lock sozinho. A PR já cita a lacuna ('pode apagar'); a reprodução abaixo confirma que ocorre dentro de detector.Run.

**🔁 Como reproduzir**

Teste temporário (go test -overlay, no scratchpad) em package conc: mutexWindow(t, 10s, nil, unlockAt("Put",42,400,8e9), runtime lock em cacheFrame("Put",42) com delay 9e9) e runContention. Saída: 'BEFORE MERGE: 1 findings sub="" sev=medium'; evidência = delay 8e9 (Note Unlock), wait_ratio, contentions, avg_wait e delay 9e9 (Note 'contention in a runtime lock'). Com a ordem invertida na entrada de Merge o resultado é o mesmo (1 achado, subtipo vazio).

**✅ Exemplo de correção**

```
Opção A (preferida, local do pacote): em runtimeLockFindings, não emitir o info quando já existe achado de mutex no mesmo Location, e nesse caso acrescentar ao achado do usuário uma única evidência com Metric 'runtime_lock_delay' e Note própria. Opção B (detector/merge.go, fora desta tarefa): incluir o Subtype na chave só quando um dos lados for Severity info; NÃO incluir Subtype sempre, porque a fusão R1+R2 do goroutine_leak (RFC-0003 §5 R9) depende de unir subtipos diferentes no mesmo local.
```

**🧪 Testes de regressão**

TestRuntimeLockSameSite: Unlock de Put:42 com 8e9 e runtime lock em Put:42 com 9e9 passando por detector.Run; afirmar que não há evidência delay de 9e9 sem Metric/Note de runtime e que o subtipo runtime_lock não se perde (ou que o achado de mutex carrega a evidência própria).

**🔎 Validação**

Reproduzido empiricamente (probe TestProbeMerge).

---

### [M2] O texto humano do mutex não diz que a linha é a do Unlock; o aviso só vive em Evidence.Note, que nenhum renderizador usa  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco de revisão 1 (R4, ADR-0005 §8) / ponto 2 do owner
- **Área:** `detector/conc/mutex.go:36,99 · report/catalog/pt-BR.json:32-36 · report/catalog/en-US.json`

**📋 Descrição**

RFC-0006 §5 R4 diz 'O texto do problema diz que a linha é a do Unlock e que a seção crítica termina ali'. O detector põe a frase em Evidence[0].Note, mas o catálogo (title/why/fix) não a usa: report.RenderText não referencia Note, e grep por '.Note' em report/ e render/ só acha o campo de report/finding.go:164 (json 'note,omitempty'). O texto renderizado (abaixo) não contém 'Unlock' em pt-BR nem em en-US. A PR registra só a lacuna dos subtipos (§10.1 item 8), não esta.

**💥 Impacto**

A pessoa lê 'Este ponto do código acumula espera por lock de 80% da janela', e vai procurar o Lock/o código lento na linha apontada, que é onde a seção crítica termina. É exatamente o erro que o Foco de revisão quer evitar. O guia conc-mutex-contention.md diz certo (passo 1), mas só quem abre o guia vê.

**🔁 Como reproduzir**

TestProbeRender (overlay): report.RenderText do achado de mutex em pt-BR e en-US; checagem 'Unlock' no título+why+fix: false nas duas línguas.

**✅ Exemplo de correção**

```
Editar a entrada conc.mutex_contention de pt-BR.json e en-US.json (arquivos fora de Arquivos:, então decisão do owner/RFC-0015 §10.1): no why, depois da primeira frase, acrescentar 'A linha mostrada é a do Unlock: a seção crítica termina aqui; o Lock correspondente está acima.' / 'The line shown is the Unlock: the critical section ends here; the matching Lock is above it.' Alternativa sem tocar o catálogo: renderizar Evidence.Note no HTML/CSV quando Note != ''.
```

**🧪 Testes de regressão**

Golden de texto em report/testdata/text/subtypes (padrão de TestSubtypeGolden) que afirma 'Unlock' no why nas duas línguas e nas três confianças.

**🔎 Validação**

Texto renderizado colado na seção 'Texto humanizado' do relatório.

---

### [M3] Sem delta de block/mutex: 'não avaliado' diverge de RFC-0006 §6 (avaliar com confiança rebaixada); decisão do owner pendente  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Ponto 1 do owner
- **Área:** `detector/conc/mutex.go:72-76 · detector/conc/chanblock.go:64-68 · Arch/RFC/RFC-0006:81`

**📋 Descrição**

§6 manda avaliar block e mutex sem delta com confiança rebaixada. A PR devolve NotEvaluated e registra 'furo do acervo' no §10.1 item 3, com a razão de não ter denominador. O denominador existe: analysis.Meta já traz Uptime (bundle.go:38), que o teste ao vivo chega a preencher (Uptime: time.Hour). Um retrato acumulado de mutex/block cobre do instante em que a taxa foi ligada até TakenAt, no máximo Uptime.

**💥 Impacto**

Quem liga SetMutexProfileFraction na subida e coleta com um único retrato (caso comum do CLI com um arquivo .pprof, ou da biblioteca com sessão curta sem par) nunca vê contenção: o relatório diz 'não avaliado', e a contenção histórica fica invisível. Não é zero silencioso, então o Foco de revisão 3 está cumprido; a divergência é de cobertura.

**🔁 Como reproduzir**

go test com Bundle de um só retrato de mutex (probe TestProbeNoDelta): NotEvaluated 'mutex delta not available', com Meta.Uptime = 1h disponível no mesmo Bundle.

**✅ Exemplo de correção**

```
Forma proposta: se não há Delta mas há View(kind) e Meta().Uptime > 0, avaliar com W = Uptime, razão = delay/Uptime, confiança forçada a low (uma etapa abaixo da regra, texto 'Há indício de ... confira no código'), severidade no máximo low, e Evidence com Note 'acumulado desde o início do processo; sem par de retratos' e WindowNS = Uptime. A conta é conservadora para o falso positivo: se a taxa foi ligada depois da subida, a razão real é maior que a medida, então um disparo não é artefato do denominador; o risco é diluição (perde detecção), aceitável para low. Uptime == 0 continua NotEvaluable com o motivo atual. Subtipo opcional 'cumulative' para o catálogo dar texto próprio. Registrar em RFC-0006 §10.1 substituindo o item 3 e atualizar §6.
```

**🧪 Testes de regressão**

TestMutexCumulativeLow: um retrato com delay 8e9, Uptime 10 s => achado low, WindowNS 10e9; Uptime 0 => NotEvaluated; idem para block (envio) e TestRecvCumulative.

**🔎 Validação**

Leitura de analysis/bundle.go:31-40,147-168 e do probe.

---

## 🔵 Baixo (4)

### [B1] Achado channel_block/recv da própria cobaia (harness) aparece na coleta ao vivo no limiar, escondido por filtro de função  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Ponto 4 do owner
- **Área:** `internal/conclive/contention_integration_test.go:24,42 · internal/testprog/harness.go:163`

**📋 Descrição**

Na primeira de três rodadas do probe, a coleta de 'mutex-hot' (corrigido e defeituoso) e de 'chan-unbuffered' devolveu um conc.channel_block/recv em internal/testprog/harness.go:163 (Collect.func6, goroutine do harness bloqueada em chanrecv1) com delay ~1,6 s sobre DeltaSpan de 1,5 s, razão ~1,05, acima de 1,0. Nas duas rodadas seguintes não apareceu (0 achados na versão corrigida). Os testes passam porque AssertNoFinding só olha InFunc(..., "mutexhot.fixed") e AssertFinding só olha a linha marcada.

**💥 Impacto**

Hoje nenhum teste falha por isso (0 falhas em 5 rodadas). O risco é futuro: quem trocar o filtro por 'nenhum achado' terá flake dependente de carga. Em produção não ocorre, pois quadros do GopherScope não são código do usuário.

**🔁 Como reproduzir**

go test -tags=integration -overlay=<probe> -run TestProbeAll -v ./internal/conclive/ (3 rodadas); a 1ª mostra o achado extra do harness.

**✅ Exemplo de correção**

```
Excluir do conjunto a pilha do harness (por exemplo, filtrar por Location.File fora de internal/testprog/harness.go em Run) e afirmar 'nenhum achado' na versão corrigida; ou registrar em comentário de Run que o filtro por função existe por esse motivo.
```

**🧪 Testes de regressão**

Rodar TestMutexHotLive/TestChanUnbufferedLive 20 vezes com `stress` de CPU em paralelo.

**🔎 Validação**

Saída do probe nas três rodadas.

---

### [B2] Evidência 'waiter' é copiada para todo achado de mutex do mesmo pacote  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Revisão do código
- **Área:** `detector/conc/mutex.go:106,160`

**📋 Descrição**

waitersOf agrupa por pacote e Detect faz ev = append(ev, waiters[s.Location.Package]...) em cada achado de mutex. Dois Unlock no mesmo pacote com um único bloco de esperas em Lock recebem as mesmas evidências 'waiter', o que atribui a espera inteira a cada local. O §10.1 item 7 documenta a regra de pacote, mas não essa duplicação.

**💥 Impacto**

Pesos de espera duplicados na leitura de achados de locks diferentes do mesmo pacote.

**🔁 Como reproduzir**

Dois samples de Unlock em c.(*Cache).Put e c.(*Cache).Del acima do limiar e um waiter em c.(*Cache).Get: os dois achados trazem o mesmo waiter.

**✅ Exemplo de correção**

```
Atribuir cada waiter a um só achado (o de maior delay do pacote) ou rotular a Note com 'por pacote'.
```

**🧪 Testes de regressão**

TestWaitersNotDuplicated.

**🔎 Validação**

Leitura do código.

---

### [B3] Regra de channel (e info runtime_lock) devolve zero achados em silêncio quando falta a coluna delay; o mutex devolve não avaliado  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco de revisão 3 (zero silencioso)
- **Área:** `detector/conc/chanblock.go:86-89 · detector/conc/mutex.go:125-127 · detector/conc/chanblock_test.go:168`

**📋 Descrição**

Se ByUserFrame("delay") falha, fireChannel (chanblock.go:86-89) e runtimeLockFindings (mutex.go:125-127) devolvem nil, e TestChanNeedsDelay (chanblock_test.go:168) fixa esse comportamento. O caminho principal do mutex (mutex.go:81-87) devolve o erro, que detector.Run lista como não avaliado (TestMutexNeedsItsValues). As duas regras divergem para o mesmo defeito de entrada. O Go sempre emite contentions e delay, então só ocorre com .pprof de outra origem.

**💥 Impacto**

Relatório de arquivo .pprof sintético ou truncado sem coluna delay diz 'sem problema' em vez de 'não avaliado'.

**🔁 Como reproduzir**

TestChanNeedsDelay.

**✅ Exemplo de correção**

```
Em fireChannel devolver o erro (fireChannel passa a retornar ([]Finding, error)) e propagá-lo em Detect, como o mutex faz; ajustar TestChanNeedsDelay para exigir NotEvaluated com Reason começando por 'error:'.
```

**🧪 Testes de regressão**

TestChanNeedsDelay exigindo NotEvaluated em vez de lista vazia.

**🔎 Validação**

Leitura do código e dos dois testes.

---

### [B4] Textos do catálogo para recv, select e runtime_lock dão orientação errada, e o furo não foi registrado em RFC-0015 §10.1  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Ponto 2 do owner; §10.1 item 8 da PR
- **Área:** `Arch/RFC/RFC-0006:130 · report/catalog/*.json · Arch/RFC/RFC-0015:175`

**📋 Descrição**

Os textos renderizados (colados abaixo) mostram: runtime_lock (info) diz 'Encurte a seção crítica, divida o lock por chave', conselho errado para lock do runtime; recv e select dizem 'faça todo envio com select e ctx.Done()' e 'Pode ser um produtor mais rápido só em rajadas, que o buffer absorve', que só vale para envio; recv elevada a medium diz 'Provavelmente ... parado em envio, recepção ou select' sem dizer qual. 'por 150% da janela' é uma soma entre goroutines e confunde. O item 8 do §10.1 da PR diz que o furo 'vai para RFC-0015 §10.1', mas a PR não toca RFC-0015.

**💥 Impacto**

Texto de qualidade baixa para os subtipos, mas sem afirmar nada falso sobre o código do usuário além do conselho.

**🔁 Como reproduzir**

TestProbeRender (overlay), pt-BR e en-US.

**✅ Exemplo de correção**

```
Registrar em RFC-0015 §10.1 o furo de texto por subtipo (conc.channel_block/send|recv|select, conc.mutex_contention/runtime_lock) como tarefa futura, ou criar as entradas por subtipo nesta tarefa seguindo o padrão de 'cpu.hot_path/data_structure'.
```

**🧪 Testes de regressão**

Goldens por subtipo (TestSubtypeGolden).

**🔎 Validação**

Texto renderizado colado na seção de texto humanizado.

---


## ❌ Descartados (falsos-positivos)

### [D1] Janela do texto: Evidence[0]=delay com WindowNS errada

- **Área:** `detector/conc/mutex.go:99 · chanblock.go:105`

**Motivo:** Refutado: WindowNS = DeltaSpan e windowPct renderiza 80% (mutex 8 s em 10 s) e 150% (envio 15 s em 10 s) como esperado; a janela é a diferença dos TakenAt, não a janela da CPU (TestRatioWindow).

---

### [D2] Fixtures com caminho absoluto

- **Área:** `detector/conc/testdata/*.pprof`

**Motivo:** Refutado: as 12 fixtures novas só têm nomes de arquivo relativos ao módulo e o mapeamento '/tmp/go-build<N>/b001/exe/record' mais bibliotecas do sistema; nenhum /home, /mnt ou caminho do checkout (as fixtures antigas de develop têm /home/fsvxavier e /mnt/e/... , fora do escopo desta PR).

---

### [D3] Cobaias corrigidas geram achado de mutex/send

- **Área:** `internal/conclive`

**Motivo:** Refutado: 5 rodadas de `go test -tags=integration -race -timeout 30s ./internal/conclive/ -count=1` com 0 falhas; nas 3 rodadas do probe, a versão corrigida deu 0 achados do código acusado (ver B1 para o achado do harness).

---

### [D4] Leaf catalogs não casam em Go 1.26 e 1.27

- **Área:** `detector/conc/mutex.go:45-56`

**Motivo:** Refutado: `go tool pprof -traces` nas fixtures mostra folhas sync.(*Mutex).Unlock, sync.(*Mutex).Lock, runtime.chansend1 e runtime.chanrecv1 nas duas versões; TestRecordedMutexHot/ChanUnbuffered passam.

---



---

## Anexo da revisão (AGENTS.md §5)

**Revisado:** PR #25, branch `feat/BE-F1-013` (head `6e4dcfc`), base `develop`, tarefa BE-F1-013, contra `Arch/Plano/Backend/Tarefas/F1/BE-F1-013.md`, RFC-0006 §10.1, §5 R4/R5, §6, PRJ-04 §3.3, AGENTS.md §2, §3, §7. Skills lidas: `.claude/skills/anti-hallucination/SKILL.md`, `.claude/skills/pr-review/SKILL.md`, `.claude/skills/go-pprof-profiling/SKILL.md`. CI remoto ignorado (decisão do owner).

**Veredito: aprovado com ressalvas.** Nenhum achado crítico ou alto. Os cinco itens do Foco de revisão têm teste e passam (TestUnlockNote, TestRatioWindow, TestNoDelta, TestRecvLow/TestRecvRaisedBySend, TestRuntimeLockInfo). Ressalvas a tratar ou registrar antes de marcar a tarefa concluída: M1 (Merge apaga o subtipo runtime_lock), M2 (o texto humano do mutex não diz que a linha é a do Unlock) e M3 (decisão do owner sobre delta ausente).

### QA (worktree `BE-F1-013`, Go do ambiente)

| Comando | Resultado |
|---|---|
| `make build test lint archtest doc-check acervo-check coverage-check` | exit 0; `detector/conc` 99,5%; `0 issues.` (golangci-lint); archtest ok; check_ids `OK: 59 IDs registrados, 61 autodeclarados, 167 arquivos verificados`; check_order `OK: 57 tarefa(s), 56 dependência(s) verificada(s)`; check_tarefas `OK: 57/57`; cobertura total 85,9% (limiar atual 0%) |
| `make integration` | exit 0; `detector/conc` e `internal/conclive` ok |
| `go vet ./...` | limpo |
| `gofmt -l .` | vazio |
| `go mod tidy && go mod verify` | `all modules verified`, sem diff em go.mod/go.sum |
| `analysis/analysistest` | 95,3%; `Multi` 95,8%; a única linha sem cobertura é o `panic` de erro de codificação do pprof (values.go:61), inalcançável sem forçar falha |

### Ponto 4: cobaias corrigidas, 5 rodadas ao vivo

`go test -tags=integration -race -timeout 30s ./internal/conclive/ -count=1`, 5 vezes: **5 ok, 0 falhas** (9,13 a 9,15 s cada). Em 3 rodadas extras de um probe que imprime todos os achados, a versão corrigida das duas cobaias deu 0 achados na segunda e na terceira; na primeira apareceu o `conc.channel_block/recv` do próprio harness (B1), que os testes não veem por filtrarem pela função.

### Ponto 5: fixtures

Sem caminho absoluto do checkout ou do home nas 12 fixtures novas (`strings` + `go tool pprof -traces`): só nomes relativos ao módulo e o mapeamento `/tmp/go-build<N>/b001/exe/record`. `analysistest.Multi` tem teste (`values_test.go`) e cobertura de 95,8%.

### Ponto 2: texto renderizado com `report.RenderText` (a mesma entrada de `Report.Localize`)

Janela = `Bundle.DeltaSpan` e `Evidence[0]` = `delay` com `WindowNS`: correto, `windowPct` rende 80% (8 s em 10 s) e 150% (15 s em 10 s). O que falta é conteúdo do texto (M2, B4). Evidência do mutex: `{delay 8e9 ns, WindowNS 10e9, Note "line of Unlock; the critical section ends here"} {wait_ratio 0.8, Threshold 0.5} {contentions 400} {avg_wait 2e7 ns}`.

```
=== mutex [pt-BR] sev=medium conf=high sub=""
TITLE: Espera por mutex soma 8 s na janela
WHY: Este ponto do código acumula espera por lock (mutex) de 80% da janela, somando 8 s. As goroutines fazem fila, e a vazão não cresce com mais núcleos.
FIX: Encurte a seção crítica, divida o lock por chave e use sync/atomic para contador ou flag.
=== mutex [en-US] sev=medium conf=high sub=""
TITLE: Mutex waiting adds up to 8 s in the window
WHY: This point in the code accumulates waiting for a lock (mutex) equal to 80% of the window, 8 s in total. Goroutines queue up, and throughput does not grow with more cores.
FIX: Shorten the critical section, shard the lock by key, and use sync/atomic for counters and flags.
=== runtime_lock [pt-BR] sev=info conf=high sub="runtime_lock"
TITLE: Espera por mutex soma 9 s na janela
WHY: Este ponto do código acumula espera por lock (mutex) de 90% da janela, somando 9 s. As goroutines fazem fila, e a vazão não cresce com mais núcleos.
FIX: Encurte a seção crítica, divida o lock por chave e use sync/atomic para contador ou flag.
=== runtime_lock [en-US] sev=info conf=high sub="runtime_lock"
TITLE: Mutex waiting adds up to 9 s in the window
WHY: This point in the code accumulates waiting for a lock (mutex) equal to 90% of the window, 9 s in total. Goroutines queue up, and throughput does not grow with more cores.
FIX: Shorten the critical section, shard the lock by key, and use sync/atomic for counters and flags.
=== chan [pt-BR] sev=medium conf=medium sub="send"
TITLE: Espera em channel soma 15 s neste ponto
WHY: Provavelmente este ponto do código fica parado em envio, recepção ou select de channel por 150% da janela (soma 15 s). Pode ser um produtor mais rápido só em rajadas, que o buffer absorve. Um estágio do processamento segura os outros, e a latência acompanha o estágio mais lento.
FIX: Dimensione o pool pelo gargalo real, aplique contrapressão e faça todo envio com select e ctx.Done().
=== chan [en-US] sev=medium conf=medium sub="send"
TITLE: Waiting on a channel adds up to 15 s here
WHY: Probably this point in the code stays blocked on a channel send, receive or select for 150% of the window (15 s in total). It may be a producer faster only in bursts, which a buffer absorbs. One stage holds up the others, and latency follows the slowest stage.
FIX: Size the pool by the real bottleneck, apply explicit backpressure, and make every send a select with ctx.Done().
=== chan [pt-BR] sev=low conf=medium sub="recv"
TITLE: Espera em channel soma 20 s neste ponto
WHY: Provavelmente este ponto do código fica parado em envio, recepção ou select de channel por 200% da janela (soma 20 s). Pode ser um produtor mais rápido só em rajadas, que o buffer absorve. Um estágio do processamento segura os outros, e a latência acompanha o estágio mais lento.
FIX: Dimensione o pool pelo gargalo real, aplique contrapressão e faça todo envio com select e ctx.Done().
=== chan [en-US] sev=low conf=medium sub="recv"
TITLE: Waiting on a channel adds up to 20 s here
WHY: Probably this point in the code stays blocked on a channel send, receive or select for 200% of the window (20 s in total). It may be a producer faster only in bursts, which a buffer absorbs. One stage holds up the others, and latency follows the slowest stage.
FIX: Size the pool by the real bottleneck, apply explicit backpressure, and make every send a select with ctx.Done().
=== chan [pt-BR] sev=low conf=low sub="select"
TITLE: Espera em channel soma 12 s neste ponto
WHY: Há indício de que este ponto do código fica parado em envio, recepção ou select de channel por 120% da janela (soma 12 s); confira no código antes de mudar. Um estágio do processamento segura os outros, e a latência acompanha o estágio mais lento.
FIX: Dimensione o pool pelo gargalo real, aplique contrapressão e faça todo envio com select e ctx.Done().
=== chan [en-US] sev=low conf=low sub="select"
TITLE: Waiting on a channel adds up to 12 s here
WHY: There are signs that this point in the code stays blocked on a channel send, receive or select for 120% of the window (12 s in total); check the code before changing it. One stage holds up the others, and latency follows the slowest stage.
FIX: Size the pool by the real bottleneck, apply explicit backpressure, and make every send a select with ctx.Done().

```

### Ponto 3: reprodução do Merge (M1)

```
=== RUN   TestProbeMerge
BEFORE MERGE: 1 findings
  sub="" sev=medium ev0={Metric:delay Value:8e+09 Unit:nanoseconds Threshold:0 WindowNS:10000000000 Note:line of Unlock; the critical section ends here}
AFTER MERGE: 1 findings
  sub="" sev=medium nEvidence=5
     {Metric:delay Value:8e+09 Unit:nanoseconds Threshold:0 WindowNS:10000000000 Note:line of Unlock; the critical section ends here}
     {Metric:wait_ratio Value:0.8 Unit:ratio Threshold:0.5 WindowNS:10000000000 Note:}
     {Metric:contentions Value:400 Unit:count Threshold:0 WindowNS:0 Note:}
     {Metric:avg_wait Value:2e+07 Unit:nanoseconds Threshold:0 WindowNS:0 Note:}
     {Metric:delay Value:9e+09 Unit:nanoseconds Threshold:0 WindowNS:10000000000 Note:contention in a runtime lock, not in user code}
REVERSED: 1 findings sub="" sev=medium

```

### Ponto 1: forma proposta

Ver M3: avaliar com `W = Meta.Uptime`, confiança `low`, severidade no máximo `low`, `Note` "acumulado desde o início do processo"; `Uptime == 0` continua não avaliado.

### Não conferido

- Go 1.26 só pelas fixtures gravadas; o ambiente roda Go 1.27.4 (igual a `.tool-versions`).
- Texto por subtipo não foi comparado com RFC-0015 §5 (o golden de catálogo não cobre estes subtipos).
- Flake sob carga não medido (só 5 + 3 rodadas em máquina ociosa).
- O HTML do relatório traz só os achados; o anexo está no `report.md`.
- Nenhum arquivo de código foi alterado nesta revisão: não houve achado baixo inequívoco.
