# Code Review — PR #26

**PR:** [BE-F1-012: detectores conc.deadlock e conc.thread_creation](https://github.com/fsvxavier/gopherscope/pull/26)
**Merge:** `feat/BE-F1-012` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 19:47:17

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 6       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **6**.

---

## 🔵 Baixo (6)

### [B1] Goroutines da mesma pilha com e sem flag do GC viravam grupos separados  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** QA: sonda com dump gravado em Go 1.27.4 (segundo dump traz sync.Mutex.Lock (leaked))
- **Área:** `detector/conc/stuck.go:120 · detector/conc/stuck.go:88`

**📋 Descrição**

stuckGroups tirava as flags só para testar IsSyncWait, mas passava a GoroutineInfo com o State original a Groups(), que agrupa por State+pilha. Depois de um GC, parte das goroutines de uma mesma pilha ganha ' (leaked)' e parte não: o grupo se parte em dois, e a contagem contra conc.stuck_group_count (R3) cai pela metade. A nota da evidência também mostrava 'sync.Mutex.Lock (leaked) at ...'.

**💥 Impacto**

Subnotificação do gatilho por grupo (>100) em dump colhido logo após um GC; texto da evidência com detalhe do GC.

**🔁 Como reproduzir**

dump com 60 goroutines em 'sync.Mutex.Lock (leaked)' e 50 em 'sync.Mutex.Lock', mesma pilha: Groups devolvia dois grupos (60 e 50), nenhum acima de 100.

**✅ Exemplo de correção**

```
if g.State = waitState(g.State); analysis.IsSyncWait(g.State) && g.WaitMinutes >= minMinutes { stuck = append(stuck, g) }
```

**🧪 Testes de regressão**

TestGCFlagsOneGroup (novo): um grupo de 110 em sync.Mutex.Lock. Falha sem a correção, passa com ela.

**🔎 Validação**

CORRIGIDO no commit 8e4e695. Teste visto falhar sem a correção (dois grupos) e passar com ela; go test -race -cover ./detector/conc/ 98,4%; lint 0 issues; make integration verde.

---

### [B2] conc.stuck_min_minutes fracionário é truncado para inteiro  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Leitura do código contra o domínio do limiar
- **Área:** `detector/conc/stuck.go:69`

**📋 Descrição**

O limiar é declarado com Domain{Min: 0, Max: +Inf}, que aceita 0,5, mas Detect faz int(t.Get(...)). Um valor 0,5 vira 0, e com 0 a espera desconhecida (minuto 0 no cabeçalho) passa a contar: a proteção contra servidor ocioso some em silêncio.

**💥 Impacto**

Quem configurar 0,5 achando que é 'meio minuto' liga o modo sem proteção usado só no teste ao vivo.

**🔁 Como reproduzir**

Thresholds com conc.stuck_min_minutes=0.5 e dump com 80 'chan receive' sem minutos: dispara.

**✅ Exemplo de correção**

```
int(math.Ceil(t.Get(thStuckMinutes))) em Detect; ou declarar o domínio inteiro, se Domain permitir. Teste: 0,5 com WaitMinutes 0 => nenhum.
```

**🧪 Testes de regressão**

TestStuckFractionalMinutes: 0,5 e 80 em chan receive sem minutos => nenhum achado.

**🔎 Validação**

Leitura de stuck.go:41 e :69. Não corrigido: a escolha (teto ou domínio inteiro) é decisão de limiar (ADR-0013), do owner.

---

### [B3] Prova negativa do teste ao vivo é por construção vazia e depende do nome da função  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Ponto 5 do pedido: sonda do dump filtrado
- **Área:** `detector/conc/live_integration_test.go:133-136 · :144-158`

**📋 Descrição**

sampleOnly filtra o dump pelos blocos que citam 'deadlockab.run' ou 'deadlockab.fixed'. Medido: na versão corrigida o dump bruto tem 42 KB e 0 blocos de 'deadlockab.fixed' (todas terminam antes do dump), então o dump filtrado vira o placeholder '# no goroutine of deadlockab.fixed' e AssertNoFinding(conc.deadlock) passa porque não há goroutine. Na defeituosa o filtro mantém 104 menções, e o achado é provado. O ponto cego: se a função corrigida for renomeada, o filtro fica vazio e a prova negativa passa sempre; e se a corrigida passasse a travar, o filtro a pegaria (isso funciona).

**💥 Impacto**

Regressão por renomeação não é detectada pelo lado negativo. O lado positivo (TestDeadlockABLive e TestRecordedDump) continua provando que a regra dispara.

**🔁 Como reproduzir**

Renomear fixed em internal/testprog/deadlockab/main.go: ambos os asserts negativos continuam verdes.

**✅ Exemplo de correção**

```
No ramo fixed, exigir que o dump bruto não esteja vazio e que o filtro por 'deadlockab.' (qualquer versão) só encontre blocos da função esperada; ou derivar fn por runtime.FuncForPC do ponteiro da função em vez do literal.
```

**🧪 Testes de regressão**

Teste que renomeia o literal e falha.

**🔎 Validação**

Sonda temporária rodada com -tags=integration (removida): fixed=false blocos=104; fixed=true blocos=0 e filtrado='# no goroutine of deadlockab.fixed'. Placeholder não esconde regressão de comportamento (goroutine presa seria mantida), só de nome.

---

### [B4] Denominador conta como aplicação goroutines só com quadros de stdlib ou dependência  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Ponto 3 do pedido
- **Área:** `detector/conc/stuck.go:133-139`

**📋 Descrição**

isApplication é verdadeira se há um quadro que não é do runtime nem da biblioteca; quadro stdlib ou dependency basta. Uma goroutine que serve o próprio relatório (net/http.(*conn).serve -> handler da biblioteca) tem quadros de net/http e entra no denominador. O R3 diz 'excluídas as do runtime e as do GopherScope'. O efeito é 1 ou poucas goroutines a mais no denominador; o risco inverso (excluir código do usuário) não existe: só sai quem tem prefixo github.com/fsvxavier/gopherscope/ (módulo da biblioteca, adaptadores incluídos) fora de internal/testprog/.

**💥 Impacto**

Fração ligeiramente menor em processos com poucas goroutines; irrelevante em escala de centenas.

**🔁 Como reproduzir**

Dump com uma goroutine em net/http.(*conn).serve que chama gopherscope/httpapi.Handler: conta como aplicação.

**✅ Exemplo de correção**

```
Excluir também a goroutine que tem um quadro da biblioteca em qualquer posição quando não há quadro user (Origin user). Não corrigido: R3 não define o caso; registrar como lacuna.
```

**🧪 Testes de regressão**

TestDenominator com pilha mista net/http + biblioteca.

**🔎 Validação**

Leitura de isApplication e dos Origin em report/finding.go:73-76. Módulos satélites (adapters/, cmd/) têm o mesmo prefixo e saem do denominador, o que é o desejado.

---

### [B5] Destaque em empate de minutos cai nas vítimas, não na dupla ABBA (decisão registrada)  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Ponto 1 do pedido
- **Área:** `detector/conc/stuck.go:77-80 · Arch/RFC/RFC-0006 §10.1 item 4`

**📋 Descrição**

Com granularidade de 1 minuto, a dupla e as 50 presas empatam; a ordenação estável mantém a de maior contagem (as 50, em run.func3 'a.Lock'). O Passo 7 pedia a linha do segundo Lock. Do dump não se tira quem segura o lock: a pilha só diz onde cada goroutine espera. Não há regra no RFC que distinga o ciclo (seria inferência de posse, fora de R3). A decisão do autor, registrada em RFC-0006 §10.1 item 4 e no runbook conc-deadlock, é coerente com R3 ('destaca o que espera há mais tempo') e a evidência lista os três grupos.

**💥 Impacto**

A pessoa cai na linha das vítimas; o runbook passo 2 e 3 avisa e manda procurar o dono. Aceite da tarefa ('destaca o grupo mais antigo') é cumprido.

**🔁 Como reproduzir**

make record e TestRecordedDump: Location é a linha a.Lock das 50; a dupla aparece como evidência.

**✅ Exemplo de correção**

```
Opção só dentro de R3, se o owner quiser: em empate de minutos, preferir o grupo de menor contagem cujo State é Lock e que NÃO é o maior. É heurística (a dupla é pequena, mas um vazamento de lock também), então exige revisão registrada do RFC-0006 antes. Recomendação: manter a decisão.
```

**🧪 Testes de regressão**

TestOldestFirst já fixa o critério (minutos) e o desempate.

**🔎 Validação**

Dump gravado go1.27 tem 3 grupos (50 + 2 de 1); sort estável confirmado em analysis/goroutinedump.go:247 (Count desc, depois folha).

---

### [B6] Fixtures gcpressure de BE-F1-007 desatualizados em relação ao fonte (fora do escopo desta PR)  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Ponto 4: make record seguido de testes
- **Área:** `detector/cpu/testdata/gcpressure.*.pprof · detector/cpu/recorded_test.go:130`

**📋 Descrição**

Depois de make record (só o Go 1.27.4 do ambiente), TestRecordedGC falha: go1.26 aponta gcpressure/main.go:35 e go1.27 recém-gravado aponta :33. O fixture versionado já estava um passo atrás do fonte (commit ebbdd0d moveu a linha). Não é desta PR; a gravação foi descartada (git checkout) e nada foi alterado aqui.

**💥 Impacto**

Quem rodar make record na máquina de um só Go quebra TestRecordedGC até regravar as duas versões.

**🔁 Como reproduzir**

make record e go test ./detector/cpu/.

**✅ Exemplo de correção**

```
Regravar gcpressure nas duas versões em PR própria.
```

**🧪 Testes de regressão**

Já existe: TestRecordedGC.

**🔎 Validação**

Saída do teste: primeiro alocador go1.26 ...main.go:35, go1.27 ...main.go:33.

---


## ❌ Descartados (falsos-positivos)

### [D1] Lista de sufixos do estado incompleta em waitState

- **Área:** `detector/conc/stuck.go:143`

**Motivo:** Conferido em runtime/traceback.go de go1.26.5 (linhas 1251-1263) e go1.27.4 (1311-1322): o cabeçalho acrescenta ' (leaked)', ' (scan)' e ' (durable)', nessa ordem, dentro do mesmo colchete, antes de ', N minutes'. parseHeader (analysis/goroutinedump.go:130) corta no primeiro ', ', então o State traz esses sufixos. waitState tira leaked e scan; '(durable)' fica, e é certo: só existe para razões de synctest (chan receive/send/select/WaitGroup.Wait '(durable)', e sync.Cond.Wait/sleep/etc. que ganham ' (durable)' dentro de bolha), fora da lista de R3. Caso 'X (scan) (durable)' não é trimado e não conta: coerente. A nota do RFC §10.1 de BE-F1-010 escreve '(, (leaked))' com vírgula, mas o código não usa vírgula; sem efeito.

---

### [D2] Exclusão do próprio módulo pode excluir código do usuário

- **Área:** `detector/conc/stuck.go:33-36,160`

**Motivo:** Só sai quem tem prefixo github.com/fsvxavier/gopherscope/ fora de internal/testprog/. Código de usuário tem o próprio módulo; o risco seria um módulo de usuário com esse prefixo (fork), o que o RFC §10.1 item 3 aceita. Ver B4 para o caso inverso.

---

### [D3] make record deixa caminho absoluto em fixture ou dump

- **Área:** `tools/record/main.go`

**Motivo:** make record termina (exit 0, 1m46s real). Nenhum dos fixtures do PR nem os regravados contém /mnt/, /home/ ou /tmp/ (strings e grep); o go run usa -trimpath, e os quadros aparecem como github.com/fsvxavier/gopherscope/... e runtime/pprof/...

---

### [D4] Teste ao vivo instável (-race, 30 s)

- **Área:** `detector/conc/live_integration_test.go`

**Motivo:** go test -tags=integration -race -timeout 30s ./detector/conc/... -count=1 três vezes: 0 falhas; 16,1 a 17,6 s por rodada de pacote (17,0 a 20,7 s de relógio com compilação), folga de 12 a 14 s sob o limite de 30 s.

---



---

## Anexo — evidências do revisor

**Veredito: aprovado com ressalvas.** Nenhum achado médio ou acima; B1 foi corrigido na rodada (commit `8e4e695`); B2 a B6 ficam registrados (baixos, latentes).

### QA (worktree `BE-F1-012`, Go 1.27.4)

| Verificação | Resultado |
|---|---|
| `make build test lint archtest doc-check acervo-check coverage-check` | verde; `detector/conc` 98,4%; cobertura total 85,6% (limiar atual 0%) |
| `make integration` | verde (1m55s) |
| `go vet ./...`, `gofmt -l .`, `go mod tidy && go mod verify` | limpos; `all modules verified` |
| `check_ids` / `check_order` / `check_tarefas` | OK (59 IDs; 57 tarefas; 57/57 arquivos) |
| `go test -tags=integration -race -timeout 30s ./detector/conc/... -count=1` x3 | 3/3 ok; 17,6 s, 16,1 s, 16,0 s por pacote; 0 falhas |
| `make record` | exit 0 em 1m46s; sem `/mnt/`, `/home/`, `/tmp/` nos fixtures (regravação descartada) |

### Estados do dump (fonte do runtime)

`runtime/traceback.go` de go1.26.5 (linhas 1251-1263) e go1.27.4 (1311-1322) acrescentam, no mesmo colchete, ` (leaked)`, ` (scan)` e ` (durable)`, nessa ordem, antes de `, N minutes`. `waitState` trata os dois primeiros; `(durable)` só ocorre em razões de synctest e fica fora de R3, como decidido.

### Achados renderizados com `report.Localize` (dump sintético: 60 em `sync.Mutex.Lock (leaked)` há 2 min, 10 em `sync.Mutex.Lock` há 9 min, 30 em `running`; e threadcreate 120 com GOMAXPROCS 8)

**pt-BR, `conc.deadlock`** (high, medium, `q.other:40`, user)
- título: 70% das goroutines estão presas esperando
- why: Provavelmente o processo tem 70% das goroutines presas no mesmo estado de espera (Lock ou recepção de channel). Pode ser uma espera legítima por um recurso ainda ocupado por outra carga. O serviço para de responder ou responde só em parte, mesmo com a CPU baixa.
- fix: Defina uma ordem única para adquirir locks, use defer mu.Unlock() logo após o Lock e nunca faça I/O segurando lock.
- evidência: `stuck_fraction=0.7`; `stuck_goroutines=10 ("waiting longest: sync.Mutex.Lock at q.other:40, waiting 9 min")`; `stuck_goroutines=60 ("sync.Mutex.Lock (leaked) at q.lock:12, waiting 2 min")` (a flag some depois da correção B1)

**en-US, `conc.deadlock`**
- title: 70% of the goroutines are stuck waiting
- why: Probably the process has 70% of its goroutines stuck in the same wait state (Lock or channel receive). It may be a legitimate wait for a resource still busy with other work. The service stops responding, or responds only in part, even with low CPU.
- fix: Define one order for acquiring locks, call defer mu.Unlock() right after Lock, and never do I/O while holding a lock.

**pt-BR, `conc.thread_creation`** (medium, medium, `runtime.newm:2000`, nearest)
- título: Threads do sistema somam 120, acima do esperado
- why: Provavelmente o processo tem 120 threads do sistema, muito acima de GOMAXPROCS. Pode ser cgo ou I/O bloqueante sob carga sazonal, que cria threads só no pico, e esta ocorrência está em código que não é do serviço; o local mostrado é o ponto mais próximo do código do serviço na pilha. Cada thread ocupa memória, aumenta a troca de contexto e pode bater no limite do sistema operacional.
- fix: Ponha um semáforo em volta de chamadas cgo e de I/O de arquivo em massa, e revise o uso de runtime.LockOSThread.
- evidência: `threadcreate_total=120 (limite 80)`, `gomaxprocs=8`

**en-US, `conc.thread_creation`**
- title: System threads add up to 120, above the expected
- why: Probably the process has 120 system threads, far above GOMAXPROCS. It may be cgo or blocking I/O under seasonal load, which creates threads only at peak, and this occurrence is in code that is not the service's; the location shown is the closest service frame in the stack. Each thread takes memory, adds context switches and can hit the operating system limit.
- fix: Put a semaphore around cgo calls and bulk file I/O, and review the use of runtime.LockOSThread.

Observação: o texto do catálogo diz "muito acima de GOMAXPROCS" para 120 contra o limite 80; é texto de RFC-0015, fora desta tarefa. As notas da evidência (`waiting longest: ...`) estão só em inglês nos dois idiomas.

### Revisão contra a tarefa

Foco de revisão: `TestIdleServer`, `TestIOWaitExcluded`, `TestDenominator`, `TestOldestFirst` e `TestThreadsAttribution` existem e passam. Arquivos fora de `Arquivos:`: `Arch/RFC/RFC-0006` §10.1, `Arch/Runbooks/Backend/conc-deadlock.md`, `detector/conc/doc.go`, `tools/record/main.go`, `recorded_test.go`; justificados na entrega (registro de decisões, runbook C4, gravação de 70 s). Documentação do código (§7): cabeçalho, godoc com RFC, limiar e exemplo numérico presentes; `make doc-check` verde.
