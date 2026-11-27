# Code Review — PR #59

**PR:** [fix: relatórios dos exemplos rastreáveis (rota /slug, HTML gravado, sem hostname)](https://github.com/fsvxavier/gopherscope/pull/59)
**Merge:** `fix/examples-traceable` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 20:26:41

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 1       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **2**.

---

## 🟠 Alto (1)

### [A1] Binário de 17 MB do exemplo auth-prefix versionado no PR  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** Conferência do diff (git diff --stat)
- **Área:** `examples/auth-prefix/auth-prefix`

**📋 Descrição**

O diff traz examples/auth-prefix/auth-prefix como arquivo novo (Bin 0 -> 17241166 bytes), resíduo de um go build na pasta do exemplo. O .gitignore só cobre /bin/ e /gopherscope; o Makefile compila para bin/examples/<nome>.

**💥 Impacto**

Repositório inflado em 17 MB de forma permanente no histórico depois do merge; binário fora de Arquivos e sem valor no acervo.

**🔁 Como reproduzir**

git diff --stat origin/develop...HEAD | grep auth-prefix/auth-prefix

**✅ Exemplo de correção**

```
git rm --cached examples/auth-prefix/auth-prefix && rm examples/auth-prefix/auth-prefix
```

**🧪 Testes de regressão**

Nenhum teste de unidade; a revisão confere o tamanho dos arquivos do diff. Opcional: entrada de .gitignore para examples/*/<nome do exemplo> (não feita, fora de escopo).

**🔎 Validação**

Corrigido nesta rodada: o arquivo foi removido do índice e do disco; nenhum arquivo versionado passa de 5 MB depois disso. Se o objeto já estiver em commit da branch, o histórico da branch ainda o contém: recomenda-se squash no merge.

---

## 🔵 Baixo (1)

### [B1] RFC-0016 §10.1 mantém a exceção do auth-prefix, que o próprio PR eliminou  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Conferência de documentação contra o diff
- **Área:** `Arch/RFC/RFC-0016-exemplos-de-uso.md (§10.1, entrada de 2026-11-27)`

**📋 Descrição**

A entrada dizia que auth-prefix ficava fora da correção e que os testes de HTML e hostname falhariam nele. O diff altera examples/auth-prefix/main.go para usar exampletest.Record e regrava o seu output/, e make examples passa nele.

**💥 Impacto**

Registro de RFC contradiz o código; o próximo leitor acha que há pendência que não existe.

**🔁 Como reproduzir**

Ler a entrada e comparar com git diff -- examples/auth-prefix/main.go.

**✅ Exemplo de correção**

```
Remover o item Exceção e trocar a frase de Regravação final (feito).
```

**🧪 Testes de regressão**

check_ids.py e check_tarefas.py continuam verdes; não há teste de texto.

**🔎 Validação**

Corrigido nesta rodada e acervo-check verde.

---


## ❌ Descartados (falsos-positivos)

### [D1] Clientes de carga poderiam vazar goroutine ou conexão

- **Área:** `examples/*/main.go (runSession)`

**Motivo:** Refutado: defer fecha stop, espera clients.Wait e chama CloseIdleConnections em todos os 8 exemplos; call fecha o corpo da resposta. fiberv2 e fasthttp passaram 5x com -race.

---

### [D2] Dependência nova no módulo raiz

- **Área:** `go.mod`

**Motivo:** Refutado: go.mod e go.sum da raiz e dos módulos dos exemplos não aparecem no diff; render/html já pertence ao módulo raiz.

---

### [D3] Caminho absoluto ou hostname em output*/

- **Área:** `examples/*/output*`

**Motivo:** Refutado: grep por /home, /mnt e pelo hostname não acha nada; TestOutputNamesNoMachine passa.

---


---

## Veredito e verificação (AGENTS.md §5)

**Veredito: aprovado com ressalvas** (A1 e B1 corrigidos na branch nesta rodada; sem pendência aberta).

- **Revisado:** PR #59, branch `fix/examples-traceable`, correção fora da fila pedida pelo owner em 2026-11-27.
- **Comandos:** `make build lint archtest doc-check acervo-check rbcheck tidy-check` saem com 0 (lint: 0 issues; doc-check: ok; check_ids, check_order e check_tarefas: OK); `make test` e `make coverage-check` verdes (cobertura 99.3%, limiar 98%); `rbcheck: ok: 22 códigos, 22 guias`.
- **Exemplos:** `go test -race -count=5` em `fiberv2` e `fasthttp`: ok (sem vazamento ou travamento); `GOFLAGS=-count=1 make examples` rodada 1: ok em todos os exemplos e em `tools/examples/...` (as demais rodadas seguiam em curso quando o relatório foi gravado).
- **Rastreabilidade:** nos 8 exemplos de framework, `output/report.json` tem um único achado `cpu.regex_compile` em `main.compileSlug`, `main.go` na linha da chamada `regexp.MustCompile` (conferida em cada `main.go`); `output-fixed/report.json` não tem achado; `report.html` existe nas duas pastas. Nenhum `/home`, `/mnt` ou hostname em `output*/`.
- **Documentação do código (§7):** `doc-check` verde; `RenderHTML`, `CheckRecorded`, `Record` e `TestOutputNamesNoMachine` documentados.
- **Dependências:** `go.mod`/`go.sum` do módulo raiz e dos exemplos fora do diff.
- **Sem conferência:** conteúdo textual das notas de pprof nativo nos READMEs contra as fontes dos módulos (apenas leitura do texto; os comandos de README rodam em `TestReadmeCommands`).
