# Code Review — PR #64

**PR:** [BE-F3-001: exportador CSV](https://github.com/fsvxavier/gopherscope/pull/64)
**Merge:** `feat/BE-F3-001` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-28 01:17:24

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 5 | —                             |

Total de achados confirmados: **2**.

---

## 🔵 Baixo (2)

### [B1] report.FileName sem limite de tamanho do trecho do serviço  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** foco R7 (nome vazio, unicode, CR/LF)
- **Área:** `report/filename.go:20-38 · httpapi/routes.go:attach`

**📋 Descrição**

slug reduz o serviço a [a-z0-9-] (CR/LF, aspas, ../ e unicode viram hífen; nada de ASCII fora do conjunto chega ao cabeçalho), mas não limita o comprimento. WithService aceita string arbitrária e o nome entra inteiro em Content-Disposition.

**💥 Impacto**

Serviço com nome muito longo gera cabeçalho de resposta enorme e nome de arquivo que o sistema de arquivos do cliente pode recusar (255 bytes). Não é vetor de injeção.

**🔁 Como reproduzir**

gopherscope.New(WithService(strings.Repeat("a", 5000))) e baixar report.csv: o filename tem mais de 5 KB.

**✅ Exemplo de correção**

```
em FileName: svc = strings.TrimRight(svc[:min(len(svc), 64)], "-"). Exige registrar o limite em RFC-0011 §10.1 (R7 não o fixa).
```

**🧪 Testes de regressão**

TestFileName com serviço de 500 caracteres: len(trecho) <= 64 e sem hífen final.

**🔎 Validação**

Leitura do código; os casos CR/LF, unicode e só-unicode foram confirmados por teste adicionado nesta revisão (passam). RFC-0011 R7 não fala de tamanho: registrado como furo do acervo, não bloqueia.

---

### [B2] Falha do exportador depois do primeiro byte não tinha teste  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** foco streaming
- **Área:** `httpapi/routes.go:export (ramo cw.n > 0)`

**📋 Descrição**

O ramo que só registra gopherscope.export_failed quando já saiu byte (RFC-0011 §10.1 h) não era exercitado: TestExporters cobre só falha antes do primeiro byte (500).

**💥 Impacto**

Regressão silenciosa: trocar o ramo por 500 tardio produziria resposta corrompida sem teste que acuse.

**🔁 Como reproduzir**

Exportador que escreve e depois devolve erro.

**✅ Exemplo de correção**

```
CORRIGIDO nesta revisão: TestExportFailsAfterFirstByte em httpapi/handler_test.go (200, corpo parcial, cabeçalhos de segurança, registro export_failed).
```

**🧪 Testes de regressão**

O próprio TestExportFailsAfterFirstByte.

**🔎 Validação**

go test -race ./httpapi/... verde; cobertura geral 99.0%.

---


## ❌ Descartados (falsos-positivos)

### [D1] WithExporter recusa Format fora de csv/docx/pdf fecharia a porta a terceiros

- **Área:** `options.go:WithExporter`

**Motivo:** Sustentado: RFC-0011 §4.1 fixa Format em csv, docx ou pdf e 'vira a extensão da rota'; a rota (RFC-0009 §4.2, httpapi/routes.go exportFormats) só serve json/csv/docx/pdf. Um exportador de outro formato seria inalcançável; recusar em New falha cedo em vez de calar. Assinatura confere com RFC-0001 §4.1.

---

### [D2] Registro padrão: JSON/CSV/DOCX registrados, substituição e duplicata

- **Área:** `gopherscope.go:exporterSet`

**Motivo:** CSV vem por padrão, mesmo Format substitui, duas opções do mesmo formato falham citando WithExporter: coerente com RFC-0011 §4.1 e §10.1 (i). DOCX ainda não é registrado por padrão porque nasce na BE-F3-002 (o texto de §4.1 'DOCX vem registrado' passa a valer ali); sem dependência para frente.

---

### [D3] R3 dependente do BOM na primeira célula

- **Área:** `render/csv/csv.go:158`

**Motivo:** Não depende: o BOM é escrito antes do writer CSV, e a primeira célula é o cabeçalho constante session_id; toda célula de dado passa por safeCell. O texto 'Local: ...' do fix começa por letra e, de todo modo, é tratado por safeCell.

---

### [D4] Mudança do nome do anexo do JSON (gopherscope-<id>.json para R7) quebra contrato

- **Área:** `httpapi/routes.go`

**Motivo:** O nome antigo só aparecia no godoc removido do handler; RFC-0009 §4.2 diz apenas '200 com Content-Disposition' e nenhum RFC, DER, README ou docs/ cita o nome antigo. Mudança registrada em RFC-0011 §10.1 (g).

---

### [D5] Cabeçalhos de segurança nas rotas de exportação

- **Área:** `httpapi/handler.go:securityHeaders`

**Motivo:** Middleware securityHeaders envolve todo o handler antes do roteador: Cache-Control no-store, nosniff, Referrer-Policy e CSP valem também para CSV/JSON/top table; confirmado no teste novo.

---

