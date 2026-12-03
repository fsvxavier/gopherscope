# Code Review — PR #112

**PR:** [BE-F5-011: ressalvas B2 e B3 da revisão do PR #110](https://github.com/fsvxavier/gopherscope/pull/112)
**Merge:** `fix/BE-F5-011-ressalvas` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-02 20:40:27

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 1       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **1**.

---

## 🔵 Baixo (1)

### [B1] README sem a seção '## 1.' faz TestNoProposedADR passar em silêncio  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** caso de borda do parser (pedido do orquestrador)
- **Área:** `internal/archtest/release_test.go:187-201 · internal/archtest/release_test.go:206-213`

**📋 Descrição**

proposedRows só acumula linhas depois de um cabeçalho que comece com '## 1.'. Se o título da §1 for renomeado (por exemplo '## Índice') ou a seção sumir, inIndex nunca vira true, proposedRows devolve vazio e TestNoProposedADR passa sem ter verificado nada. Antes do PR a varredura era global e o teste falhava alto nesse cenário.

**💥 Impacto**

Um ADR 🟡 Proposto no índice deixaria de bloquear a release se o cabeçalho da §1 mudar. Não dispara hoje: Arch/ADR/README.md:18 tem '## 1. Índice' (confirmado) e a prova negativa na linha 22 falha como esperado.

**🔁 Como reproduzir**

proposedRows("| a | 🟡 Proposto |\n") devolve 0 linhas (probe descartável rodado e removido). Em TestNoProposedADR, renomear a linha 18 do README para '## Índice' e marcar uma linha da tabela como 🟡 Proposto: o teste passa.

**✅ Exemplo de correção**

```
Em TestNoProposedADR, antes do loop: if !strings.Contains(string(data), "\n## 1.") { t.Fatal("Arch/ADR/README.md sem a seção '## 1.' (índice)") }. Opcional: exigir pelo menos uma linha de tabela na §1.
```

**🧪 Testes de regressão**

TestNoProposedADRRequiresIndexSection: documento sem '## 1.' deve ser rejeitado (extrair a checagem para função que devolva erro e testá-la com README sintético sem §1).

**🔎 Validação**

Leitura do código e probe executado: noSec1=0. Demais bordas OK: '## 10.' não casa com o prefixo '## 1.' (probe: 0); '### 1.1' não encerra a seção (probe: 1, só a linha dentro da §1, a da §2 ignorada); CRLF funciona (probe: 1) porque só se usam HasPrefix/Contains; README real não tem CR (0 ocorrências).

---


## ❌ Descartados (falsos-positivos)

### [D1] '## 10.' confundido com a seção 1

- **Área:** `internal/archtest/release_test.go:191`

**Motivo:** HasPrefix(l, "## 1.") exige o ponto; '## 10.' não casa (probe).

---

### [D2] CRLF quebra o parser

- **Área:** `internal/archtest/release_test.go:190-198`

**Motivo:** Probe com \r\n devolveu 1 linha; sem uso de comparação exata.

---

### [D3] Prova negativa deixou de pegar 🟡 na tabela real

- **Área:** `Arch/ADR/README.md:22`

**Motivo:** Alterado temporariamente (revertido): TestNoProposedADR falhou como esperado; na linha 16 (prosa) passa, como pretendido.

---


## Contexto e verificação (AGENTS.md §5)

- Revisado: PR #112, branch `fix/BE-F5-011-ressalvas`, commit `1e523e4`, tarefa BE-F5-011 (ressalvas B2 e B3 do PR #110).
- `go test -race -timeout 30s ./...` (módulo raiz): verde, nenhum pacote falhou.
- `make lint`: 0 issues (raiz e `tests/live`); `gofmt -l .`: vazio.
- `make doc-check`: ok. `make acervo-check`: ok (65 IDs, 75 tarefas, 75/75 arquivos de tarefa).
- Prova negativa: linha 22 do `Arch/ADR/README.md` (tabela da §1) trocada para 🟡 Proposto faz `TestNoProposedADR` falhar; a mesma troca na prosa (linha 16) passa. Alterações revertidas.
- Documentação (§7): `proposedRows` e o novo teste têm godoc iniciado pelo nome; sem exportados novos.
- B3: `coverage-check` existe no `Makefile` (linha 109).

**Veredito: aprovado com ressalvas** (B1, Baixo, latente: falhar alto quando a §1 não existir).
