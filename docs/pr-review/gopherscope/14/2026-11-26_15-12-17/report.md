# Code Review — PR #14

**PR:** [BE-F1-008: detector mem.leak](https://github.com/fsvxavier/gopherscope/pull/14)
**Merge:** `feat/BE-F1-008` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 15:12:17

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 0 | —                             |

Total de achados confirmados: **5**.

---

## 🟠 Alto (1)

### [A1] Texto do catálogo afirma crescimento no caso de um só retrato (finding info/retainers)  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** fidelidade do texto (RFC-0015) e PRJ-04 §6 regra 2
- **Área:** `report/catalog/en-US.json:87 · report/catalog/pt-BR.json:87 · detector/mem/leak.go:157-181`

**📋 Descrição**

O detector emite corretamente, com um retrato, um finding info/low com subtipo retainers e evidência inuse_retained. Porém o catálogo de mem.leak não tem variante para esse subtipo: o título lê o primeiro item da evidência como valor principal e diz 'Retained memory grows 50 MiB between snapshots', e o porquê diz 'keeps 50 MiB more between the two snapshots'. Renderizado com report.RenderText (en-US e pt-BR) o texto afirma crescimento entre dois retratos que nunca existiram.

**💥 Impacto**

A regra dos dois retratos está no código, mas o relatório humanizado a contradiz: o usuário lê 'cresce 50 MiB' a partir de um único retrato, exatamente o que PRJ-04 §6 regra 2 proíbe. É o risco que a tarefa chama de 'relatório precipitado'.

**🔁 Como reproduzir**

report.RenderText(um Finding {Code:"mem.leak",Subtype:"retainers",Severity:report.SeverityInfo,Confidence:report.ConfidenceLow,com uma Evidence de Metric inuse_retained e Value 50 MiB, em "en-US") devolve o título 'Retained memory grows 50 MiB between snapshots'.

**✅ Exemplo de correção**

```
Opção 1 (preferida): variante de catálogo por subtipo retainers (mecanismo já usado em variantCodes de report/catalog_test.go), com título 'This point holds value .Primary of memory' e porquê 'with a single snapshot nothing can be said about growth; take a second snapshot'. Opção 2: no detector, não emitir o finding com um retrato (perde a lista de retentores exigida por T8/PRJ-04 §6). Ambas tocam o catálogo (fora de Arquivos: da tarefa), por isso a decisão é do owner e exige revisão registrada em RFC-0015 §10.1.
```

**🧪 Testes de regressão**

Teste em report/catalog_test.go que renderiza mem.leak com Subtype retainers em pt-BR e en-US e afirma que o texto não contém 'cresce'/'grows'/'a mais'/'more between'; e um teste em detector/mem que passa o finding do TestSingleSnapshotInfo por RenderText.

**🔎 Validação**

Reproduzido empiricamente com teste temporário (removido) que chama report.RenderText nos dois idiomas; saída citada no relatório.

---

## 🟡 Médio (1)

### [M1] mem.leak não lê Bundle.Warmup (aquecimento não rebaixa a confiança)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** aderência à tarefa (Interfaces) e RFC-0003 R11 / PRJ-04 §6 regra 4
- **Área:** `detector/mem/leak.go:60-72`

**📋 Descrição**

A tarefa lista Bundle.Warmup entre as interfaces consumidas, e RFC-0003 R11 diz que detectores de regime rebaixam a confiança quando o processo tem menos de analysis.warmup (60 s). leak.go nunca chama b.Warmup(); a confiança é sempre medium com dois retratos. RFC-0005 R1 não menciona aquecimento, e PRJ-04 §6 regra 4 cita como exemplo de regime cpu.regex_compile, então o texto é ambíguo para mem.leak.

**💥 Impacto**

Heap de processo recém-iniciado cresce naturalmente (caches, pools); o detector pode emitir critical/medium com confiança medium sem sinalizar o aquecimento.

**🔁 Como reproduzir**

analysis.Load com Meta{Uptime: 10*time.Second} e dois retratos com crescimento acima dos limiares: o finding sai com Confidence medium, igual ao de Uptime: 1h.

**✅ Exemplo de correção**

```
Em Detect: se b.Warmup() { conf = report.ConfidenceLow } e passar conf a growthFindings. Decisão do owner: confirmar que mem.leak é detector de regime (registrar em RFC-0005 §10.1) ou registrar que não é e retirar Warmup das Interfaces da tarefa.
```

**🧪 Testes de regressão**

TestLeakWarmupLowersConfidence: mesmo par do TestLeakFires com Uptime 10s deve dar confidence low; com Uptime 1h, medium.

**🔎 Validação**

Leitura de leak.go (nenhuma referência a Warmup) e grep em detector/mem; RFC-0005 R1 e §10.1 sem menção. Não corrigido por ser decisão de desenho.

---

## 🔵 Baixo (3)

### [B1] Testes de integração falham em checkout cujo diretório não se chama gopherscope  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** QA (execução)
- **Área:** `detector/mem/live_integration_test.go:50-62 · analysis/path.go:11-17`

**📋 Descrição**

relPath (atalho já documentado em analysis/path.go) só reconhece o diretório do módulo se ele tiver o nome do último elemento do module path. No worktree .../gopherscope-wt/BE-F1-008 o arquivo vira github.com/fsvxavier/gopherscope-wt/BE-F1-008/internal/testprog/leakmap/main.go:29 e TestLeakMapLive e TestLeakSliceLive falham. Copiando HEAD para um diretório chamado gopherscope os mesmos testes passam (4 execuções seguidas, cobertura 98,9%).

**💥 Impacto**

go test -tags=integration falha em worktrees (modelo de execução do AGENTS.md §5) e em clones com outro nome; o CI não é afetado.

**🔁 Como reproduzir**

cd no worktree BE-F1-008 e rodar go test -tags=integration -race ./detector/mem/... -count=1.

**✅ Exemplo de correção**

```
Fora desta tarefa: usar -trimpath ou BuildInfo no atalho do analysis (gatilho já escrito no godoc de relPath), ou nomear o worktree gopherscope dentro de uma pasta por tarefa.
```

**🧪 Testes de regressão**

Teste de relPath com diretório de módulo de outro nome, quando o atalho for removido.

**🔎 Validação**

Falha reproduzida no worktree e sucesso em cópia em scratchpad/chk/gopherscope.

---

### [B2] Doc em inglês com vírgula decimal e bytes_per_minute 0 quando o intervalo é nulo  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** documentação (AGENTS.md §7) e robustez
- **Área:** `detector/mem/leak.go:103-106 · detector/mem/leak.go:125-130`

**📋 Descrição**

(a) O exemplo numérico do godoc usa '0,30' e '1,2 GiB' (vírgula decimal) em texto em inglês. (b) Com span <= 0 (dois retratos com o mesmo TakenAt) o finding sai com bytes_per_minute = 0, métrica que o texto interpretaria como taxa nula, e nunca vira critical.

**💥 Impacto**

(a) leitura ambígua do exemplo. (b) evidência enganosa num caso de borda improvável.

**🔁 Como reproduzir**

(b) Bundle com dois retratos de TakenAt idêntico e crescimento acima dos limiares.

**✅ Exemplo de correção**

```
(a) trocar por 0.30 e 1.2 GiB. (b) omitir a evidência bytes_per_minute quando span <= 0.
```

**🧪 Testes de regressão**

Caso de span zero em leak_test.go afirmando a ausência de bytes_per_minute.

**🔎 Validação**

Leitura do código; (b) não reproduzido com Bundle real.

---

### [B3] Produtos da tarefa diferem do texto (retainers e catálogo growth)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** aderência à tarefa
- **Área:** `detector/mem/leak.go:157 · Arch/Plano/Backend/Tarefas/F1/BE-F1-008.md (Interfaces)`

**📋 Descrição**

A tarefa promete func retainers(v, n) []analysis.SiteStat e um catálogo growth; o código tem retainersFinding(v, goVersion) e dois catálogos (mem.leak_map, mem.leak_slice). O catálogo está justificado em RFC-0005 §10.1 (2); a mudança de assinatura de retainers não está registrada.

**💥 Impacto**

Só documental; nenhuma tarefa posterior consome retainers.

**🔁 Como reproduzir**

Comparar a seção Interfaces com leak.go.

**✅ Exemplo de correção**

```
Registrar a diferença na linha de status da tarefa ao concluir (feito pelo orquestrador).
```

**🧪 Testes de regressão**

Não se aplica.

**🔎 Validação**

Leitura de leak.go e da tarefa.

---



---

## Revisão e QA (Software Engineer Specialist, Sonnet 5.5)

**Revisado:** PR #14, branch `feat/BE-F1-008` (merge de `origin/develop` em `4e965d7`, sem conflitos), tarefa BE-F1-008, RFC-0005 §5 R1 e §10.1, PRJ-04 §6.

**Veredito: aprovado com ressalvas.** A regra de dois retratos, o delta, os limiares declarados e a projeção por hora estão corretos e provados. Ressalvas: A1 (texto do catálogo afirma crescimento com um só retrato; precisa de decisão e de revisão em RFC-0015), M1 (aquecimento não consumido; decisão do owner). B1 a B3 são baixos.

### Critérios conferidos
- Dois retratos: `Bundle.Delta`/`DeltaSpan`; um retrato só emite um `info`/`low` com subtipo `retainers` (código correto; texto: ver A1).
- Limiares `mem.leak_min_growth_bytes` (8 MiB), `_ratio` (0,20), `_critical_bytes_per_hour` (1 GiB) declarados com `DeclareThreshold` e lidos de `Thresholds.Get`; sem número mágico (`retainerRows = 5` é tamanho de lista, justificado).
- Condições bytes E razão (estritas), base zero sem divisão, projeção pela janela entre retratos, só deltas positivos: cobertos em `leak_test.go`.
- Cobaias `leakmap`/`leakslice` (defeituoso dispara, corrigido não), perfis gravados `go1.26` e `go1.27`, guia `mem-leak.md` revisado: presentes.
- Godoc: inglês, regra com RFC, limiar e exemplo (B2 aponta a vírgula decimal).

### Comandos e saídas
- `make build test lint archtest doc-check acervo-check coverage-check; echo EXIT=$?` -> `golangci-lint: 0 issues.`, `OK: 59 IDs registrados, 61 autodeclarados, 167 arquivos verificados`, `detector/mem` 98.9%, `EXIT=0`.
- `go test -tags=integration -race -timeout 30s ./detector/mem/... -count=1` -> **FALHA no worktree** (`TestLeakMapLive`, `TestLeakSliceLive`: local sai como `github.com/fsvxavier/gopherscope-wt/BE-F1-008/internal/testprog/...`), por causa do atalho de `analysis/path.go` (B1). Em cópia de `HEAD` num diretório chamado `gopherscope`: `ok ... coverage: 98.9%`, 4 execuções seguidas.
- `go vet ./...` -> exit 0. `gofmt -l .` -> vazio. `go mod tidy && go mod verify` -> `all modules verified`, sem diff.
- Cobertura `./detector/mem/...`: 98.9%.

### Correções feitas na revisão
Nenhuma: os achados A1 e M1 pedem decisão (catálogo fora de `Arquivos:` e escopo de "regime"); B1 está fora da tarefa.

### Sem conferência
Go 1.26 não foi reexecutado (os perfis `go1.26` foram só lidos pelo teste gravado); `make record` não foi rodado; `pr-review` não rodou a skill `code-review` em subagentes (revisão feita diretamente sobre o diff).
