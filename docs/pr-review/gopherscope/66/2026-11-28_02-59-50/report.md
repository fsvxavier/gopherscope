# Code Review — PR #66

**PR:** [BE-F3-003: exportador PDF em módulo separado](https://github.com/fsvxavier/gopherscope/pull/66)
**Merge:** `feat/BE-F3-003` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-28 02:59:50

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **6**.

---

## 🟠 Alto (1)

### [A1] Célula vazia faz report.pdf responder 500 de forma intermitente  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** reviewer (Sonnet 5.5) + execução dos testes
- **Área:** `exporters/pdf/content.go:wrap · content.go:row`

**📋 Descrição**

SplitTextWithWordWrap do gopdf v0.38.6 devolve ErrEmptyString (gopdf.go:1353) para texto vazio. A tabela do topo deixa vazias as colunas cumulativas de função fora de TopCum, e o título ou a origem podem vir vazios; o erro subia como falha do export.

**💥 Impacto**

A rota GET /sessions/{id}/report.pdf responde 500 'the report could not be exported' conforme o perfil coletado; TestWithScope falhou em 2 de ~8 execuções locais.

**🔁 Como reproduzir**

go test -race -count=1 -run TestWithScope ./exporters/pdf (repetir); ou exportar um Report com TopFlat sem TopCum correspondente.

**✅ Exemplo de correção**

```
func (d *document) wrap(text string, width float64) ([]string, error) {
	if text == "" {
		return nil, nil
	}
	return d.pdf.SplitTextWithWordWrap(text, width)
}
```

**🧪 Testes de regressão**

TestEmptyFieldsAndHostileText (título vazio, Fix vazio, função sem TopCum); falha com 'Export: empty string' sem a correção.

**🔎 Validação**

Reproduzido com um espião no exportador: 'EXPORT ERR: empty string' em 2 de 8 execuções; depois da correção 6/6 verdes. Corrigido no commit 6d81ee7.

---

## 🟡 Médio (1)

### [M1] Tabela do topo no PDF diverge da página e do DOCX  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** reviewer (Sonnet 5.5) + execução dos testes
- **Área:** `exporters/pdf/content.go:topRowsOf`

**📋 Descrição**

O PDF escrevia valores inteiros crus e a fatia com ponto e duas casas ('40.00'). A página e o DOCX (feat/BE-F3-002) usam report.FormatValue na unidade da amostra padrão e report.FormatPercent no idioma ('40%', '3,5%').

**💥 Impacto**

O mesmo relatório mostra números diferentes por formato, contra RFC-0011 §5 R5 (mesmo conteúdo do DOCX) e RFC-0015 §5 R3.

**🔁 Como reproduzir**

Exportar sample() em pt-BR e ler a tabela: '400' e '40.00'.

**✅ Exemplo de correção**

```
own, ownPct := measuredShare(lang, unit, f.Value, total) // FormatValue + FormatPercent, como render/docx
```

**🧪 Testes de regressão**

TestFontsAndBranches (afirma '40%', '0%', '25%' e valor cru para unidade sem formato).

**🔎 Validação**

Comparado com render/docx/docx.go da branch feat/BE-F3-002 (topRowsOf, measuredShare). Corrigido no commit 6d81ee7.

---

## 🔵 Baixo (4)

### [B1] Sessão sem data de fim mostrava o tempo zero  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** reviewer (Sonnet 5.5) + execução dos testes
- **Área:** `exporters/pdf/content.go:build`

**📋 Descrição**

O DOCX mostra '—' para FinishedAt zero; o PDF formatava 0001-01-01.

**💥 Impacto**

Rodapé e cabeçalho com data absurda.

**🔁 Como reproduzir**

Exportar Report sem FinishedAt.

**✅ Exemplo de correção**

```
d.date = sessionDate(r.Session.FinishedAt)
```

**🧪 Testes de regressão**

TestEmptyFieldsAndHostileText (sessionDate zero).

**🔎 Validação**

Corrigido no commit 6d81ee7.

---

### [B2] clean não cobria controles C1, separadores de linha e controles bidi  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** reviewer (Sonnet 5.5) + execução dos testes
- **Área:** `exporters/pdf/content.go:clean`

**📋 Descrição**

Só C0 e DEL viravam espaço. U+0080 a U+009F, U+2028/2029, U+200E/F, U+202A a U+202E e U+2066 a U+2069 passavam para o PDF. O gopdf não reordena bidi, então não há inversão visual, mas o caractere chega ao arquivo e ao texto extraído.

**💥 Impacto**

Texto de função ou arquivo hostil pode confundir quem copia o texto do PDF.

**🔁 Como reproduzir**

Nome de função com U+202E.

**✅ Exemplo de correção**

```
estender o filtro de strings.Map de clean
```

**🧪 Testes de regressão**

TestEmptyFieldsAndHostileText (U+202E e NUL ausentes do texto lido).

**🔎 Validação**

Corrigido no commit 6d81ee7. NUL e demais C0 já eram tratados.

---

### [B3] testdata/sample.pdf ficou desatualizado em relação à tabela  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** reviewer (Sonnet 5.5) + execução dos testes
- **Área:** `exporters/pdf/testdata/sample.pdf`

**📋 Descrição**

O arquivo para o teste manual do owner (T7) foi gerado antes da correção M1 e mostra a tabela no formato antigo. Nenhum teste o lê.

**💥 Impacto**

O owner confere em dois leitores um arquivo que não é mais o que o exportador gera.

**🔁 Como reproduzir**

Abrir o arquivo e ler a tabela do topo.

**✅ Exemplo de correção**

```
regenerar o arquivo antes do teste manual
```

**🧪 Testes de regressão**

Nenhum (artefato manual).

**🔎 Validação**

Aberto: regerar antes de T7.

---

### [B4] Cobertura do módulo em 86,2%, sem gate para satélites  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** reviewer (Sonnet 5.5) + execução dos testes
- **Área:** `exporters/pdf/content.go · Arch/Projeto/PRJ-08 §2`

**📋 Descrição**

PRJ-08 §2 fixa 98% só para o módulo raiz; não há gate para satélites. O restante sem cobertura são retornos de erro de SetFont, Cell e MeasureTextWidth do gopdf, que só falham com defeito da biblioteca. Subiu de 84,7% para 86,2% com testes de escritor que falha, ctx cancelado, fontes ausentes e texto hostil.

**💥 Impacto**

Risco baixo; registrado no RFC-0011 §10.1.

**🔁 Como reproduzir**

go test -coverprofile ./exporters/pdf

**✅ Exemplo de correção**

```
n/a
```

**🧪 Testes de regressão**

TestExportErrors, TestLongTextTime.

**🔎 Validação**

Registrado como pendência aceita; decisão do owner se quer gate de satélite.

---


## ❌ Descartados (falsos-positivos)

### [D1] Dependência de PDF na raiz

- **Área:** `go.mod`

**Motivo:** go list -m all na raiz não lista nenhum módulo de PDF; CGO_ENABLED=0 go build ./... passa na raiz e no módulo.

---

### [D2] Labels diferentes do DOCX

- **Área:** `exporters/pdf/labels.go`

**Motivo:** As 34 chaves de pt-BR, en-US e es-ES são iguais às de render/docx/i18n da branch feat/BE-F3-002; o PDF só acrescenta 'page'.

---

### [D3] SHA-256 das fontes

- **Área:** `exporters/pdf/THIRD_PARTY.md`

**Motivo:** sha256sum dos três .ttf bate com a tabela; licenças e datas de gopdf v0.38.6 (2026-11-21), gofpdi (2021-12-12) e pkg/errors v0.8.1 (2019-01-03) conferem com go list -m -json e o LICENSE do módulo.

---

### [D4] Pânico do gopdf

- **Área:** `exporters/pdf/pdf.go:run`

**Motivo:** run recupera o pânico e devolve erro; TestRecover prova o caminho.

---

