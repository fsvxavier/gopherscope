# Code Review — PR #111

**PR:** [fix: TestEvidenceListComplete no Go 1.26 e workers configuráveis na mutação](https://github.com/fsvxavier/gopherscope/pull/111)
**Merge:** `fix/go126-evidence-mutation-workers` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-02 18:34:27

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **2**.

---

## 🔵 Baixo (2)

### [B1] Comentário afirma que 8 workers abortam o gremlins, sem evidência  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** go-performance-evidence
- **Área:** `tools/mutation/run.sh:16`

**📋 Descrição**

O comentário diz que com 8 workers o gremlins v0.6.0 aborta nesta máquina e manda usar 1. Rodei `make mutation PKG=./detector/rt/...` sem MUTATION_WORKERS (nproc=8): terminou ok em 43 s (45 mortos, 0 sobreviventes); com MUTATION_WORKERS=1 levou 53 s (uma amostra cada). A afirmação não foi reproduzida em detector/rt e não há medição no PR.

**💥 Impacto**

Afirmação de desempenho/estabilidade sem medição pode enganar quem lê; o aborto pode depender do pacote (analysis/** ou conjunto maior) ou ser intermitente.

**🔁 Como reproduzir**

make mutation PKG=./detector/rt/... sem a variável; comparar com MUTATION_WORKERS=1.

**✅ Exemplo de correção**

```
-# ... com 8 workers o gremlins v0.6.0 aborta nesta máquina, então use 1.
+# ... use 1 se o gremlins abortar com o padrão (observado em <pacote/data>; registre a evidência).
```

**🧪 Testes de regressão**

Não aplicável (comentário).

**🔎 Validação**

Duas execuções reais (uma amostra cada, sem variância); só mostram que a afirmação não vale em detector/rt.

---

### [B2] Validação de MUTATION_WORKERS sem teste automatizado  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** QA
- **Área:** `tools/mutation/run.sh:16-24`

**📋 Descrição**

O ramo de validação (regex ^[1-9][0-9]*$, rc=1) só foi exercitado à mão (0, -1, abc, '1 2', 08 todos rc=1; ausente e 1 passam). Não há teste no repo.

**💥 Impacto**

Regressão silenciosa na validação.

**🔁 Como reproduzir**

MUTATION_WORKERS=0 bash tools/mutation/run.sh ./detector/rt/... /tmp/x

**✅ Exemplo de correção**

```
Opcional: teste de shell/Go que roda o script com valores inválidos e espera rc=1.
```

**🧪 Testes de regressão**

Casos 0, -1, abc, vazio e 1.

**🔎 Validação**

Execução manual registrada neste relatório.

---


## ❌ Descartados (falsos-positivos)

### [D1] Filtro de unavailable só em um dos dois pontos

- **Área:** `internal/archtest/evidence_list_test.go:173,241`

**Motivo:** Os dois pontos (manifestMinors e minorBundles) filtram; a prova negativa removendo o de minorBundles falha em go1.26.5 como esperado.

---

### [D2] Remoção de evidenceGoMinor deixa código morto/skip perdido

- **Área:** `internal/archtest/evidence_list_test.go`

**Motivo:** Não há mais uso; o minor vem do MANIFEST; gofmt e lint limpos.

---



## Veredito e verificação (AGENTS.md §5)

**Veredito: aprovado com ressalvas** (B1 e B2, ambos Baixo, não bloqueiam). Revisado: PR #111, branch `fix/go126-evidence-mutation-workers`, commit 6877bda, achados A1 e M3 do PR #110 (BE-F5-011).

| Verificação | Resultado |
|---|---|
| `go test -race -count=1 -timeout 30s ./...` go1.27.4 | sem FAIL |
| idem `GOTOOLCHAIN=go1.26.5` | sem FAIL; `TestEvidenceListComplete` PASS |
| Prova negativa (sem `f.Unavailable != ""` em `minorBundles`, go1.26.5) | FAIL: `goleak-chan.goroutineleak.go1.26.pprof: 0 arquivos em testdata`; revertida |
| `make lint`, `make doc-check`, `make acervo-check` | 0 issues / ok / OK (75 tarefas) |
| `bash -n tools/mutation/run.sh` | ok |
| MUTATION_WORKERS = 0, -1, abc, "1 2", 08 | mensagem e rc=1 |
| MUTATION_WORKERS ausente / =1 (`detector/rt`) | ok, 45 mortos, 0 sobreviventes; 43 s / 53 s (1 amostra, sem variância) |
| Documentação §7 | cabeçalho de arquivo presente e separado de `package`; tipo e funções novos com godoc; Makefile e script documentam a variável |

Sem conferência: mutation de `analysis/**` e o aborto com 8 workers (B1); CI remoto.
