# Code Review — PR #42

**PR:** [BE-F2-005: página inicial, tabelas de topo, limites e apêndice](https://github.com/fsvxavier/gopherscope/pull/42)
**Merge:** `feat/BE-F2-005` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 06:50:05

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 5 | —                             |

Total de achados confirmados: **5**.

---

## 🟡 Médio (1)

### [M1] GET /sessions/{id}/report sem Accept de HTML deixou de dar 409 (contrato de RFC-0009 §4.2)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** contrato RFC-0009 §4.2 x §10.1
- **Área:** `httpapi/routes.go:237 · httpapi/handler_test.go:155`

**📋 Descrição**

A revisão registrada em RFC-0009 §10.1 (BE-F2-005, item 3) diz que quem pede JSON (Accept sem text/html) continua com 409 not_ready. O código só mantinha o 409 se o Accept contivesse application/json explicitamente (wantsJSON). Um cliente sem Accept ou com */* (curl, script de polling) passou a receber 200 com a página de espera. O teste TestReportReadiness antigo (sem Accept, 409) foi alterado para injetar Accept: application/json, o que escondeu a mudança.

**💥 Impacto**

Script que consulta o relatório até sair de 409 trata o 200 da página de espera como relatório pronto e lê HTML como JSON/relatório.

**🔁 Como reproduzir**

curl -i http://host/sessions/<id>/report durante a sessão: antes 409, na PR 200 text/html.

**✅ Exemplo de correção**

```
if !wantsHTML(r) && !ready(w, e) { return }  (remove wantsJSON)
```

**🧪 Testes de regressão**

TestReportReadiness agora cobre Accept application/json, */* e ausente (409) e text/html (200 com meta refresh).

**🔎 Validação**

Corrigido no commit 9faab8e; mutação 'sem 409' e 'sempre 409' mortas; make test verde.

---

## 🔵 Baixo (4)

### [B1] Apêndice lista as dependências do processo que renderiza, não do que foi perfilado  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** RFC-0010 §3 linha 6 / segurança
- **Área:** `render/html/render.go:297-307`

**📋 Descrição**

depRows lê debug.ReadBuildInfo do processo que chama Render. No uso embutido é o processo perfilado (correto). No CLI sobre um .pprof (BE-F4) seriam as dependências do CLI, o que induz a erro. Não trata Replace. Os caminhos de módulo privados da empresa aparecem na página (atrás da autorização de ADR-0011). Build info não traz flags, variáveis de ambiente nem VCS além do que está em Settings, e a página só usa Deps: não vaza linha de comando.

**💥 Impacto**

Informação incorreta no CLI offline; exposição de nomes de módulos internos a quem já tem acesso ao relatório.

**🔁 Como reproduzir**

Renderizar o relatório de um perfil gravado por outro binário.

**✅ Exemplo de correção**

```
Gravar as dependências no Report no momento da coleta (campo opcional) e deixar a página ler dele; até lá, documentar a limitação no godoc de depRows.
```

**🧪 Testes de regressão**

Teste com Report que traz Deps próprios e readBuildInfo diferente: a página usa o do Report.

**🔎 Validação**

Leitura de código; sem reprodução porque o CLI não existe ainda. Tratar na BE-F4 ou registrar em RFC-0010 §10.1.

---

### [B2] Corte de R9 não é um teto: só as tabelas de topo encolhem  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** RFC-0010 §5 R9
- **Área:** `render/html/render.go:92-105`

**📋 Descrição**

Se a página reduzida ainda passar de html.max_html_bytes (muitos problemas, pilhas, dependências), ela é escrita assim mesmo e sem aviso de que o limite não foi alcançado. Hoje R5 limita as tabelas a 20 linhas, então o corte quase não pesa; o peso está nos cartões.

**💥 Impacto**

A garantia de R9 (a página não passa do limite) só vale enquanto os problemas couberem.

**🔁 Como reproduzir**

Report com milhares de problemas e max_html_bytes pequeno.

**✅ Exemplo de correção**

```
Após o corte, se ainda passar, acrescentar aviso 'limite não alcançado' ou cortar pilhas/exemplares; decidir em RFC-0010 §10.1.
```

**🧪 Testes de regressão**

TestMaxBytes com problemas em número que excede o limite mesmo cortado.

**🔎 Validação**

Leitura de código de Render (um único corte, sem segunda verificação).

---

### [B3] Totals: chave por Name ou por Name/Unit (furo 7) fica com a página lendo as duas  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** furo do acervo 7
- **Área:** `render/html/top.go:33-41 · analysis/profiles.go`

**📋 Descrição**

analysis grava Totals por Name; o godoc de SampleType e DER-02 dizem Name/Unit. A página lê as duas, o que é robusto, mas o contrato de JSON segue ambíguo.

**💥 Impacto**

Consumidor do JSON que seguir DER-02 não acha o total.

**🔁 Como reproduzir**

Ler report.json e procurar totals['cpu/nanoseconds'].

**✅ Exemplo de correção**

```
Recomendação: manter Name como chave (os nomes de tipo de amostra são únicos dentro de um perfil do pprof) e corrigir o doc de SampleType e DER-02 para Name. Mudar a chave para Name/Unit alteraria o JSON publicado (DER-02 §5 é contrato) e pediria SchemaVersion 2, goldens e exportadores; a leitura dupla da página pode ficar até o owner decidir.
```

**🧪 Testes de regressão**

Teste de report que fixa a chave de Totals.

**🔎 Validação**

grep em analysis/profiles.go e DER-02; decisão do owner.

---

### [B4] Erro do formulário sem script aparece como JSON no navegador  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** RFC-0010 §5 R2
- **Área:** `httpapi/routes.go:118-157`

**📋 Descrição**

POST /sessions pelo formulário que recebe 400, 409 ou 429 responde o JSON de §6 (registrado no §10.1, item 2). Sem script, a pessoa vê JSON cru em vez de uma página. É o que o registro diz, então não é desvio; é a aresta de usabilidade.

**💥 Impacto**

Mensagem de ocupado ou de limite pouco legível para quem usa só o formulário (a página inicial já desabilita o botão quando ocupado).

**🔁 Como reproduzir**

Enviar o formulário com a janela 'abc'.

**✅ Exemplo de correção**

```
Para form+Accept HTML, renderizar uma página de erro curta com link de volta, em tarefa posterior.
```

**🧪 Testes de regressão**

TestCreateForm com Accept HTML espera página no lugar do JSON.

**🔎 Validação**

TestCreateForm confere o JSON hoje.

---


## ❌ Descartados (falsos-positivos)

### [D1] CSRF/origem no formulário urlencoded

- **Área:** `httpapi/handler.go:74`

**Motivo:** Refutado: securityHeaders(authorize(checkOrigin(api))) vale para todo POST sem olhar o Content-Type. Prova: TestCreateFormRefusals (novo) falha se checkOrigin ou authorize saem da cadeia.

---

### [D2] Location relativo do 303 quebra sob BasePath

- **Área:** `httpapi/routes.go:152`

**Motivo:** Refutado: sessions/{id}/report resolvido contra /<prefixo>/sessions dá /<prefixo>/sessions/{id}/report. Prova: TestFormRedirectUnderPrefix (novo).

---

### [D3] Limite de corpo não vale para formulário

- **Área:** `httpapi/routes.go:361`

**Motivo:** Refutado: MaxBytesReader é aplicado antes de ParseForm; a mutação que o remove falha TestCreateForm.

---

### [D4] template.HTML novo, recurso externo ou hash de CSP quebrado

- **Área:** `render/html/templates`

**Motivo:** Refutado: nenhum template.HTML/JS/URL no diff, nenhuma URL http(s) nas páginas gravadas, digestSource do style da página inicial confere com StyleSource (index_test.go:219).

---

### [D5] Tabela de topo diverge do pprof

- **Área:** `render/html/top.go`

**Motivo:** Refutado: go tool pprof -top -unit=ns no perfil gravado dá os mesmos cinco valores e a mesma ordem; a parcela confere (5,31%, 4,90%...).

---


---

## Complemento (AGENTS.md §5)

**Revisado:** PR #42, branch `feat/BE-F2-005` (base `develop`), tarefa BE-F2-005, contra RFC-0010 §3, R5, R7, R9, §6, RFC-0009 §4.2, §10.1, DER-02 §4-§5. Skill anti-hallucination invocada antes; skill `/pr-review` lida em `.claude/skills/pr-review/SKILL.md`.

**Veredito: aprovado com ressalvas.** M1 corrigido na própria branch (commit `9faab8e`). B1 a B4 ficam registrados para o owner e para tarefas seguintes.

**Validadores (rodados no worktree):** `make build test lint archtest doc-check acervo-check integration` verdes; `make coverage-check` verde na segunda rodada (a primeira falhou em `TestGoroutineEnds`, teste de contagem de goroutines que não faz parte do diff, flaky sob carga; 5 repetições isoladas passaram). `go test -race -timeout 30s -cover ./render/html/ ./httpapi/ ./analysis/ ./report/`: 99,4%, 99,7%, 99,4%, 99,7%. `bash tools/checktree.sh`, `go vet ./...`, `gofmt -l .`, `go mod tidy && go mod verify` limpos.

**Documentação do código (§7):** godoc em inglês, cabeçalho em todo arquivo novo, `make doc-check` ok. Ressalva já corrigida: o godoc de `reportPage` ainda dizia 409 sem citar a página de espera.

**Prova de R5:** `go tool pprof -top -unit=ns` sobre `detector/cpu/testdata/regexloop.cpu.go1.27.pprof` (Go 1.27.4) dá `runtime.growslice 130000000ns 5,31%`, `regexp.makeOnePass.func1 120000000ns 4,90%`, `runtime.tryDeferToSpanScan 110000000ns`, `regexp/syntax.(*parser).checkSize 100000000ns`, `runtime.mallocgcTinySC2 80000000ns`; o teste fixa os mesmos valores e agora também a parcela de cada linha.

**Mutações manuais (cópia do worktree, 24):** mortas 22 de 24 na primeira rodada: limite 20 para 21, sem truncar, ordem invertida, origem vazia, cutRows 5 para 6, corte `>=` e sem corte (R9), ordem das sessões, limite de goroutines, 303 para 302, Location absoluto, Location sem `/report`, form sem exigir Accept HTML, 409 para todos, sem 409, sem `MaxBytesReader`, failed sem página, Busy sempre falso, `?lang=` ignorado, origem não preenchida em `analysis`, meta refresh removido, `action` absoluto, `break-inside` removido. Sobreviveram 2, que ganharam teste: (a) parcela com fórmula invertida (só a primeira linha era conferida; agora linhas 0-4 contra o pprof e a linha 19); (b) `KindMutex` fora do aviso de custo (`TestCostWarningEachKind`). Depois dos testes novos as duas morrem. Também verificado que `TestCreateFormRefusals` falha se `checkOrigin` ou `authorize` saem da cadeia.

**Testes acrescentados:** `TestCreateFormRefusals` (formulário de outro site, origem estranha, autorização antes de ler o corpo), `TestFormRedirectUnderPrefix` (action e Location resolvem sob BasePath), `TestCostWarningEachKind`, extensão de `TestReportReadiness` (Accept ausente, `*/*`, JSON: 409) e de `TestTopRows`/`TestTopMatchesPprof` (parcela).

**Sem conferência:** o aviso de mais de 100 mil goroutines no caso positivo (só o negativo é provado pelo dourado); servidor real atrás de prefixo sem barra final (o link relativo da página inicial resolve diferente em `/prefixo` e `/prefixo/`); o CI remoto foi ignorado a pedido; o HTML do relatório não traz este complemento (só o `report.md`).
