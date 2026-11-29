# Code Review — PR #75

**PR:** [Janelas de sessão menores nos testes do pacote raiz](https://github.com/fsvxavier/gopherscope/pull/75)
**Merge:** `fix/root-test-time` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-29 07:04:19

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **2**.

---

## 🔵 Baixo (2)

### [B1] TestMaskOnCanceledSession passa vazio se nenhum perfil cru for devolvido  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** foco: prova continua a mesma
- **Área:** `gopherscope_maskcancel_test.go:45-69`

**📋 Descrição**

O teste só registra (t.Logf) quantos perfis crus foram checados; não afirma checked > 0. Com o cancelamento em 300 ms em vez de 1500 ms a margem para o perfil de CPU ser entregue diminui, e um resultado sem perfis passaria sem testar a máscara. Não é regressão do PR: a omissão já existia.

**💥 Impacto**

Falso verde possível sob carga extrema; hoje checked=1 (verificado).

**🔁 Como reproduzir**

go test -race -run TestMaskOnCanceledSession -v . mostra 'raw profiles checked: 1'; o teste não falharia com 0.

**✅ Exemplo de correção**

```
if checked == 0 { t.Fatalf("no raw profile came back, so the mask was not tested") }
```

**🧪 Testes de regressão**

o próprio teste, com o assert acima.

**🔎 Validação**

Leitura do código e execução com -v (checked: 1).

---

### [B2] Comentário de TestObserverLabeled afirma 'mantém as amostras' sem assert  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** foco: assert tautológico
- **Área:** `event_test.go:334-342`

**📋 Descrição**

O teste afirma só ausência de achado de busyloop; a janela de 200 ms não é verificada como geradora de amostras. O próprio godoc do teste já admite que a prova é parcial (o observer roda fora da janela), então a redução de 1 s para 200 ms não muda o que é provado.

**💥 Impacto**

Nenhum novo; comentário do código sugere garantia que o teste não verifica.

**🔁 Como reproduzir**

n/a

**✅ Exemplo de correção**

```
Opcional: reformular o comentário para 'janela curta basta: o observer roda fora dela'.
```

**🧪 Testes de regressão**

n/a

**🔎 Validação**

Leitura de event_test.go:316-342.

---


## ❌ Descartados (falsos-positivos)

### [D1] Janela de 300 ms em testes de busy não garante sobreposição

- **Área:** `trigger_test.go:235,542; event_test.go:355`

**Motivo:** Os testes esperam r.s.coll.Busy() (waitFor) antes de agir; o 409 do segundo POST ocorre logo após o 202, em microssegundos, bem dentro de 300 ms. 10 execuções com -race e 3 com GOMAXPROCS=2 sem falha.

---

### [D2] TestMaskEverywhere com 500 ms pode perder o rótulo user_id

- **Área:** `gopherscope_panic_test.go:126`

**Motivo:** O teste tem assert positivo (user_id presente no perfil cru), então não é tautológico; passou em 10+3 execuções.

---

### [D3] Janelas de '1s' para '200ms' na API HTTP

- **Área:** `gopherscope_http_test.go; trigger_test.go:558`

**Motivo:** A janela só precisa ser duração positiva aceita; sem mínimo imposto na API; testes verdes.

---

