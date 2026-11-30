# Code Review — PR #65

**PR:** [BE-F3-002: exportador DOCX com a biblioteca padrão](https://github.com/fsvxavier/gopherscope/pull/65)
**Merge:** `feat/BE-F3-002` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-28 02:04:39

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

### [M1] sample.docx do Passo 6 não tem nenhuma tabela  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** foco OOXML / critério do Passo 6
- **Área:** `render/docx/docx_test.go:347 (TestWriteSample) · render/html/testdata/report_full.json:186`

**📋 Descrição**

As fixtures de perfil de report_full.json têm top_flat vazio, então o sample.docx gerado não contém w:tbl. O critério do Passo 6 exige que o leitor mostre a tabela; a tabela é o elemento OOXML mais propenso a recusa (tblGrid, tcPr, parágrafo por célula).

**💥 Impacto**

O teste manual do owner no Word, LibreOffice e Google Docs passaria sem exercitar tabelas, e RFC-0011 §10.1 registraria como aceito um conjunto de elementos não testado.

**🔁 Como reproduzir**

unzip -p render/docx/testdata/sample.docx word/document.xml | grep -c '<w:tbl>' devolvia 0.

**✅ Exemplo de correção**

```
TestWriteSample preenche TopFlat e TopCum dos perfis da fixture antes de exportar (função com < e > no nome, para exercitar o escape); sample regenerado com 2 tabelas. CORRIGIDO neste commit.
```

**🧪 Testes de regressão**

TestTableStructure (2 tabelas, 12 gridCol, parágrafo em toda célula).

**🔎 Validação**

Contagem de <w:tbl> no sample: 0 antes, 2 depois; as cinco partes passam por xml.dom.minidom.

---

## 🔵 Baixo (4)

### [B1] Tabela sem parágrafo depois dela  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** foco OOXML
- **Área:** `render/docx/docx.go:130`

**📋 Descrição**

A tabela de topo do último perfil é o último elemento de w:body. O Word mantém sempre um parágrafo depois de tabela, e duas tabelas seguidas sem parágrafo entre elas se fundem. Hoje cada tabela é precedida por um Heading2, mas nada impede a fusão se o layout mudar.

**💥 Impacto**

Possível reparo ou fusão de tabelas em leitor mais rígido [não verificado: depende do leitor].

**🔁 Como reproduzir**

Relatório com um perfil com TopFlat: o body termina em </w:tbl></w:body>.

**✅ Exemplo de correção**

```
b.WriteString(para("", "")) logo depois de table(...). CORRIGIDO neste commit.
```

**🧪 Testes de regressão**

TestTableStructure: não existe </w:tbl><w:tbl> nem </w:tbl></w:body>.

**🔎 Validação**

Leitura do código e do documento gerado; a exigência do Word é conhecimento de uso, não conferida em fonte oficial.

---

### [B2] Valores da tabela de topo sem unidade nem formatação por idioma  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** foco i18n
- **Área:** `render/docx/docx.go:182-184`

**📋 Descrição**

Próprio e Acumulado saem como inteiros crus (strconv.FormatInt) e a coluna não diz a unidade; num perfil de CPU o valor sai como 30000000000 (nanossegundos). O CSV deve sair cru (BE-F3-001, decisão d), mas o DOCX é lido por pessoas e a tarefa pede números por idioma (RFC-0015 §5 R3). Os percentuais usam ponto decimal em pt-BR e es-ES.

**💥 Impacto**

Leitura difícil e separador decimal fora do idioma na coluna de percentual.

**🔁 Como reproduzir**

Exportar um perfil de CPU com TopFlat em pt-BR: coluna Próprio %% mostra 25.00.

**✅ Exemplo de correção**

```
Formatar com report.FormatValue(lang, Evidence{Value, Unit: unidade do tipo de amostra padrão}) e report.FormatPercent(lang, v/total). Não corrigido: muda o contrato das células e exige decisão do owner (RFC-0011 §10.1).
```

**🧪 Testes de regressão**

Teste de tabela em pt-BR com 1.234,56 e unidade esperada.

**🔎 Validação**

Leitura do código; RFC-0011 R4/R6 não fixam o formato dos números da tabela, então é ressalva e não bloqueio.

---

### [B3] Data da sessão em ISO UTC fixo, sem formatador por idioma  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** foco R6 / RFC-0015
- **Área:** `render/docx/docx.go:103`

**📋 Descrição**

A data usa Format("2006-01-02 15:04 UTC") em todo idioma; não existe formatador de data em report (só números). R6 exige data, serviço e aviso, e isso é atendido. Com FinishedAt zerado sairia 0001-01-01 00:00 UTC.

**💥 Impacto**

Aceitável: ISO é neutro quanto ao idioma e igual ao nome do arquivo (R7).

**🔁 Como reproduzir**

Exportar relatório com Session.FinishedAt zerado.

**✅ Exemplo de correção**

```
Nenhuma obrigatória. Se o owner quiser, um formatador de data em report (RFC-0015 §5) e omitir a data quando for zero.
```

**🧪 Testes de regressão**

TestNotice já confere data, serviço e aviso.

**🔎 Validação**

grep: não há formatador de data em report/; a página HTML também não formata data.

---

### [B4] Cobertura do pacote render/docx em 93,4%  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** foco cobertura
- **Área:** `render/docx/docx.go:58, 97, 138, 198`

**📋 Descrição**

Sem teste para o erro de FormatValue (unidade sem formato, limiar não finito) e para o total por nome do tipo de amostra.

**💥 Impacto**

Ramos de erro não exercitados; a cobertura da raiz continua 98,8% (limiar 98%).

**🔁 Como reproduzir**

go test -cover ./render/docx/

**✅ Exemplo de correção**

```
Testes acrescentados: TestUnknownUnit, TestSampleTotalByName, TestInvalidXMLChars, TestEntryNames, TestTableStructure. CORRIGIDO: 97,1%.
```

**🧪 Testes de regressão**

Os próprios testes novos.

**🔎 Validação**

go test -race -cover ./render/docx/ => 97.1%; prova negativa (trocar esc(text) por text) faz TestEscape, TestControlChars e TestInvalidXMLChars falharem.

---


## ❌ Descartados (falsos-positivos)

### [D1] Ausência de w:sectPr no fim de w:body

- **Área:** `render/docx/docx.go:132`

**Motivo:** Não exigido: em WordprocessingML o sectPr final é opcional e o leitor assume página padrão [não verificado em fonte oficial; só o teste manual do Passo 6 confirma].

---

### [D2] Documento montado em memória sem limite

- **Área:** `render/docx/docx.go:77`

**Motivo:** RFC-0011 R8 diz que DOCX e PDF não escrevem em streaming; o tamanho é limitado pelo Report (20 linhas por perfil, achados finitos), sem relação com DefaultLimits.

---

### [D3] Caracteres inválidos em XML 1.0 em função, arquivo ou conserto

- **Área:** `render/docx/parts.go:37`

**Motivo:** xml.EscapeText troca \x00-\x08, \x0b, \x0c, \x0e-\x1f, U+FFFE, U+FFFF e UTF-8 inválido por U+FFFD; verificado por TestInvalidXMLChars.

---

### [D4] Nomes de entrada do ZIP com ../ e data variável

- **Área:** `render/docx/docx.go:80`

**Motivo:** Nomes fixos em constante, data fixa 2026-01-01 UTC; TestEntryNames e TestDeterministic.

---

### [D5] Content types, relações e tblGrid

- **Área:** `render/docx/parts.go:13-75`

**Motivo:** Default rels e xml, Override de document e styles com os tipos esperados, officeDocument e styles com os tipos corretos, tblGrid com um gridCol por coluna, namespace w correto; tudo conferido por TestParts, TestStyles e TestTableStructure. O que depende do leitor continua [não verificado] até o Passo 6.

---


## Verificação, documentação e veredito (AGENTS.md §5)

- Revisado: PR #65, branch `feat/BE-F3-002`, base `develop`, tarefa BE-F3-002 (commits 338dfa0 e 538ddcf mais as correções desta rodada).
- Comandos: `make build lint archtest doc-check acervo-check coverage-check rbcheck tidy-check e2e` com saída 0 em cada alvo; cobertura da raiz 98,8% (limiar 98%); `render/docx` 93,4% antes e 97,1% depois.
- Documentação do código (§7): cabeçalhos e godoc conferidos por `make doc-check` e `make lint`; sem exportado novo sem comentário.
- Correções aplicadas na revisão: M1, B1 e B4 (sem push). B2 e B3 ficam como ressalva.
- Pendente com o owner: Passo 6 (abertura do `sample.docx`, agora com duas tabelas, no Word, LibreOffice e Google Docs). Tudo que depende do leitor segue `[não verificado]`.

**Veredito: aprovado com ressalvas** (B2, B3 e o Passo 6).
