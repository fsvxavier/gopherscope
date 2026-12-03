# Code Review — PR #61

**PR:** [feat(report): local do achado (função, arquivo:linha) no texto e na página](https://github.com/fsvxavier/gopherscope/pull/61)
**Merge:** `fix/finding-location` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 22:08:10

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **4**.

---

## 🟡 Médio (1)

### [M1] Teste de escape do local no fix na página não existia  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** foco: escape com função hostil
- **Área:** `render/html/render_test.go:222`

**📋 Descrição**

TestEscape usa o fix já localizado da fixture; o caminho novo (Localize acrescenta o nome hostil ao fix, e a página o imprime) não era coberto na página.

**💥 Impacto**

Regressão futura no template (ex.: tipo seguro) poderia expor o nome da função pelo fix sem teste vermelho.

**🔁 Como reproduzir**

Ler TestEscape: Fix vem do JSON da fixture, não de Localize.

**✅ Exemplo de correção**

```
Adicionado TestEscapeLocationInFix: zera Fix, define Function hostil, Localize, renderiza, exige >=2 ocorrências escapadas e nenhuma '<script>alert'.
```

**🧪 Testes de regressão**

TestEscapeLocationInFix (passa).

**🔎 Validação**

Corrigido nesta revisão; go test -race ./render/html verde.

---

## 🔵 Baixo (3)

### [B1] Truncamento em runas pode separar sequência combinante  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** foco: saneamento
- **Área:** `report/catalog.go:373`

**📋 Descrição**

O corte em 200 runas pode terminar entre base e marca combinante; só estética, sem risco de segurança.

**💥 Impacto**

Texto visualmente estranho em nome gigante.

**🔁 Como reproduzir**

Função com 199 runas + letra + U+0301.

**✅ Exemplo de correção**

```
Nenhuma necessária; registrar.
```

**🧪 Testes de regressão**

n/a

**🔎 Validação**

Leitura do código.

---

### [B2] Local aparece duas vezes no cartão (linha própria e fix)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** foco: contratos
- **Área:** `render/html/templates/finding.tmpl:24`

**📋 Descrição**

Consequência já registrada em RFC-0015 §10.1 (decisão do owner).

**💥 Impacto**

Redundância visual.

**🔁 Como reproduzir**

Abrir qualquer report.html de exemplo.

**✅ Exemplo de correção**

```
Nenhuma; decisão do owner.
```

**🧪 Testes de regressão**

n/a

**🔎 Validação**

RFC-0015 §10.1 2026-11-27.

---

### [B3] Contrato DER-02 §5: campo fix muda de conteúdo  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** foco: OTel/JSON/CSV
- **Área:** `report/catalog.go:328`

**📋 Descrição**

O nome do campo e o tipo não mudam; o conteúdo de fix ganha a frase final 'Local: ...'. Consumidores de JSON (e do OTel, quando usarem fix) veem o local no texto. CSV/DOCX/PDF ainda não existem. Aceitável, pois o contrato é de nome de campo, mas convém uma nota em DER-02 §5.

**💥 Impacto**

Consumidor que compara o fix literal quebra; nenhum consumidor interno encontrado (grep de .Fix).

**🔁 Como reproduzir**

Diff de examples/*/output*/report.json.

**✅ Exemplo de correção**

```
Nota em DER-02 §5 (não feita aqui, fora de Arquivos).
```

**🧪 Testes de regressão**

n/a

**🔎 Validação**

grep '\.Fix' só acha render.go e routes.go.

---


## ❌ Descartados (falsos-positivos)

### [D1] Nome da função passa pelo text/template

- **Área:** `report/catalog.go:328`

**Motivo:** Refutado: a frase é concatenada depois de renderWith; Location não é lida pelos templates.

---

### [D2] Dupla localização duplica a frase

- **Área:** `report/catalog.go:328`

**Motivo:** Refutado: HasSuffix evita; httpapi.localized limpa Fix antes; TestLocalizeAddsLocation cobre.

---

### [D3] Caminho absoluto/hostname em output*/

- **Área:** `examples/*/output*`

**Motivo:** Refutado: grep por /home, /mnt, WSL sem ocorrência; só o módulo github.com/fsvxavier/gopherscope (preexistente).

---

