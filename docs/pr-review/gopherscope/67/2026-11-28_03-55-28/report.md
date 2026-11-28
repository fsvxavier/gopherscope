# Code Review — PR #67

**PR:** [BE-F3-004: flame graph em SVG gerado no servidor](https://github.com/fsvxavier/gopherscope/pull/67)
**Merge:** `feat/BE-F3-004` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-28 03:55:28

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 0 | —                             |

Total de achados confirmados: **3**.

---

## 🔵 Baixo (3)

### [B1] Flame graph desenhado invertido (icicle): chamador no topo  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** conferência visual do orquestrador
- **Área:** `render/html/flame.go:flameDataOf`

**📋 Descrição**

flameLayout coloca a linha da raiz em y=0 (topo); o flame graph clássico (Gregg) tem a raiz embaixo. RFC-0010 R4 não fixa a orientação.

**💥 Impacto**

Leitura contraintuitiva para quem conhece flame graphs; sem perda de dado.

**🔁 Como reproduzir**

Abrir examples/problem-cpu-hot-path/output/report.html: main.defect no topo, main.Hot embaixo.

**✅ Exemplo de correção**

```
Em flameDataOf, após calcular h = rows*RowHeight, trocar Y por h - Y - RowHeight e recalcular LabelY (corrigido nesta rodada, commit da revisão).
```

**🧪 Testes de regressão**

TestRootRowAtBottom: o retângulo de main termina em H e o de b fica acima.

**🔎 Validação**

Screenshot final: main.defect na base, main.Hot no topo. Corrigido; registrado em RFC-0010 §10.1 (8).

---

### [B2] Título do flame graph só existia no aria-label do SVG  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** conferência visual do orquestrador
- **Área:** `render/html/templates/profiles.tmpl:18`

**📋 Descrição**

A chave i18n flame.title só alimentava o aria-label; as tabelas têm h4 visível e o gráfico não.

**💥 Impacto**

Inconsistência de apresentação e de acessibilidade visual.

**🔁 Como reproduzir**

Renderizar qualquer perfil com árvore.

**✅ Exemplo de correção**

```
Em profiles.tmpl, dentro do bloco with .Flame, emitir um h4 com a chave flame.title antes de incluir flame.svg.tmpl (corrigido).
```

**🧪 Testes de regressão**

TestInPage confere o h4 antes do SVG; perfil sem árvore mantém div vazio.

**🔎 Validação**

Screenshot final mostra 'Flame graph of the stacks, by function'. Corrigido.

---

### [B3] Mesma função em dois retângulos irmãos (agregação por função+arquivo+linha)  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** conferência visual do orquestrador
- **Área:** `analysis/flame.go:flameKey`

**📋 Descrição**

Linhas diferentes da mesma função viram nós irmãos. RFC-0010 R4 pede 'função, linha' por retângulo; o comportamento está conforme e preserva a linha do local do problema.

**💥 Impacto**

Legibilidade menor em funções com várias linhas quentes; nenhuma perda de evidência.

**🔁 Como reproduzir**

examples/problem-cpu-hot-path: main.Hot aparece duas vezes na mesma linha.

**✅ Exemplo de correção**

```
Sem mudança de código: decisão registrada em RFC-0010 §10.1 (9). Evolução possível: agrupar por função+arquivo e guardar a linha de maior valor.
```

**🧪 Testes de regressão**

analysis.TestSameFunctionDifferentLines já fixa o comportamento.

**🔎 Validação**

Leitura de analysis/flame.go e do RFC-0010 R4. Mantido por decisão.

---


