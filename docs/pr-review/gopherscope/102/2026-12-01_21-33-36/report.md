# Code Review — PR #102

**PR:** [fix(archtest): r6 aceita o cliente HTTP do wrapper tests/live/pkg/](https://github.com/fsvxavier/gopherscope/pull/102)
**Merge:** `fix/archtest-live-http` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-01 21:33:36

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

### [M1] A exceção HTTP em tests/live/pkg/ não tem base no ADR-0022 nem no AGENTS.md §3, que continuam dizendo que o único HTTP externo é o do `gopherscope collect`  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco: coerência com ADR-0017 §11, ADR-0022 e AGENTS.md §3
- **Área:** `internal/archtest/archtest_test.go:449-451 · internal/archtest/archtest_test.go:470 · Arch/ADR/backend/ADR-0022-testes-ao-vivo-com-container.md (itens 3 e 12) · AGENTS.md:64`

**📋 Descrição**

O comentário novo cita 'ADR-0022; AGENTS.md §3' como fundamento. O ADR-0022 só autoriza dois wrappers em tests/live/pkg/: `pgdb` (driver pgx, item 3) e `ctr` (harness de container); o item 12 diz que r6 vale no satélite e que `pgx` só entra por `pkg/`. Nada ali menciona um cliente HTTP, nem o wrapper `stack`. O AGENTS.md §3 diz que 'o único HTTP externo é o do `gopherscope collect`, que passa pelo wrapper `cmd/gopherscope/pkg/httpclient`' e manda abrir ADR para qualquer infraestrutura nova. A forma (HTTP externo só por wrapper em `pkg/`) é coerente com ADR-0017 §11, mas a exceção é concedida a um wrapper que nenhum ADR descreve, e a citação do comentário não confere com o texto dos documentos.

**💥 Impacto**

O teste de arquitetura passa a ser mais permissivo do que o acervo documenta; o próximo revisor lê ADR-0022 e AGENTS.md §3 e conclui que o teste está errado. Não quebra comportamento.

**🔁 Como reproduzir**

grep -n 'HTTP' Arch/ADR/backend/ADR-0022-testes-ao-vivo-com-container.md (nenhum item sobre cliente HTTP em tests/live/pkg/); sed -n 64p AGENTS.md.

**✅ Exemplo de correção**

```
Registrar a decisão sem editar ADR aceito: entrada em RFC-0017 §10.1 (ou novo ADR que complemente o ADR-0022) dizendo que `tests/live/pkg/stack` é o wrapper do cliente HTTP dos backends da stack, e ajustar o comentário para citar essa entrada em vez de 'ADR-0022; AGENTS.md §3'. Atualizar a frase de AGENTS.md §3 sobre o único HTTP externo.
```

**🧪 Testes de regressão**

Nenhum teste novo; o TestLiveHTTPWrapper desta rodada já cobre o comportamento.

**🔎 Validação**

Leitura de ADR-0022 (itens 3, 5 e 12), ADR-0017 §11 e AGENTS.md:64.

---

## 🔵 Baixo (2)

### [B1] O prefixo `tests/live/pkg/` é mais largo do que o necessário; basta `tests/live/pkg/stack/`  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco: a exceção é estreita o bastante?
- **Área:** `internal/archtest/archtest_test.go:470`

**📋 Descrição**

Hoje só `tests/live/pkg/stack/client.go` usa `net/http` (Client, NewRequestWithContext). Os outros dois wrappers, `ctr` e `pgdb`, não deveriam abrir HTTP: o `ctr` sobe container e o `pgdb` abre `database/sql`. A exceção por prefixo deixa um futuro `tests/live/pkg/qualquer` abrir um `http.Client` sem passar pela revisão. A exceção irmã, `cmd/gopherscope/pkg/httpclient/`, nomeia o pacote exato.

**💥 Impacto**

Regra mais frouxa do que o caso real; sem efeito hoje.

**🔁 Como reproduzir**

Criar tests/live/pkg/ctr/x.go com `var _ = &http.Client{}`: o checkHTTPClient não reclama.

**✅ Exemplo de correção**

```
-strings.HasPrefix(rel, "tests/live/pkg/")
+strings.HasPrefix(rel, "tests/live/pkg/stack/")
```

**🧪 Testes de regressão**

O TestLiveHTTPWrapper e a fixture r6_live_http (commit 2cd85eb) já provam o wrapper `stack` aceito e `tests/live/leak` reprovado; ao estreitar, acrescentar `tests/live/pkg/ctr/x.go` à fixture como violação.

**🔎 Validação**

grep em tests/live: só `pkg/stack/client.go` e o `idle_live_test.go` (arquivo _test, que a regra já ignora) usam net/http.

---

### [B2] A mensagem da violação HTTP ainda diz 'fora de cmd/gopherscope/pkg/httpclient'  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco: clareza do diagnóstico
- **Área:** `internal/archtest/archtest_test.go:493 · internal/archtest/archtest_test.go:449`

**📋 Descrição**

Com a exceção nova há dois lugares permitidos, mas a mensagem (`usa http.Client fora de cmd/gopherscope/pkg/httpclient`) e a primeira linha do godoc citam só um. Quem violar em tests/live/leak lê uma mensagem que não menciona o wrapper de lá.

**💥 Impacto**

Diagnóstico impreciso; nenhum efeito sobre o resultado.

**🔁 Como reproduzir**

go test ./internal/archtest/ -run TestLiveHTTPWrapper com a exceção removida mostra a mensagem.

**✅ Exemplo de correção**

```
"... fora de cmd/gopherscope/pkg/httpclient e de tests/live/pkg/"
```

**🧪 Testes de regressão**

Nenhum; as fixtures conferem só o prefixo `r6: <caminho>`.

**🔎 Validação**

Saída da prova negativa desta rodada: 'r6: tests/live/pkg/stack/client.go usa http.Client fora de cmd/gopherscope/pkg/httpclient'.

---


## ❌ Descartados (falsos-positivos)

### [D1] A exceção deixaria passar http.Client em tests/live fora de pkg/

- **Área:** `internal/archtest/archtest_test.go:470`

**Motivo:** Refutado: o prefixo exige `tests/live/pkg/`; a fixture r6_live_http (tests/live/leak) é reprovada e o TestLiveHTTPWrapper prova isso. Removendo a exceção, o mesmo teste falha no wrapper, então ele distingue os dois lados.

---

### [D2] checkHTTPClient não alcança satélite

- **Área:** `internal/archtest/archtest_test.go:452`

**Motivo:** Refutado: ele caminha a raiz inteira (exceto testdata, vendor e pastas ocultas) e o caminho relativo de tests/live/... aparece na violação.

---


---

## Complemento da revisão (AGENTS.md §5)

**Revisado:** PR #102, branch `fix/archtest-live-http` (HEAD `d0a6440` + commit `2cd85eb` desta revisão), base `develop`. Não é tarefa do Plano: corrige o `TestRules` (r6), vermelho em `develop` depois do PR #101. Skills lidas na íntegra: `anti-hallucination`, `pr-review`, `golang-testing`.

**Veredito: aprovado com ressalvas.** A correção funciona e é pequena. A ressalva M1 (a exceção não tem base escrita no ADR-0022 nem no AGENTS.md §3) e a B1 (estreitar para `tests/live/pkg/stack/`) devem ser tratadas ou registradas antes do merge.

### A exceção é coerente e estreita o bastante?

- **Coerente com a forma do ADR-0017 §11 e do AGENTS.md §3:** HTTP externo só entra por wrapper em `pkg/`; `tests/live/pkg/stack` é um wrapper em `pkg/`. O ADR-0022 item 12 mantém r3 a r6 no satélite, e a metade do driver (`vendorPrefixes` + `inPkg`) já aceita `tests/live/pkg/`.
- **Sem base escrita:** o ADR-0022 (itens 3, 5, 12) só descreve os wrappers `pgdb` e `ctr`; o AGENTS.md §3 ainda diz que o único HTTP externo é o do `gopherscope collect`. O comentário novo cita os dois como fundamento, e eles não dizem isso (M1).
- **Deveria ser só `tests/live/pkg/stack/`?** Sim (B1): só `stack/client.go` usa `http.Client`; o prefixo largo libera `ctr` e `pgdb` e qualquer wrapper futuro. A exceção irmã nomeia o pacote exato (`cmd/gopherscope/pkg/httpclient/`).

### Teste acrescentado nesta revisão

Fixture `internal/archtest/testdata/r6_live_http` (módulo raiz fictício + satélite `tests/live`): `tests/live/pkg/stack/client.go` com `http.Client` (permitido) e `tests/live/leak/leak.go` com `http.Client` (violação). `TestLiveHTTPWrapper` exige a violação `r6: tests/live/leak...` e nenhuma violação que cite `tests/live/pkg/`; `t.Parallel()`, sem estado compartilhado.

### Resultados

| Verificação | Resultado |
|---|---|
| `go test -race -timeout 30s ./internal/archtest/` | ok (10,6 s) |
| `go test -race -run TestLiveHTTPWrapper -v` | PASS |
| prova negativa: removida a exceção `tests/live/pkg/` de `checkHTTPClient` | `TestLiveHTTPWrapper` FAIL: `r6: tests/live/pkg/stack/client.go usa http.Client fora de cmd/gopherscope/pkg/httpclient`; exceção restaurada, teste volta a passar |
| `make lint` (quatro módulos), `gofmt -l`, `go vet ./internal/archtest/` | 0 issues |
| `make doc-check` | ok |
| `python3 Arch/_tools/check_ids.py Arch` | ok (65 IDs registrados, 191 arquivos) |

### Documentação do código (§7)

O novo teste e o arquivo da fixture têm godoc e cabeçalho separado de `package`; `make doc-check` ok. Regra de detector: não se aplica.

### Skills aplicadas

`anti-hallucination`: ADR-0017 §11, ADR-0022 (itens 3, 12) e AGENTS.md §3 lidos na fonte antes de afirmar; a prova negativa foi rodada, não presumida. `pr-review`: passos 0 a 9 (relatório em `docs/pr-review/gopherscope/102/<timestamp>/`, comentário com `--comment`). `golang-testing`: `t.Parallel()`, teste nomeado pelo comportamento, fixture em vez de lógica de teste duplicada, prova de que o teste falha sem a correção.

### Sem conferência

CI remoto não consultado. Não rodei `make live-dashboards`.
