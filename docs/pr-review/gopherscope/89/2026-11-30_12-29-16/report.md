# Code Review — PR #89

**PR:** [BE-F5-003: stack local de observabilidade em examples/dashboards](https://github.com/fsvxavier/gopherscope/pull/89)
**Merge:** `feat/BE-F5-003` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-30 12:29:16

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **2**.

---

## 🔵 Baixo (2)

### [B1] Loki /ready leva bem mais que os ~20 s registrados em RFC-0017 §10.1(e), e `--wait` não o espera  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** QA ao vivo (docker compose -p gs-f5-003-rev)
- **Área:** `examples/dashboards/compose.yaml:29-35 · Arch/RFC/RFC-0017-dashboards-grafana-e-stack-local.md (§10.1, item e)`

**📋 Descrição**

Loki não tem healthcheck (a imagem não tem shell nem cliente HTTP), então `up --wait` devolve com Loki 'Healthy' só por estar em execução. Na revisão, /ready deu 503 por cerca de 100 s (o RFC diz ~20 s) e só então 200. A ingestão OTLP já funcionou durante o 503 (log com trace_id chegou ao Loki e foi consultado).

**💥 Impacto**

O passo 5 da tarefa (curl 3100/ready = 200 logo após `up --wait`) pode falhar numa máquina lenta; a BE-F5-008 (teste ao vivo) e quem seguir o README podem tropeçar se não esperarem. Não afeta a stack em si.

**🔁 Como reproduzir**

docker compose -p x up -d --wait; curl -s -o /dev/null -w '%{http_code}' 127.0.0.1:3100/ready logo em seguida (503), repetir até 200.

**✅ Exemplo de correção**

```
Corrigir o registro em §10.1(e) para 'de 20 s a ~100 s conforme a máquina' e dizer que a BE-F5-008 e o README devem fazer polling de /ready do Loki (e de /ready do Tempo e do coletor) em vez de confiar em --wait.
```

**🧪 Testes de regressão**

Nenhum automatizado (depende de Docker); o teste ao vivo da BE-F5-008 deve ter espera ativa por /ready.

**🔎 Validação**

Observado: 503 em t+~35 s, +~60 s e +~75 s; 200 depois. Medido em WSL2, carga alheia possível.

---

### [B2] Testes estáticos não cobrem o papel Viewer do Grafana nem translation_strategy  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco de revisão da tarefa
- **Área:** `tools/dashboards/stack_test.go:1-179 · examples/dashboards/compose.yaml:49-51 · examples/dashboards/prometheus/prometheus.yaml:14`

**📋 Descrição**

O Foco de revisão lista 'Grafana anônimo com papel acima de Viewer' e 'translation_strategy ausente' como riscos. Hoje só a revisão humana os pega: T6 e T7 conferem imagens, portas e segredos. Os valores atuais estão corretos (confirmado ao vivo: POST /api/datasources anônimo = 403; /api/v1/status/config mostra UnderscoreEscapingWithSuffixes).

**💥 Impacto**

Uma regressão futura para GF_AUTH_ANONYMOUS_ORG_ROLE=Admin ou a remoção de translation_strategy passaria em todos os testes.

**🔁 Como reproduzir**

Trocar Viewer por Admin no compose.yaml e rodar go test: passa.

**✅ Exemplo de correção**

```
Em stack_test.go, um teste que lê compose.yaml e exige a linha GF_AUTH_ANONYMOUS_ORG_ROLE=Viewer, e outro que exige 'translation_strategy: UnderscoreEscapingWithSuffixes' em prometheus.yaml (strings.Contains). Se a tarefa não permitir, registrar como acompanhamento da BE-F5-008.
```

**🧪 Testes de regressão**

Os próprios testes novos, com prova negativa (Admin e remoção da chave).

**🔎 Validação**

Leitura de stack_test.go; ausência de qualquer referência a ANONYMOUS ou translation_strategy; prova negativa feita só para latest e 3000:3000 (ambas falham como esperado).

---


## ❌ Descartados (falsos-positivos)

### [D1] Sem healthcheck em coletor, Loki e Tempo

- **Área:** `examples/dashboards/compose.yaml`

**Motivo:** Aceitável: imagens sem sh nem cliente HTTP (conferido no RFC §10.1(d)); Grafana usa service_started para esses três e service_healthy no Prometheus, como a lacuna da tarefa prevê. Registrado.

---

### [D2] GF_AUTH_DISABLE_LOGIN_FORM=true

- **Área:** `examples/dashboards/compose.yaml:51`

**Motivo:** Aceitável: stack local, 127.0.0.1, papel Viewer; sem senha no repositório.

---

### [D3] log_level: debug no Loki

- **Área:** `examples/dashboards/loki/loki.yaml:7`

**Motivo:** Vem do exemplo oficial loki-local-config.yaml; só ruído de log local.

---

### [D4] Erros 'no jobs found' do Tempo nos logs

- **Área:** `examples/dashboards/tempo/tempo.yaml`

**Motivo:** Backoff benigno do backend-worker em binário único sem blocos; Tempo responde /ready 200 e a stack segue funcional.

---


---

## Verificações e veredito (AGENTS.md §5)

**Revisado:** PR #89, branch `feat/BE-F5-003`, tarefa BE-F5-003 (RFC-0017 §3, §4.2, §4.4, §5 R4/R7, §7; ADR-0026 itens 3, 4, 6, 9). Skills: `/anti-hallucination` (`.claude/skills/anti-hallucination/SKILL.md`) e `/pr-review` (`.claude/skills/pr-review/SKILL.md`).

| Verificação | Resultado |
|---|---|
| `go test -race -timeout 30s -cover ./tools/dashboards/...` | ok (sem instruções; só testes) |
| Prova negativa: Grafana `latest`; porta `3000:3000` | `TestComposeImagesPinned` e `TestComposePortsLocal` falham, como pedido |
| `make lint` / `make doc-check` / `make acervo-check` | 0 issues / ok / OK (65 IDs; 71 tarefas) |
| `docker compose config -q` | exit 0 |
| `docker compose -p gs-f5-003-rev up -d --wait` | cinco serviços Healthy (coletor, Loki e Tempo só "em execução", sem healthcheck) |
| Prometheus `/-/ready`; Tempo `/ready`; Grafana `/api/health` | 200; 200; 200 |
| Loki `/ready` | 503 por ~100 s, depois 200 (achado B1) |
| `/api/datasources` anônimo | 3 fontes: `prometheus`, `loki`, `tempo`; `derivedFields`, `exemplarTraceIdDestinations`, `tracesToLogsV2` mantidos; Grafana 13.3.2 |
| `POST /api/datasources` anônimo | 403 (Viewer) |
| Prometheus `/api/v1/status/flags` e `/status/config` | `web.enable-otlp-receiver=true`, `enable-feature=exemplar-storage`, `translation_strategy: UnderscoreEscapingWithSuffixes` |
| Log OTLP sintético com traceId pelo coletor (4318) | chegou ao Loki com `trace_id`, `span_id`, `service_name` e `gopherscope_finding_code` (ponto trocado por sublinhado) |
| Portas publicadas | todas `127.0.0.1` (`docker compose ps`); sem segredos (T7 verde; `GF_SECURITY_ADMIN_PASSWORD` ausente) |
| Limpeza | `down -v` feito; nenhum container `gs-f5` restante; outros containers intocados |

**Correlação:** `trace_id`/`span_id` de contexto do registro vão para metadado estruturado no Loki, coerente com o `derivedFields` (`matcherType: label`, `matcherRegex: trace_id`); o atributo `gopherscope.finding.exemplar.trace_id` do `integrations/otel` (catalog.go:58) fica `gopherscope_finding_exemplar_trace_id`; o atributo de span `gopherscope.profile.kind` (catalog.go:45) é a dimensão do `spanmetrics`. O rótulo do exemplar e o `derivedFields` ponta a ponta continuam para a BE-F5-008, como o RFC registra.

**Não conferido:** a igualdade linha a linha com os exemplos oficiais das tags (sem acesso à fonte nesta revisão); a prova foi a validação dos binários das próprias tags (RFC §10.1) e a subida real.

**Veredito: APROVADO COM RESSALVAS.** Dois achados Baixos (B1 documentação do tempo de prontidão do Loki; B2 testes de Viewer e `translation_strategy`), nenhum bloqueia o merge. Diferenças declaradas (sem healthcheck em coletor/Loki/Tempo, `GF_AUTH_DISABLE_LOGIN_FORM`, `log_level: debug`) aceitáveis.
