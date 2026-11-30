# Code Review — PR #63

**PR:** [BE-F2-010: documentação de integração e de segurança e teste ponta a ponta](https://github.com/fsvxavier/gopherscope/pull/63)
**Merge:** `feat/BE-F2-010` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-28 00:18:30

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 5       | P3 — quando possível          |
| ❌ Descartados | 1 | —                             |

Total de achados confirmados: **7**.

---

## 🟠 Alto (1)

### [A1] Alvo make e2e, job e2e no CI, CHANGELOG e tag v0.2.0 não entregues  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** revisão manual contra o diff
- **Área:** `Makefile · .github/workflows/ci.yml · Arch/Plano/Backend/Tarefas/F2/BE-F2-010.md:13,46-48`

**📋 Descrição**

A tarefa produz make e2e, job e2e no CI e linha da v0.2.0 no CHANGELOG, e a Verificação roda make e2e. O implementador não os criou porque Makefile, .github e CHANGELOG.md não estão em Arquivos. O gate da F2 (roadmap §4) exige teste E2E verde, mas nada o roda no CI.

**💥 Impacto**

O E2E nunca roda no CI: uma regressão de adaptador passa despercebida. A Verificação da tarefa (make e2e) falha com 'No rule to make target'.

**🔁 Como reproduzir**

make e2e

**✅ Exemplo de correção**

```
Proposta (não aplicada, fora de Arquivos): e2e: examples
	go test -tags=e2e -race -timeout 30s -count=1 ./tools/e2e/... ; job e2e no ci.yml com needs dos jobs de módulo, rodando make e2e. Decisão do owner: ampliar Arquivos ou abrir tarefa.
```

**🧪 Testes de regressão**

Rodar make e2e; no CI, conferir o job e2e.

**🔎 Validação**

Makefile lido: não há alvo e2e; ls .github/workflows: ci.yml e mutation.yml.

---

## 🟡 Médio (1)

### [M1] README.md dizia que a biblioteca ainda não lê perfis nem encontra problemas  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual contra o diff
- **Área:** `README.md:9-11`

**📋 Descrição**

A nota de estado era da F0 e contradizia o início rápido, o resto do README e o PLANO_STATUS (F0, F1 e F2 salvo esta tarefa concluídas; F3 com BE-F3-005 a 007).

**💥 Impacto**

Quem integra lê que o produto não funciona.

**🔁 Como reproduzir**

Ler o README da raiz.

**✅ Exemplo de correção**

```
Corrigido no commit 80f57d8: nota reescrita com o estado de PLANO_STATUS.md; a v0.2.0 consta como pendente da integração e da tag.
```

**🧪 Testes de regressão**

make acervo-check e leitura do texto contra PLANO_STATUS.md.

**🔎 Validação**

PLANO_STATUS.md: 9 tarefas F0, 19 F1, 11 F2, 3 F3 concluídas; seção Marcos fechados vazia.

---

## 🔵 Baixo (5)

### [B1] Doc e comentários do idioma de ?lang= divergem do código (es-ES)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual contra o diff
- **Área:** `README.md:94 · httpapi/handler.go:33 · httpapi/routes.go:235`

**📋 Descrição**

routes.go usa html.Langs() (inclui es-ES, ADR-0025), mas o README e dois comentários godoc citavam só pt-BR e en-US. docs/integration.md e docs/security.md já estavam corretos na branch (pt-BR, en-US, es-ES).

**💥 Impacto**

Documentação enganosa sobre um idioma suportado.

**🔁 Como reproduzir**

grep -n 'en-US' README.md httpapi/handler.go httpapi/routes.go

**✅ Exemplo de correção**

```
Corrigidos os três pontos no commit 80f57d8 (comentários em httpapi: diferença fora de Arquivos, só comentário).
```

**🧪 Testes de regressão**

Nenhum teste novo: ajuste de comentário e de texto; httpapi e raiz seguem verdes.

**🔎 Validação**

options.go:60 WithLang e httpapi/routes.go:296 slices.Contains(html.Langs(), l).

---

### [B2] Doc não descrevia a precedência do prefixo público  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual contra o diff
- **Área:** `docs/integration.md:50-60 · httpapi/basepath.go:46-70`

**📋 Descrição**

Config.BasePath (só do pacote httpapi; gopherscope.New não o define, gopherscope.go:78-88) vence o X-Forwarded-Prefix, que vence o prefixo de montagem. A doc só citava o cabeçalho.

**💥 Impacto**

Integrador não sabe qual prefixo vale.

**🔁 Como reproduzir**

Ler a seção Prefixo de montagem e proxy reverso.

**✅ Exemplo de correção**

```
Acrescentada a ordem BasePath, cabeçalho (com WithTrustProxy), montagem, caminho (commit 80f57d8).
```

**🧪 Testes de regressão**

TestDocsMatchExamples segue verde.

**🔎 Validação**

httpapi/basepath.go basePath(): ordem lida no código.

---

### [B3] E2E não conferia ausência de URL externa na página servida  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual contra o diff
- **Área:** `tools/e2e/frameworks_test.go:236-242`

**📋 Descrição**

O gate da F2 exige página sem URL externa; só o teste unitário de render/html (TestNoExternalResource) cobria isso, com relatório sintético.

**💥 Impacto**

Regressão no adaptador ou no handler não seria pega ponta a ponta.

**🔁 Como reproduzir**

Injetar src=https://x em uma página.

**✅ Exemplo de correção**

```
Acrescentado externalURL (mesma regex de render/html T2) sobre a página do relatório nos oito frameworks.
```

**🧪 Testes de regressão**

TestFrameworks/<nome> falha com 'external resource'.

**🔎 Validação**

go test -tags=e2e ... ok em 2,56 s.

---

### [B4] Binário ausente derruba também TestSameBehavior e TestNoOrphans  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão manual contra o diff
- **Área:** `tools/e2e/frameworks_test.go:213,305,320`

**📋 Descrição**

A mensagem de TestFrameworks é clara ('run make examples before the e2e tests'), mas dois testes seguintes falham em cascata com 'N examples observed'.

**💥 Impacto**

Ruído; a causa está na primeira linha.

**🔁 Como reproduzir**

mv bin/examples/gin /tmp; go test -tags=e2e ./tools/e2e/

**✅ Exemplo de correção**

```
Opcional: TestSameBehavior e TestNoOrphans fazerem t.Skip quando TestFrameworks falhou; ou o alvo make e2e depender de examples (A1).
```

**🧪 Testes de regressão**

—

**🔎 Validação**

Reproduzido: 3 FAIL, a causa na primeira.

---

### [B5] Tarefa diz sete frameworks; o teste roda oito  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual contra o diff
- **Área:** `Arch/Plano/Backend/Tarefas/F2/BE-F2-010.md:42`

**📋 Descrição**

echo v4 e v5 e fiber v2 e v3 são exemplos separados (ADR-0024); o texto da tarefa e da Verificação ('ok: 7 frameworks') está desatualizado. Também cita cover-check; o alvo é coverage-check.

**💥 Impacto**

Divergência documental; sem efeito no código.

**🔁 Como reproduzir**

—

**✅ Exemplo de correção**

```
Corrigir o texto da tarefa na entrega.
```

**🧪 Testes de regressão**

—

**🔎 Validação**

Makefile: alvo coverage-check.

---


## ❌ Descartados (falsos-positivos)

### [D1] docs/integration.md e security.md dizem só pt-BR e en-US

- **Área:** `docs/integration.md:258 · docs/security.md:99`

**Motivo:** Refutado: ambos já listam pt-BR, en-US e es-ES. O erro estava no README.md:94 e em comentários godoc.

---


---

## Veredito e conferência (AGENTS.md §5)

**Veredito: aprovado com ressalvas.** A ressalva é A1 (alvo `make e2e`, job `e2e` no CI, CHANGELOG e tag `v0.2.0`, fora de `Arquivos`): o owner decide ampliar o escopo ou abrir tarefa; a tag só depois disso e do merge. Tarefa BE-F2-010, branch `feat/BE-F2-010`, commit de revisão `80f57d8`.

**Comandos (todos exit 0):** `make build test lint archtest doc-check acervo-check coverage-check rbcheck tidy-check` (cobertura 99,3%, limiar 98%; rbcheck 22 códigos, 22 guias); `make examples`; `go test -tags=e2e -race -timeout 30s -count=1 ./tools/e2e/...` (ok, 2,56 s, oito exemplos); `go test -race` nos seis módulos `adapters/*` (ok).

**Gate da F2 (`roadmap.md` §4):**

| Item | Resultado |
|---|---|
| E2E verde nos frameworks | OK localmente (oito exemplos); não roda no CI (A1) |
| Sem autorizador, toda rota devolve 403 | OK em `httpapi` `TestClosedByDefault` (todas as rotas de RFC-0009 §4.2); o E2E confere `GET /` sem token |
| Página sem URL externa | OK em `render/html` `TestNoExternalResource`; E2E passou a conferir a página servida (B3) |

**Documentação do código (§7):** `make doc-check` ok; comentários godoc ajustados em `httpapi/handler.go` e `httpapi/routes.go` (fora de `Arquivos`, só comentário).
