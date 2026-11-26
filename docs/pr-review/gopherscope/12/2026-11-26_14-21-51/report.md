# Code Review — PR #12

**PR:** [BE-F1-001: coleta de retratos](https://github.com/fsvxavier/gopherscope/pull/12)
**Merge:** `feat/BE-F1-001` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 14:21:51

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **3**.

---

## 🟡 Médio (1)

### [M1] Aceite 'ParseData aceita' (RFC-0002 T1) verificado só por moldura gzip  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco de revisão / Aceite da tarefa
- **Área:** `collector/snapshot_test.go:20-30 · internal/archtest/archtest_test.go:339`

**📋 Descrição**

O Passo 1 e o Aceite pedem que cada tipo devolva dado que profile.ParseData aceita. O archtest r4 conta TestImports e XTestImports, então collector não pode importar github.com/google/pprof/profile nem em teste (ADR-0003, PRJ-05 §3). O teste usa assertGzipProto (gzip abre e descomprime), que não prova que o protobuf é um perfil válido.

**💥 Impacto**

Uma regressão que gere gzip válido com protobuf inválido passaria. Risco baixo na prática (a origem é runtime/pprof), mas o critério de aceite fica cumprido só em parte.

**🔁 Como reproduzir**

Adicionar import _ "github.com/google/pprof/profile" em collector/snapshot_test.go e rodar go test ./internal/archtest/...: falha com r4.

**✅ Exemplo de correção**

```
Mover a conferência para onde analysis e collector convivem: teste de integração da raiz (BE-F1-015, gopherscope_integration_test.go) que roda Collect com Kinds heap, allocs, goroutine, threadcreate e passa cada Raw.Data por analysis.Load/profile.ParseData. Registrar em RFC-0002 §10.1: 'T1 (ParseData) é verificado na BE-F1-015, porque collector não importa pprof/profile (ADR-0003); em collector basta a moldura gzip'. Alternativa: teste em package analysis_test que gera retratos com runtime/pprof (sem importar collector).
```

**🧪 Testes de regressão**

TestRunSnapshotsParse na BE-F1-015: para cada tipo, analysis.Load(Raw.Data) sem erro e SampleType esperado (inuse_space no heap, goroutineleak/count quando presente).

**🔎 Validação**

Leitura de archtest_test.go:339 (imports somam TestImports e XTestImports) e do Passo 1 da tarefa. Proposta é de acervo: não aplicada, depende da decisão do owner.

---

## 🔵 Baixo (2)

### [B1] TestHeapForceGC mede outra chamada WriteTo, não Raw.Data  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco de revisão (TestHeapForceGC)
- **Área:** `collector/snapshot_test.go:41-56 · collector/snapshot_test.go:118-135`

**📋 Descrição**

O teste chama snapshot(KindHeap,true) e depois lê o inuse do cabeçalho legado de pprof.Lookup("heap").WriteTo(buf,1). Prova que runtime.GC rodou (efeito global), não que Raw.Data traz o estado novo. É deterministico (GC automático desligado com debug.SetGCPercent(-1)).

**💥 Impacto**

Se snapshot passasse a gravar Data de outra fonte, o teste não notaria. Improvável.

**🔁 Como reproduzir**

Não dispara hoje. Prova negativa feita: trocar forceGC para false no teste faz falhar (inuse_space = 33556576 >= 33554432), nas 3 execuções.

**✅ Exemplo de correção**

```
Quando houver parser permitido (teste na BE-F1-015, ver M1), conferir inuse_space de Raw.Data. Até lá, manter.
```

**🧪 Testes de regressão**

Mesmo teste, com a leitura sobre Raw.Data.

**🔎 Validação**

Mutação local confirmou que o teste detecta a ausência do runtime.GC.

---

### [B2] Campos de Recipe sem documentação própria  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Documentação do código (AGENTS.md §7)
- **Área:** `collector/collector.go:28-37`

**📋 Descrição**

O comentário de Recipe resume os campos, mas Pair, PairGap, ForceGC, BlockRate e MutexFrac não têm comentário de campo (RFC-0002 §4.1 traz unidade e semântica de cada um). Os campos são exportados.

**💥 Impacto**

godoc do tipo fica menos informativo, sobretudo ForceGC (só vale para heap) e o 0 = padrão.

**🔁 Como reproduzir**

go doc ./collector Recipe.

**✅ Exemplo de correção**

```
Acrescentar comentário de linha por campo, copiando as anotações de RFC-0002 §4.1 (ex.: ForceGC bool // runtime.GC() before each heap snapshot).
```

**🧪 Testes de regressão**

make doc-check e revisão (o lint não cobre campo).

**🔎 Validação**

Leitura de collector.go e RFC-0002 §4.1. Não corrigido por ser editorial; pode entrar junto com BE-F1-002.

---


## ❌ Descartados (falsos-positivos)

### [D1] Contradição com PRJ-12 §2 V2 (alocação recente visível no heap sem GC)

- **Área:** `collector/snapshot_test.go:118`

**Motivo:** Não reproduzido. Em programa isolado, 32 MiB alocados e retidos não aparecem no heap (cabeçalho continua 'heap profile: 1: 2048') até runtime.GC(); depois do GC aparecem (3: 33558528). Isso confirma V2 e o texto de go doc runtime/pprof ('as of the most recently completed garbage collection'). A observação do implementador provavelmente vem de um GC iniciado pela própria alocação grande, que é não determinístico; o redesenho do teste (GC automático desligado) elimina essa fonte.

---

### [D2] ForceGC não se aplica a allocs

- **Área:** `collector/snapshot.go:36`

**Motivo:** RFC-0002 §5 R2 e §4.1 limitam o runtime.GC ao heap; allocs é acumulado. Implementação conforme.

---


---

## Escopo, verificações e veredito (complemento do revisor)

**Revisado:** PR #12, branch `feat/BE-F1-001`, base `develop`, tarefa BE-F1-001 (RFC-0002 §3, §4.1, §5 R2, R3, §9 T1, T6; ADR-0006; ADR-0008; PRJ-12 §2 V3, V4). Revisão do diff `origin/develop...HEAD` (4 arquivos: `collector/collector.go`, `collector/snapshot.go`, `collector/snapshot_test.go`, `Tarefas/F1/BE-F1-001.md`). Skills lidas: `.claude/skills/pr-review/SKILL.md`, `golang-pprof-collect`, `golang-profile-heap`, `golang-profile-goroutine`.

**Correção feita na revisão (commit `d4f6083`):** a cobertura de `collector` era 78,3% porque os dois ramos de erro de `WriteTo` nunca disparam sobre `bytes.Buffer`. Foi acrescentada a variável de pacote `write` (mesmo padrão de `lookup`) e `TestSnapshotWriteError`: cobertura de `collector` 100,0%. Gate de 98% (BE-F1-015) deixa de depender de `collector`.

**Testes e verificações (rodados no worktree):**
- `make build test lint archtest doc-check acervo-check coverage-check`: EXIT=0; `golangci-lint`: 0 issues; `go vet ./...` e `gofmt -l .` limpos; `go mod tidy && go mod verify` sem diff (`go 1.26.0`); `bash tools/checktree.sh`: ok.
- `go test -race -timeout 30s -cover ./collector/...`: ok, 100,0%. `GOTOOLCHAIN=go1.26.0 go test -race -run TestSnapshot ./collector/...`: ok. Go local 1.27.4 (`goroutineleak` presente; `TestSnapshotLeakPresent` roda).
- Provas negativas: removendo o teste de `nil` em `snapshot`, `TestSnapshotMissing` falha com `nil pointer dereference`; trocando `forceGC` para `false` em `TestHeapForceGC`, o teste falha (3/3).
- Conferência na fonte: `go doc runtime/pprof.Profile` ("statistics as of the most recently completed garbage collection"); `runtime/mprof.go` (`mProf_PostSweep` publica o ciclo no fim do GC); experimento isolado: 32 MiB retidos não aparecem no cabeçalho do heap até `runtime.GC()`.

**ADR-0006:** nenhuma goroutine criada; `runtime.MemProfileRate` nunca escrito (`TestMemProfileRateUntouched`; `grep` sem atribuição). **ADR-0008:** `Lookup` nulo vira `Skipped` sem pânico (T6). R3: `goroutine` traz `Text` (debug=2).

**Documentação do código (AGENTS.md §7, inglês):** cabeçalho em todo `.go`, `doc.go` com `Package collector`, todo exportado comentado começando pelo nome; `doc-check` verde. Ressalva: B2 (campos de `Recipe`).

**Pontos declarados pelo implementador:**
1. `ParseData` no teste: o archtest r4 conta `TestImports`, então a proibição vale; a decisão está correta. Proposta: M1 (teste de integração na BE-F1-015 passando `Raw.Data` por `analysis.Load` + revisão registrada em RFC-0002 §10.1).
2. `TestHeapForceGC`: redesenho válido e determinístico; a alegação de que alocação recente aparece sem GC não se reproduz e não contradiz PRJ-12 §2 V2 (descartado D1).
3. Cobertura: resolvida (acima).

**Sem conferência:** a revisão em RFC-0002 §10.1 não foi escrita (decisão do owner); `engenheiro-senior-golang` não consultada; Go 1.26 com `GOEXPERIMENT=goroutineleakprofile` não testado (só 1.26.0 sem experimento, onde o perfil é pulado); a página `report.html` não recebeu este complemento.

**Veredito: aprovado com ressalvas** (M1 a tratar na BE-F1-015 ou por decisão do owner; B1 e B2 baixos).
