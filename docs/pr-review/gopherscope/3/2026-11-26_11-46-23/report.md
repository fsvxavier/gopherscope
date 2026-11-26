# Code Review — PR #3

**PR:** [BE-F0-002: CI, lint e teste de arquitetura](https://github.com/fsvxavier/gopherscope/pull/3)
**Merge:** `feat/BE-F0-002` → `feat/BE-F0-001` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 11:46:23

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **7**.

---

## 🟠 Alto (1)

### [A1] Nenhuma execução de CI no GitHub para o PR  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** QA (gh pr checks)
- **Área:** `.github/workflows/ci.yml`

**📋 Descrição**

gh pr checks 3 informa 'no checks reported'; gh api .../actions/runs devolve total_count 0 e o commit não tem check-runs. O YAML é válido (actionlint exit 0) e Actions está habilitado (allowed_actions=all). Causa não identificada (repositório privado; possível falta de minutos/billing ou workflow ainda não registrado por existir só em branch não padrão).

**💥 Impacto**

Os gates de CI (matriz 1.26/1.27, govulncheck, licenças, upload-artifact) nunca foram exercitados remotamente; a Definition of Done pede o CI verde.

**🔁 Como reproduzir**

gh pr checks 3; gh api repos/fsvxavier/gopherscope/actions/runs --jq .total_count

**✅ Exemplo de correção**

```
Owner: conferir Settings > Actions e billing; reenviar o push ou usar workflow_dispatch após o merge do workflow na branch padrão.
```

**🧪 Testes de regressão**

Após o ajuste, gh pr checks 3 deve listar os jobs test (1.26) e test (1.27) verdes.

**🔎 Validação**

Saídas dos comandos acima, executadas na revisão.

---

## 🟡 Médio (2)

### [M1] Suíte archtest quase no limite do -timeout 30s sob Go 1.26  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** QA (matriz local 1.26.0)
- **Área:** `internal/archtest/archtest_test.go:20-60`

**📋 Descrição**

Com GOTOOLCHAIN=go1.26.0, go test -race -count=1 levou 25-28s (go list por fixture/módulo custa ~4s em alguns casos); sob 1.27.4 leva ~3-5s. O -timeout 30s é obrigatório (AGENTS.md §2) e a suíte só cresce.

**💥 Impacto**

Flakiness por timeout na linha 1.26 do CI e em máquinas mais lentas.

**🔁 Como reproduzir**

GOTOOLCHAIN=go1.26.0 go test -race -timeout 30s -count=1 ./internal/archtest/

**✅ Exemplo de correção**

```
t.Parallel() nos testes de topo e nos subtestes de TestFixturesViolate (feito no commit desta revisão: 28s -> ~13s sob 1.26.0).
```

**🧪 Testes de regressão**

A própria suíte com -race -timeout 30s nas duas versões.

**🔎 Validação**

Medido antes e depois com -count=1 sob go1.26.0 e go1.27.4. Corrigido na branch.

---

### [M2] Exceções das regras sem prova (risco de falso positivo)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco de revisão (prova por regra)
- **Área:** `internal/archtest/archtest_test.go`

**📋 Descrição**

Cada regra tinha fixture que a viola, mas nenhum teste provava os casos permitidos (apd em pkg/decimal, vendor em pkg/, x/exp/trace em tracex, pprof/profile em analysis, http.Client em cmd/gopherscope/pkg/httpclient, detector importando analysis). TestRules só roda no módulo real, que ainda não tem esses pacotes.

**💥 Impacto**

Uma regressão que passasse a reprovar o pacote legítimo só apareceria quando a tarefa que o cria entrasse.

**🔁 Como reproduzir**

Remover a exceção de pkg/ em inPkg: nenhum teste falhava.

**✅ Exemplo de correção**

```
TestAllowedImports (adicionado): repositório temporário com os sete casos permitidos; só r1 (esperado para dependências de terceiros no módulo raiz) é tolerado.
```

**🧪 Testes de regressão**

TestAllowedImports.

**🔎 Validação**

Teste novo passa; imprime r1 para pkg/db e pkg/decimal, provando que o go list resolve os pacotes (não é vacuoso). Corrigido na branch.

---

## 🔵 Baixo (4)

### [B1] archtest cobre só import direto dos pacotes do módulo  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Declarado pelo implementador
- **Área:** `internal/archtest/archtest_test.go:310-330`

**📋 Descrição**

checkPackage lê Imports/TestImports/XTestImports de cada pacote do módulo; dependências transitivas de terceiros não são avaliadas. As regras tratam o que o módulo importa e o go.mod direto, então a lacuna é pequena: toda dependência transitiva exige um require que o próprio r1/r5 já enxerga.

**💥 Impacto**

Uma dependência permitida que traga por baixo uma biblioteca proibida (ex.: decimal) passaria por r5 se ficar indireta.

**🔁 Como reproduzir**

Pacote permitido de terceiros que importe shopspring/decimal.

**✅ Exemplo de correção**

```
Se desejado, checar p.Deps de todos os pacotes listados contra bannedDecimal (r5).
```

**🧪 Testes de regressão**

Fixture com replace para módulo local que importa a biblioteca proibida.

**🔎 Validação**

Leitura do código; gravidade baixa aceita.

---

### [B2] doc-check não confere exportado sem comentário  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Aceite da tarefa
- **Área:** `tools/doccheck/check.sh:1-6`

**📋 Descrição**

O Aceite diz que make doc-check falha com exportado sem comentário; o script só confere o cabeçalho. A regra é coberta por make lint (revive exported), verificado: 'exported function F should have comment or be unexported'. O Passo 6 da tarefa já prevê essa divisão e o script a declara.

**💥 Impacto**

Quem rodar só make doc-check não vê exportado sem comentário; o CI roda os dois.

**🔁 Como reproduzir**

Arquivo com cabeçalho e func Exp() {} sem comentário: doc-check exit 0; lint falha.

**✅ Exemplo de correção**

```
Ajustar o texto do Aceite em BE-F0-002.md ou encadear o lint no doc-check.
```

**🧪 Testes de regressão**

n/a

**🔎 Validação**

Prova negativa executada.

---

### [B3] Lista de r6 do depguard (4 prefixos) menor que a do archtest (17)  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco de revisão (seis regras)
- **Área:** `.golangci.yml:80-91; internal/archtest/archtest_test.go (vendorPrefixes)`

**📋 Descrição**

As duas listas divergem; o archtest é o gate completo e o depguard é antecipação no editor.

**💥 Impacto**

Feedback do lint menor que o do teste; sem risco de passar uma violação.

**🔁 Como reproduzir**

Importar github.com/segmentio/kafka-go fora de pkg/: lint não acusa, archtest sim.

**✅ Exemplo de correção**

```
Espelhar a lista no .golangci.yml ou comentar que ela é parcial.
```

**🧪 Testes de regressão**

n/a

**🔎 Validação**

Leitura dos dois arquivos.

---

### [B4] r1 literal reprova apd no módulo raiz  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco de revisão (PRJ-05 §3 r1 x r5)
- **Área:** `internal/archtest/archtest_test.go:checkImport; .golangci.yml (rule root)`

**📋 Descrição**

r1 (só stdlib, pprof/profile, x/exp/trace) e a exceção de r5 (apd em pkg/decimal) conflitam se pkg/decimal nascer no módulo raiz. A implementação segue PRJ-05 §3 literalmente; AGENTS.md exige ADR para dependência nova.

**💥 Impacto**

Quando pkg/decimal for criado no raiz, archtest e depguard falham até haver ADR/ajuste da regra.

**🔁 Como reproduzir**

TestAllowedImports mostra r1 para pkg/decimal.

**✅ Exemplo de correção**

```
Decidir na tarefa que cria pkg/decimal (ADR) e liberar apd em r1 só nesse pacote.
```

**🧪 Testes de regressão**

TestAllowedImports

**🔎 Validação**

Leitura de PRJ-05 §3.

---


## ❌ Descartados (falsos-positivos)

### [D1] forbidigo não acusa fmt.Println

- **Área:** `.golangci.yml`

**Motivo:** Refutado: acusa; a sonda anterior ficou oculta pelo uniq-by-line (uma issue por linha). Confirmado com --enable-only forbidigo.

---

### [D2] Versões de action/ferramenta inexistentes

- **Área:** `.github/workflows/ci.yml`

**Motivo:** Refutado: gh api resolve checkout v7.0.1, setup-go v7.1.0, upload-artifact v7.0.2; go list -m acha golangci-lint v2.14.0, govulncheck v1.10.0, go-licenses v2.0.1; actionlint limpo.

---


---

## Escopo revisado

- PR 3 (https://github.com/fsvxavier/gopherscope/pull/3), branch `feat/BE-F0-002`, base `feat/BE-F0-001` (PR empilhado), commit revisado `6167562`; correções da revisão em `96de505`.
- Tarefa BE-F0-002 (`Arch/Plano/Backend/Tarefas/F0/BE-F0-002.md`). Skills: `anti-hallucination` e `pr-review` (`.claude/skills/pr-review/SKILL.md`).

## Resultados de QA (toolchain 1.27.4; archtest e build/test também com go1.26.0)

| Comando | Resultado |
|---|---|
| `make build test lint archtest coverage-check acervo-check doc-check` | exit 0 (cobertura 0,0%, limiar 0% por desenho) |
| `go vet ./...`, `gofmt -l .`, `go mod tidy && go mod verify` | limpos, sem diff; `go 1.26` no go.mod |
| `golangci-lint config verify`; `golangci-lint linters` | config válida (v2.14.0); ativos: depguard, errcheck, forbidigo, govet, ineffassign, revive, staticcheck, unused |
| `GOTOOLCHAIN=go1.26.0` build, test -race, archtest, doc-check | ok (archtest 28s -> ~13s após M1) |
| `actionlint .github/workflows/ci.yml` | exit 0 |
| `govulncheck ./...` (v1.10.0), `go-licenses report ./...` (v2.0.1) | sem vulnerabilidades; relatório gerado |
| versões de action (`gh api .../git/ref/tags/<v>`) | checkout v7.0.1, setup-go v7.1.0, upload-artifact v7.0.2 existem |
| `gh pr checks 3` | "no checks reported"; 0 execuções (ver A1) |

Provas negativas (tudo restaurado, `git status` limpo): `bad.go` de `r3_detector` copiado para `detector/cpu/` faz `make archtest` falhar com `r3: detector/cpu importa .../collector` e `make lint` falhar no depguard; arquivo sem cabeçalho faz `doc-check` sair 1; exportado sem comentário é reprovado por `revive` no `make lint`; `database/sql` fora de `pkg/` é reprovado pelo depguard.

As treze fixtures de `TestFixturesViolate` passam (r1 a r6, inclusive `r5_banned` por `_test.go`, `r5_gomod` e `r6_httpclient`); `TestBannedListComplete` e `TestRulesAllModules` passam. Todo `go test` do Makefile e do ci.yml usa `-race -timeout 30s`.

## Diferenças declaradas pelo implementador

- `internal/archtest/doc.go` e `tools/checktree.sh` fora de `Arquivos:`: aceitas (exigidas por `doc-check` e `checktree`).
- `$$(gofmt -l .)` no Makefile: correto (escape do make).
- `doc-check` no CI: acréscimo benigno.
- Só import direto: B1 (Baixo). Matriz 1.26: rodada localmente por esta revisão (go1.26.0).

## Documentação do código (AGENTS.md §7, inglês)

Cabeçalho em todo `.go` (`make doc-check` ok); `doc.go` de `internal/archtest` com cabeçalho; funções e variáveis do teste com comentário godoc em inglês iniciado pelo nome; `revive exported` ativo e provado. Sem pendência.

## Veredito

**Aprovado com ressalvas.** Ressalvas: A1 (CI sem execução no GitHub; o owner confere Actions/billing) e os itens Baixo B1 a B4. M1 e M2 foram corrigidos no commit `96de505`; a branch `feat/BE-F0-003` está empilhada sobre esta e precisa de rebase.
