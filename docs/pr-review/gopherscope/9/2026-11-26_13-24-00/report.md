# Code Review — PR #9

**PR:** [BE-F0-006: Bundle e delta](https://github.com/fsvxavier/gopherscope/pull/9)
**Merge:** `feat/BE-F0-006` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 13:24:00

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **3**.

---

## 🟡 Médio (1)

### [M1] IsDelta() ausente: ProfileSummary.is_delta não tem de onde vir  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Spec (BE-F0-006 Passo 1 e Requisitos)
- **Área:** `analysis/bundle.go:140 · analysis/view.go · Arch/Plano/Backend/Tarefas/F0/BE-F0-006.md:23`

**📋 Descrição**

O Passo 1 da tarefa descreve `Delta => ... IsDelta()=true` e os Requisitos citam `ProfileSummary.is_delta` (DER-02 §4). O PR não implementa `IsDelta()` em ProfileView (nem outra marca) e não registra a diferença; a lista 'Produz' da tarefa também não a declara, então o acervo é inconsistente consigo mesmo.

**💥 Impacto**

BE-F1-008 (mem.leak) e BE-F2-005 (subseção de perfis com a marca 'delta') precisam de is_delta. Hoje o chamador de Bundle.Delta sabe que a view é delta, mas a view entregue a `report` não carrega a informação, e uma view de Delta() é indistinguível de View(). Risco de cada tarefa futura inventar a marca de um jeito.

**🔁 Como reproduzir**

grep -rn IsDelta analysis/ retorna vazio; `go doc ./analysis ProfileView` não lista IsDelta.

**✅ Exemplo de correção**

```
Opção A: campo `delta bool` em ProfileView, definido em deltaView (`v.delta = true`) e `func (v *ProfileView) IsDelta() bool`. Opção B: registrar em RFC-0003 §10.1 que a marca é derivada de `Bundle.Delta` e corrigir o comentário do Passo 1. Decisão do owner/Opus; não corrigido neste PR.
```

**🧪 Testes de regressão**

TestDelta: assert Delta(heap).IsDelta() == true e View(heap).IsDelta() == false.

**🔎 Validação**

Leitura de view.go e bundle.go; BE-F1-008.md:9 e BE-F2-005.md:32 citam is_delta.

---

## 🔵 Baixo (2)

### [B1] Decisões do implementador sem registro em RFC-0003 §10.1  ·  🔵 Baixo · P2

- **Estado:** Confirmado
- **Origem:** AGENTS.md §3 (RFC muda por revisão registrada) e §1 item 4
- **Área:** `analysis/bundle.go:58-62,96-98,101-105`

**📋 Descrição**

Três escolhas sem texto no RFC: (1) com mais de dois retratos do mesmo Kind, o par é o mais antigo e o mais novo (R8 só fala em dois); (2) falha do delta (tipos incompatíveis) vira aviso e o Kind fica sem delta; (3) erro só quando nenhum perfil é legível. O godoc documenta, mas §10.1 não.

**💥 Impacto**

Detectores de crescimento (BE-F1-008) assumirão a janela pelo godoc; um RFC que diga 'dois retratos consecutivos' contradiria o código. Com Uptime/tempo longo, oldest-vs-newest é razoável para vazamento (PRJ-04 §6), mas não está aprovado.

**🔁 Como reproduzir**

Ler RFC-0003 §5 R8 e §10.1: sem menção a >2 retratos.

**✅ Exemplo de correção**

```
Acrescentar entrada datada em RFC-0003 §10.1: 'Load guarda o retrato mais antigo e o mais novo por Kind; falha do delta vira Warning e Delta devolve false'.
```

**🧪 Testes de regressão**

Já cobertos: TestKeepsOldestAndNewest e TestDeltaMismatch.

**🔎 Validação**

Leitura do RFC-0003 §5 e §10.1 (nenhuma entrada de BE-F0-006).

---

### [B2] Meta zero (Uptime desconhecido) liga Warmup em silêncio  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** R11
- **Área:** `analysis/bundle.go:69`

**📋 Descrição**

`warmup: meta.Uptime < opts.Warmup` com Uptime 0 (não informado) marca Warmup=true. A comparação é `<` estrita e o limiar é nomeado (defaultWarmup, analysis.warmup), conforme pedido; mas o caso 'uptime desconhecido' não é distinguível de 'processo recém-iniciado'.

**💥 Impacto**

Rebaixa a confiança dos detectores de regime quando o chamador esquece Meta.Uptime (ex.: CLI com arquivo .pprof). Rebaixamento é o lado seguro (PRJ-04 §6 regra 4).

**🔁 Como reproduzir**

Load(nil, Meta{}, Options{}).Warmup() == true.

**✅ Exemplo de correção**

```
Documentar no godoc de Meta.Uptime que 0 significa 'recém-iniciado'; ou decidir em BE-F1 (CLI) que arquivo .pprof não liga aquecimento.
```

**🧪 Testes de regressão**

Caso de TestWarmup com Meta{} documentando o comportamento escolhido.

**🔎 Validação**

Leitura do código; TestWarmup não cobre Uptime zero.

---


## ❌ Descartados (falsos-positivos)

### [D1] Merge descarta amostras de valor zero (delta idêntico some)

- **Área:** `analysis/delta.go:11`

**Motivo:** Comportamento de profile.Merge (merge.go: isZeroSample) confirmado na fonte; stack sem mudança sai do delta, o que é o desejado, e está documentado no godoc.

---

### [D2] Scale(-1) arredonda via math.Round

- **Área:** `analysis/delta.go:13`

**Motivo:** Valores são int64; Round(-v) é exato para inteiros até 2^53. Sem perda para contagens e bytes realistas.

---

### [D3] Merge soma DurationNanos e usa a maior Period no delta

- **Área:** `analysis/delta.go:14`

**Motivo:** combineHeaders confirmado na fonte; o código não lê esses campos do delta (newView usa só SampleType e Sample).

---


## Escopo, verificações e veredito (AGENTS.md §5)

- **Revisado:** PR 9, branch feat/BE-F0-006, base develop, commit 7e3021b, tarefa BE-F0-006.
- **Skills:** anti-hallucination (`.claude/skills/anti-hallucination/SKILL.md`), pr-review (`.claude/skills/pr-review/SKILL.md`), go-pprof-profiling (`.claude/skills/go-pprof-profiling/SKILL.md`).
- **Conferido na fonte (pprof v0.0.0-20261118010117-084b33a85f63):** `Merge` exige perfis compatíveis (`combineHeaders`/`compatible`) e descarta só amostras todas zero; `Scale(-1)` chama `ScaleN` (arredonda, remove amostras que viram zero); `Copy` não altera `a`. Logo `delta = b − a` com negativos preservados está correto (R8, RFC-0002 §5 R5).
- **Aquecimento:** `meta.Uptime < opts.Warmup`, `<` estrito, limiar nomeado `defaultWarmup` (analysis.warmup, ADR-0013); `TestWarmup` cobre 59 s, 60 s e padrão. `ErrUnknownValue` não regride (analysis verde).
- **Pares:** ordenação estável por TakenAt, mais antigo é `a` (`TestPairOrder`); com >2 retratos usa o mais antigo e o mais novo (B1).
- **Comandos (todos exit 0):** `make build test lint archtest doc-check acervo-check coverage-check` (EXIT=0; lint 0 issues; check_ids OK, check_order OK, check_tarefas 57/57; cobertura total 99.7%), `go vet ./...`, `gofmt -l .` (vazio), `go mod tidy && go mod verify` (all modules verified, sem diff, `go 1.26.0`), `go test -race -timeout 30s -cover ./analysis/...` = 99.2%.
- **Documentação do código (§7, inglês):** cabeçalho de arquivo em bundle.go, delta.go e bundle_test.go; todo exportado (Meta, Bundle, Load, View, Delta, Meta, Warmup, Kinds, Skipped, Warnings) documentado começando pelo nome; atalho com `shortcut:` registrado em deltaView. Conforme.
- **Dependência para frente:** nenhuma. Arquivos: só os de `Arquivos:` mais a marcação da tarefa.
- **Não conferido:** execução em CI remoto; comportamento com perfis reais de heap/CPU gravados (F1).
- **Veredito: aprovado com ressalvas.** Tratar M1 (IsDelta) antes de BE-F1-008 / BE-F2-005, ou registrar a decisão; B1 e B2 são registros de decisão. Nenhuma correção de código foi feita neste PR.
