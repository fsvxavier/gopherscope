# Code Review — PR #94

**PR:** [BE-F5-006: teste estático dos dashboards e dashboard de visão geral](https://github.com/fsvxavier/gopherscope/pull/94)
**Merge:** `feat/BE-F5-006` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-01 10:03:10

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 5 | —                             |

Total de achados confirmados: **3**.

---

## 🟡 Médio (1)

### [M1] Variável service com All = .* quebra o painel O10 (Loki recusa seletor vazio-compatível)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** QA contra a stack (/api/ds/query)
- **Área:** `examples/dashboards/dashboards/gopherscope-overview.json:26 · tools/dashboards/dashboards_test.go:229`

**📋 Descrição**

A variável service é multi/includeAll com allValue .*. Com All (o padrão), o O10 vira {service_name=~".*"} | gopherscope_finding_code != "". O Loki exige ao menos um seletor que não case o vazio e responde 'parse error: queries require at least one regexp or equality matcher that does not have an empty-compatible value'. O teste TestDashboardsShape exigia .*, então travava o defeito.

**💥 Impacto**

O painel O10 Recent findings mostra erro por padrão ao abrir o dashboard; só funciona depois de escolher um serviço.

**🔁 Como reproduzir**

Subir a stack, rodar examples/otel-demo -otlp 127.0.0.1:4318 e consultar o Loki com {service_name=~".*"} | gopherscope_finding_code != "" pela API do Grafana (/api/ds/query): erro. Com .+ ou com o valor do job: 23 linhas.

**✅ Exemplo de correção**

```
allValue: ".+" no JSON e v.AllValue != ".+" em checkShape (aplicado no commit da revisão; PromQL job=~".+" segue válido).
```

**🧪 Testes de regressão**

checkShape exige allValue .+ (já ajustado); o teste de forma reprova .*.

**🔎 Validação**

Reproduzido na stack gs-f5-006-rev (Grafana 13.3.2, Loki): .* erro, .+ e unknown_service:otel-demo retornam 23 linhas. Corrigido na branch; go test -race -cover do pacote: ok, 100%.

---

## 🔵 Baixo (2)

### [B1] O8 não filtra pela variável service  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Leitura do JSON
- **Área:** `examples/dashboards/dashboards/gopherscope-overview.json:114`

**📋 Descrição**

As métricas traces_span_metrics_* usam o rótulo service_name, não job, e a consulta de O8 não usa $service; o painel mostra todos os serviços mesmo com um filtrado.

**💥 Impacto**

Inconsistência de filtro; sem efeito na stack local de um serviço só.

**🔁 Como reproduzir**

Escolher um serviço na variável com dois serviços enviando spans.

**✅ Exemplo de correção**

```
Acrescentar service_name=~"$service" (com a mesma convenção de job) ao seletor de O8, depois de decidir o service.name da demonstração; RFC-0017 R2 define o texto de O8, então registrar em §10.1.
```

**🧪 Testes de regressão**

Ajustar a expressão esperada de O8 em wantOverview.

**🔎 Validação**

Consulta de O8 retorna dados na stack (1 série), sem filtro de serviço.

---

### [B2] schemaVersion 42 medido no bundle, sem migração conferida no navegador  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco de revisão
- **Área:** `Arch/RFC/RFC-0017-dashboards-grafana-e-stack-local.md (§10.1, 2026-12-01)`

**📋 Descrição**

O implementador registrou o limite corretamente. A API devolveu provisioned true, schemaVersion 42, 11 painéis (conferido de novo na revisão).

**💥 Impacto**

Aceitável para o 13.3.2 fixado; muda se a imagem subir.

**🔁 Como reproduzir**

n/a

**✅ Exemplo de correção**

```
Nenhuma; BE-F5-008 abre o dashboard ao vivo.
```

**🧪 Testes de regressão**

BE-F5-008 (T10/T11).

**🔎 Validação**

GET /api/dashboards/uid/gopherscope-overview na stack da revisão.

---


## ❌ Descartados (falsos-positivos)

### [D1] names.go com lista duplicada à mão

- **Área:** `tools/dashboards/names.go`

**Motivo:** Refutado: nomes vêm de go/parser sobre catalog.go e metrics.go (tipo e unidade por instrumento); só a lista fechada do spanmetrics e dos rótulos da stack é manual, como R4 prevê.

---

### [D2] Tradução Prometheus (s→_seconds, By→_bytes, _total, histograma _bucket/_sum/_count, pontos→sublinhado)

- **Área:** `tools/dashboards/names.go:176-205`

**Motivo:** Refutado: confere com os nomes que o Prometheus real listou (sessions_total, session_duration_seconds_bucket, finding_evidence_ratio sem sufixo duplicado).

---

### [D3] T2/T3/T5/T8 passam por acaso

- **Área:** `tools/dashboards/dashboards_test.go`

**Motivo:** Refutado por prova negativa própria: gopherscope_bogus_total, sufixo _seconds removido, span TraceQL truncado -> TestNamesExist falha; uid tempo fixo e alvo com uid prometheus -> TestDatasourcesAreVariables falha; O9 removido, link do O7 removido e ordem trocada -> TestOverviewPanels falha; expressão do O9 alterada -> TestOverviewPanels falha.

---

### [D4] Recurso externo ou datasource com uid fixo no JSON

- **Área:** `examples/dashboards/dashboards/gopherscope-overview.json`

**Motivo:** Refutado: todos os datasources são ${DS_*}; sem URL externa.

---

### [D5] Desvios declarados (JSON à mão, O7 com cinco links no painel, names.go lendo metrics.go, doc.go fora de Arquivos)

- **Área:** `PR #94`

**Motivo:** Aceitos e registrados em RFC-0017 §10.1; o JSON à mão foi validado pela API do Grafana 13.3.2 (provisioned, 11 painéis) e por consultas reais.

---


---

## Resultado da revisão (Sonnet 5.5, BE-F5-006)

**Veredito: aprovado com ressalvas.** M1 corrigido na branch (commit da revisão); B1 e B2 ficam registrados.

- `go test -race -timeout 30s -cover -count=1 ./tools/dashboards/...`: ok, 100,0% (antes e depois da correção).
- `make lint`: 0 issues em todos os módulos. `make doc-check`: ok. `make apicheck`: 11 módulos conferem. `make acervo-check`: três validadores OK.
- Prova negativa própria (JSON restaurado a cada caso): nome inexistente, sufixo errado e span TraceQL errado reprovam `TestNamesExist`; uid fixo e alvo com uid fixo reprovam `TestDatasourcesAreVariables`; O9 removido, link do O7 removido, ordem trocada e expressão do O9 alterada reprovam `TestOverviewPanels`.
- Stack real (`gs-f5-006-rev`, Grafana 13.3.2, derrubada com `down -v`): API devolveu `provisioned: true`, `schemaVersion: 42`, 11 painéis. Painéis O1, O2, O5, O6, O7, O8, O9 e O10 retornam dados pela `/api/ds/query`; O1 no tempo, O3 e O4 retornam vazio (uma única exportação de contadores e sem recusa na demonstração; fica para BE-F5-008).
- Achado do implementador (`job` = `unknown_service:otel-demo`): resolver em `examples/otel-demo` (resource com `service.name`), não nos dashboards; é uma linha no `main` do exemplo, numa tarefa pequena ou na BE-F5-008, que consome o valor.
- Documentação (AGENTS.md §7): `names.go` e testes com cabeçalho e godoc; `doc.go` fora de `Arquivos:` justificado.
- Skills: anti-hallucination (aplicada); pr-review (lida inteira); golang-code-style (lida até a metade) e golang-testing e golang-observability-opentelemetry (apenas índice de seções); dataviz não existe em `.claude/skills/`.
