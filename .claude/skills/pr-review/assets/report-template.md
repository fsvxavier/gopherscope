# Code Review — PR #{{PR_NUMERO}}

**PR:** [{{PR_TITULO}}]({{PR_URL}})
**Merge:** `{{PR_HEAD}}` → `{{PR_BASE}}` _(branch requisitada → base)_
**Agente:** `{{AGENT}}` · **Modelo:** `{{MODEL}}`
**Gerado por:** `/pr-review` (via `/code-review`, effort {{EFFORT}}) · **Data:** {{DATA}}

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | {{COUNT_CRITICO}}     | P0 — corrigir antes do merge  |
| 🟠 Alto        | {{COUNT_ALTO}}        | P1 — antes do próximo release |
| 🟡 Médio       | {{COUNT_MEDIO}}       | P2 — próximo backlog          |
| 🔵 Baixo       | {{COUNT_BAIXO}}       | P3 — quando possível          |
| ❌ Descartados | {{COUNT_DESCARTADOS}} | —                             |

Total de achados confirmados: **{{COUNT_TOTAL}}**.

---

{{CORPO}}
{{APENDICE}}
