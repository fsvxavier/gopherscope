# Code Review — PR #85

**PR:** [BE-F5-001: exemplar do trace nas métricas e trace da requisição no log](https://github.com/fsvxavier/gopherscope/pull/85)
**Merge:** `feat/BE-F5-001` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-29 23:43:27

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 0 | —                             |

Total de achados confirmados: **2**.

---

## 🔵 Baixo (2)

### [B1] Atributo de log do exemplar não valida o trace_id  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão manual (RFC-0017 §5 R6)
- **Área:** `integrations/otel/logs.go:42`

**📋 Descrição**

O atributo gopherscope.finding.exemplar.trace_id leva o Value cru do primeiro exemplar quando Label == trace_id, mesmo que TraceIDFromHex o rejeite (ex.: 'xyz'). Está conforme RFC-0017 §5 R6 (que não exige validade), mas o log pode carregar um valor que a métrica descartou.

**💥 Impacto**

Nenhum quebra; apenas inconsistência possível entre log e métrica para exemplar inválido.

**🔁 Como reproduzir**

Finding com Exemplars [{Label:trace_id,Value:xyz}] gera o atributo no log e métrica cai no span da sessão.

**✅ Exemplo de correção**

```
Nenhuma obrigatória. Se o owner quiser, registrar em RFC-0017 §10.1 que o log não valida; ou validar com trace.TraceIDFromHex antes de emitir.
```

**🧪 Testes de regressão**

TestLogExemplarTraceID com Value inválido, afirmando a decisão tomada.

**🔎 Validação**

Leitura de logs.go:42 e RFC-0017 §5 R6; não há teste do log com valor inválido.

---

### [B2] Teste não cobre trace_id todo zero nem maiúsculas  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão manual
- **Área:** `integrations/otel/exemplar_test.go:98-118`

**📋 Descrição**

TestFindingBadExemplarFallsBack só usa 'xyz'. A documentação afirma 'não todos zeros'; essa afirmação depende de TraceIDFromHex e não tem teste próprio.

**💥 Impacto**

Regressão de comportamento numa troca de versão do OTel passaria despercebida.

**🔁 Como reproduzir**

Substituir o caso por 32 zeros: não há teste que o exerça.

**✅ Exemplo de correção**

```
Tornar o teste tabular com 'xyz', 32 zeros e valor curto.
```

**🧪 Testes de regressão**

Mesmo teste tabular.

**🔎 Validação**

go doc trace.TraceIDFromHex e leitura do teste.

---



## Veredito e verificações (BE-F5-001, commit 01f388b)

**Veredito: aprovado** (2 achados Baixos, nenhum bloqueante).

- `measureCtx` confere com RFC-0017 §5 R5 e RFC-0014 R6: exemplar `trace_id` válido vira `ContextWithRemoteSpanContext` amostrado sem span_id; senão span da sessão só se amostrado; senão `o.base`. Exemplar inválido cai na regra 2, sem pânico. Sessões/duração usam `measureCtx(s, nil)`. Nenhum span sintético é criado.
- Log: atributo só quando `Label == trace_id` (RFC-0014 R7, RFC-0017 §5 R6); cardinalidade de métrica inalterada (atributo só em log; T9 verde).
- APIs conferidas com `go doc` (v1.47.0): `TraceIDFromHex`, `ContextWithRemoteSpanContext`. Nenhum SDK fora de teste; nenhum exportado novo (apicheck verde).
- Prova negativa: com `measureCtx` devolvendo `o.base`, falham TestFindingExemplarFromRequestTrace, TestFindingExemplarFromSession e TestFindingBadExemplarFallsBack; revertido, tudo verde.
- Comandos verdes: make build test lint archtest doc-check acervo-check coverage-check (99.3%) apicheck tidy-check; `integrations/otel`: go test -race, go vet, go mod tidy -diff, `-tags=integration`; `go test -race -tags e2e -run OTel ./tools/e2e/`.
- Docs `docs/opentelemetry{,.pt-BR,.es-ES}.md` com os mesmos fatos; RFC-0014 §10.1 registra a tarefa e deixa o `span_id` ausente no Prometheus para a BE-F5-008.
- Documentação do código (§7): cabeçalhos e godoc presentes (doc-check ok).
