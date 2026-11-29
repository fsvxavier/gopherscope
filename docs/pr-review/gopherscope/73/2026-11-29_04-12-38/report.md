# Code Review — PR #73

**PR:** [BE-F4-002: silenciamento e detector do usuário](https://github.com/fsvxavier/gopherscope/pull/73)
**Merge:** `feat/BE-F4-002` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-29 04:12:38

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 2        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 1 | —                             |

Total de achados confirmados: **6**.

---

## 🟠 Alto (2)

### [A1] WithDetectors recusava os detectores nativos, impedindo misturá-los com os do usuário  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `options.go:143-175`

**📋 Descrição**

A validação recusava todo código presente no catálogo, inclusive o dos nativos de detector.Default(). WithDetectors(append(detector.Default(), meu)...), a forma natural de somar, retornava erro; sem ela, o detector do usuário substituía todo o catálogo.

**💥 Impacto**

A tarefa pede 'ordenado junto dos nativos' (RFC-0003 §5 R10) e isso era inalcançável.

**🔁 Como reproduzir**

New(WithDetectors(append(detector.Default(), userDetector{code:"acme.big_response"})...)) => erro 'already in the catalog'.

**✅ Exemplo de correção**

```
aceitar o nativo por tipo+código (reflect.TypeOf igual ao de detector.Default); recusar código repetido e usuário que reutiliza código nativo.
```

**🧪 Testes de regressão**

TestCustomDetectorMixedWithNative (usuário e nativos rodam juntos), TestWithDetectorsRefusals (repetido, nativo reutilizado, nativo duas vezes), TestCustomDetectorValidation.

**🔎 Validação**

Corrigido neste review (commit 1cdf6ee); RFC-0003 §10.1 (f) substitui o 'em aberto'; exemplo custom-detector passa a usar append(detector.Default(), ...).

---

### [A2] findings serializava null em vez de [] quando todo problema era silenciado ou não havia problema  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `detector/suppress.go:ApplySuppressions`

**📋 Descrição**

kept começava nil; sem nenhum achado mantido o JSON saía 'findings': null, contra DER-02 §1 (lista) e contra o README do exemplo healthy.

**💥 Impacto**

Contrato do JSON quebrado para consumidores que iteram findings; TestReadmeCommands de examples/healthy falhava.

**🔁 Como reproduzir**

Rodar make examples após regravar: examples/healthy falha em 'findings.{1,3}\[\]'.

**✅ Exemplo de correção**

```
kept = make([]report.Finding, 0, len(fs))
```

**🧪 Testes de regressão**

TestEmptyFindingsIsEmptyArray; examples/healthy regravado com 'findings': [].

**🔎 Validação**

Reproduzido pelo make examples; corrigido (commit 0482f05).

---

## 🟡 Médio (2)

### [M1] Teste de CLI do critério '--fail-on ignora silenciados' era tautológico  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `cmd/gopherscope/analyze_test.go (TestExitCodeIgnoresSuppressed)`

**📋 Descrição**

O teste montava um Report à mão e chamava worst(); não exercitava --suppress, validação nem exit code.

**💥 Impacto**

Os itens 4 e 5 da revisão (silenciados fora do --fail-on; justificativa obrigatória, exit 1) não tinham prova.

**🔁 Como reproduzir**

Remover o uso de s.cfg.suppressions no CLI: o teste continuava verde.

**✅ Exemplo de correção**

```
Substituído por TestSuppressCLI (fim a fim).
```

**🧪 Testes de regressão**

TestSuppressCLI: baseline --fail-on info => 3; tudo silenciado => 0 e suppressed com razão e regra; razão vazia, código desconhecido, código vazio e JSON não-array => exit 1 com mensagem em stderr.

**🔎 Validação**

Teste novo verde em cmd/gopherscope.

---

### [M2] Exemplos gravados desatualizados na develop e neste PR (página mudou no BE-F4-001 e muda de novo no apêndice)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `examples/*/output*`

**📋 Descrição**

TestReadmeCommands falhava em analyze-offline, chi e outros: 'report.html differs from the page of report.json'.

**💥 Impacto**

make examples vermelho; CI dos exemplos quebrado.

**🔁 Como reproduzir**

make examples na develop.

**✅ Exemplo de correção**

```
make examples-record por exemplo (o script para no primeiro erro e, com | tail, o código de saída some: rodado exemplo a exemplo).
```

**🧪 Testes de regressão**

make examples verde (ver comandos no relatório).

**🔎 Validação**

Regravados em commits separados; diff é só regravação (relatórios, páginas, commands.txt) e examples/analyze-offline/input/cpu.pb.gz, que o próprio -collect regrava.

---

## 🔵 Baixo (2)

### [B1] Silenciamento aplicado em Scope.analyze e não em detector/merge.go; registro faltava  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `gopherscope.go:338`

**📋 Descrição**

A tarefa listava detector/merge.go. ApplySuppressions roda depois de detector.Merge e da fusão final (fuse, que é do módulo raiz), o que é correto para R9: silenciar antes deixaria passar o problema fundido.

**💥 Impacto**

Diferença de Arquivos: sem registro.

**🔁 Como reproduzir**

—

**✅ Exemplo de correção**

```
Registrado em RFC-0003 §10.1 (g).
```

**🧪 Testes de regressão**

TestSuppressAfterMerge, TestSummaryExcludesSuppressed.

**🔎 Validação**

Comportamento correto; só faltava o registro.

---

### [B2] RFC-0012 R7/T7 ainda diz 'sessão failed' para pânico em detector  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão manual (Sonnet 5.5)
- **Área:** `Arch/RFC/RFC-0012-seguranca-e-operacao.md:65,98`

**📋 Descrição**

RFC-0003 §10.1 item 4 (BE-F0-007) e a BE-F2-003 já decidiram que erro e pânico de Detect viram not_evaluated e a sessão continua; o registro (e) do PR cita a diferença com a tarefa. O texto de RFC-0012 R7/T7 continua literalmente divergente e sem nota em §10.1.

**💥 Impacto**

Leitor do RFC-0012 espera sessão failed.

**🔁 Como reproduzir**

—

**✅ Exemplo de correção**

```
Sugestão: nota em RFC-0012 §10.1 apontando RFC-0003 §10.1 item 4 (não editei: fora de Arquivos e é decisão do owner).
```

**🧪 Testes de regressão**

gopherscope_panic_test.go e TestCustomDetector* cobrem o pânico.

**🔎 Validação**

Item 3: o RFC sustenta not_evaluated (RFC-0003 §10.1 item 4); ressalva de registro.

---


## ❌ Descartados (falsos-positivos)

### [D1] CSV ganhou coluna nova

- **Área:** `render/csv`

**Motivo:** render/csv não foi alterado no PR; colunas de DER-02 §5 intactas.

---


## Complemento (AGENTS.md §5)

- **Revisado:** PR #73, branch `feat/BE-F4-002`, tarefa BE-F4-002 (commits locais, sem push).
- **Verificação (worktree):** `make build test lint archtest doc-check acervo-check coverage-check tidy-check rbcheck examples` todos com saída 0; cobertura 98,6% (limiar 98%).
- **Itens pedidos:** (1) mistura nativos+usuário corrigida e registrada em RFC-0003 §10.1 (f); (2) exemplos regravados em commits separados, `make examples` verde; (3) pânico em detector vira `not_evaluated` (RFC-0003 §10.1 item 4, registro (e)); RFC-0012 R7/T7 ainda diz "failed" (B2); (4) silenciados fora de resumo e de `--fail-on`, testados (`TestSummaryExcludesSuppressed`, `TestSuppressCLI`), local registrado em (g); (5) CLI `--suppress`: JSON array, justificativa obrigatória, erro com exit 1, testado; (6) `suppress_*` só em `suppressed` (`TestActiveFindingsHaveNoSuppressFields`), CSV sem alteração.
- **Documentação do código (§7):** `make doc-check` verde; godoc de `WithDetectors` e `ApplySuppressions` atualizado.
- **Veredito: aprovado com ressalvas** (B1 e B2 são de registro, sem impacto de comportamento).
