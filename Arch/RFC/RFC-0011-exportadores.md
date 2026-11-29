# RFC-0011 — Exportadores: JSON, CSV, DOCX e PDF

- **Status:** rascunho
- **Data:** 2026-11-22
- **Decisões que implementa:** ADR-0010
- **Origem:** pedido do owner na thread do projeto
- **Referências:** PRJ-03, PRJ-07, PRJ-08, PRJ-12, DER-02, RFC-0010, RFC-0015

## 1. Problema

Tirar o relatório da página, em formatos que entram em planilha, em documento de incidente e em anexo de e-mail, sem binário externo.

## 2. Escopo e fora de escopo

- **Escopo:** interface `Exporter` e os quatro formatos.
- **Fora de escopo:** envio do arquivo (e-mail, chat, armazenamento).

## 3. Modelo

Todo exportador parte do `Report` (DER-02), nunca do HTML. Assim os formatos não dependem do desenho da página e são testáveis sozinhos.

| Formato | Conteúdo | Pacote | Dependência |
|---|---|---|---|
| JSON | o `Report` inteiro, com versão de esquema | `report` | biblioteca padrão |
| CSV | uma linha por problema, colunas de DER-02 §5 | `render/csv` | biblioteca padrão |
| DOCX | cabeçalho, resumo, um bloco por problema, tabelas de topo | `render/docx` | biblioteca padrão |
| PDF | o mesmo conteúdo do DOCX | `exporters/pdf` (módulo separado) | `github.com/signintech/gopdf`, a confirmar |

## 4. Contratos

### 4.1 Ports (assinaturas Go)

```go
package report

type Exporter interface {
	Format() string      // "csv", "docx", "pdf"; vira a extensão da rota
	ContentType() string
	Export(ctx context.Context, w io.Writer, r *Report, opts ExportOptions) error
}

type ExportOptions struct {
	Lang string
}
```

JSON, CSV e DOCX vêm registrados. PDF entra com `gopherscope.WithExporter(pdf.New())`.

### 4.2 Rotas HTTP

`GET /sessions/{id}/report.{formato}` (RFC-0009 §4.2).

### 4.3 Eventos

Não se aplica.

## 5. Algoritmos e regras

- **R1 — JSON.** Campo `schema_version`. Mudança incompatível sobe a versão.
- **R2 — CSV.** `encoding/csv`, UTF-8 com BOM (para o Excel abrir acentos), separador vírgula, cabeçalho na primeira linha, colunas e ordem fixas (DER-02 §5). Uma segunda variante `?table=top&profile=<kind>` exporta a tabela de topo de um perfil.
- **R3 — Injeção de fórmula.** Célula que começa por `=`, `+`, `-`, `@`, tabulação ou retorno de carro recebe um apóstrofo na frente (PRJ-07 §4).
- **R4 — DOCX.** Pacote ZIP com as partes mínimas do formato: `[Content_Types].xml`, `_rels/.rels`, `word/document.xml`, `word/styles.xml`. O documento usa só parágrafos com estilo (título, título 1 a 3, normal, código) e tabelas simples. Texto sempre passa por escape de XML. Sem imagem na v1: o flame graph não entra no DOCX. A lista exata de partes e de elementos exigidos por Word, LibreOffice e Google Docs é fixada na primeira tarefa de DOCX, com teste manual registrado `[não verificado: conjunto mínimo aceito pelos três leitores]`.
- **R5 — PDF.** Tamanho A4, fonte embutida com suporte a acentos, cabeçalho e rodapé com serviço, data e página. Conteúdo: o mesmo do DOCX. Fonte tipográfica embutida no módulo, com licença que permita redistribuição (a escolher na tarefa).
- **R6 — Aviso.** DOCX e PDF trazem no cabeçalho o aviso de PRJ-07 §4. O CSV não comporta texto livre sem quebrar a tabela: nele o aviso vai no nome do arquivo (R7).
- **R7 — Nome do arquivo.** `gopherscope-<serviço>-<AAAAMMDD-HHMMSS>-INTERNO.<ext>`, com caracteres do serviço reduzidos a letras, dígitos e hífen.
- **R8 — Fluxo.** Exportadores escrevem direto no `io.Writer`, sem montar o arquivo inteiro em memória quando o formato permite (CSV sim; DOCX e PDF não).

## 6. Estados e erros

Formato pedido sem exportador registrado: 404 `exporter_unavailable`, com a mensagem dizendo qual módulo importar.

## 7. Segurança

R3 e R6. O exportador não lê nada além do `Report`.

## 8. Observabilidade

Formato, tamanho e duração no log.

## 9. Plano de teste

Os de PRJ-08 §4, mais:

- **T1.** CSV: ida e volta com `encoding/csv`; campos com vírgula, aspas, quebra de linha e acento.
- **T2.** R3: cada caractere perigoso.
- **T3.** DOCX: abre como ZIP; cada parte é XML bem formado; contém o título de cada problema.
- **T4.** DOCX: nome de função com `<`, `&` e `"` não quebra o XML.
- **T5.** PDF: cabeçalho `%PDF-`, pelo menos uma página, texto extraível do título.
- **T6.** Relatório vazio (nenhum problema) gera arquivo válido nos quatro formatos.
- **T7.** Teste manual registrado: DOCX aberto no Word, no LibreOffice e no Google Docs; PDF aberto em dois leitores.

## 10. Abertos

- Biblioteca de PDF (`gopdf` ou `maroto/v2`): dono construtor, na primeira tarefa de PDF, com o critério de PRJ-12 §3.5.
- PDF dentro do módulo raiz, para não exigir importação extra: owner (ADR-0010).

### 10.1 Revisões registradas

- **2026-11-25 — Texto dos problemas.** Títulos, explicações e sugestões exportados são os de RFC-0015 (texto humanizado, números formatados por idioma); os valores crus continuam nas colunas e campos de evidência.
- **2026-11-28 — BE-F3-001: exportador CSV (decisões de implementação).** (a) Colunas do `?table=top&profile=<kind>`: `function`, `flat`, `flat_pct`, `cum`, `cum_pct`, `origin`, com as linhas de `top_flat` (no máximo 20, como a página) e os valores de `top_cum` pelo nome da função; função fora de `top_cum` deixa as duas células `cum` vazias. (b) R3 vale para as colunas de texto (`session_id`, `service`, `code`, `subtype`, `severity`, `confidence`, `function`, `file`, `attribution`, `profile`, `metric`, `unit`, `title`, `fix`), com espaço e controle antes de `= + - @` tratados como prefixo; as colunas numéricas (`line`, `value`, `threshold`) não recebem texto do perfil e não passam por R3. (c) Número negativo legítimo em `value` e `threshold` fica como número, sem apóstrofo (`-3.5`). (d) `value` e `threshold` saem crus, com `strconv` sem notação exponencial, sem o arredondamento de ratio de DER-01 §1.5, porque RFC-0015 §10.1 (2026-11-25) manda os valores crus nas colunas de evidência; valor não finito sai vazio. (e) `flat_pct` e `cum_pct` são percentuais com duas casas do total do último tipo de amostra; total zero dá `0.00`. (f) `?lang=` vale no CSV: `title` e `fix` saem no idioma da requisição (RFC-0015 §3.1, DER-02 §5), renderizados sobre uma cópia do relatório. (g) Nome do anexo de R7 vale para todas as formas da rota, JSON incluído, por `report.FileName`. (h) Erro do exportador antes do primeiro byte responde 500 `internal`; depois do primeiro byte só registra no log (`gopherscope.export_failed`). (i) **Furo da BE-F1-015 corrigido nesta tarefa (RFC-0001 §4, §4.1 acima):** `WithExporter(e report.Exporter) Option` existe em `options.go`; `gopherscope.New` registra `csv.New()` por padrão. Um `WithExporter` do mesmo `Format()` substitui o padrão; dois `WithExporter` do mesmo formato fazem `New` falhar com erro que cita `WithExporter`; `nil`, `json` e formato fora de `csv`, `docx`, `pdf` são erro, porque `json` é sempre servido e não se substitui. `render/csv` importado pela raiz não viola ADR-0017 nem `internal/archtest` (r1 só checa terceiros; r3 só restringe `detector`).
- **2026-11-28 — R7: limite do nome do serviço no anexo (revisão do PR #64, achado B1).** R7 não fixava tamanho: um `WithService` de 5 KB gerava um `Content-Disposition` de 5 KB. O trecho do serviço em `report.FileName` passa a ter no máximo 64 bytes (`maxServiceSlug`), cortado antes de tirar o hífen final; `TestFileNameLongService`.
- **2026-11-28 — BE-F3-002: conjunto mínimo de partes do DOCX (R4; teste manual pendente).** Partes geradas, nesta ordem: `[Content_Types].xml`, `_rels/.rels`, `word/_rels/document.xml.rels`, `word/document.xml` e `word/styles.xml`. A quinta parte é acrescentada às quatro de R4 porque, sem `word/_rels/document.xml.rels`, o `styles.xml` não fica ligado ao documento e Título, Título 1 a 3 e Código não são aplicados; a fonte consultada (Microsoft Learn sobre OOXML; *Open XML Explained*) diz que o estilo é ligado pela relação da parte principal. `[não verificado: leitura direta do ECMA-376 Parte 2 e o comportamento de cada leitor]`. Elementos aceitos: `w:document` com `w:body`; parágrafos `w:p` com `w:pStyle` (Title, Heading1, Heading2, Heading3, Normal, Code) e `w:t xml:space="preserve"`; tabelas `w:tbl` com `w:tblPr` (largura e bordas), `w:tblGrid` com um `w:gridCol` por coluna e `w:tr`/`w:tc` com `w:tcPr` e ao menos um `w:p` por célula. Nenhum texto do perfil entra sem `esc` (`xml.EscapeText`, que escapa a quebra de linha como `&#xA;` e troca por U+FFFD os caracteres proibidos em XML 1.0, UTF-8 inválido incluído). ZIP com `zip.CreateHeader`, data fixa de 2026-01-01 UTC e método Deflate, para que o mesmo relatório dê os mesmos bytes. Sem parte de imagem. Leitores: Word, LibreOffice e Google Docs `[não verificado: abertura manual pendente; o Passo 6 da BE-F3-002 espera a resposta do owner, com a versão de cada leitor e a data]`. Rótulos e aviso (R6) em três idiomas (pt-BR, en-US, es-ES), com `?lang=` e idioma ausente caindo em pt-BR. Tabela de topo em unidade humana e percentual de `report.FormatPercent`, como a página (`render/html/top.go`): valor por `report.FormatValue` da unidade do tipo de amostra padrão, cru se a unidade não tiver formato; data da sessão em UTC no formato `AAAA-MM-DD HH:MM UTC` (o RFC não fixa formatador de data), e `—` quando não há data de término.
- **2026-11-28 — BE-F3-002: teste manual T7 do DOCX aprovado.** O owner abriu `render/docx/testdata/sample.docx` no Word, no LibreOffice e no Google Docs, sem erro e com acentos corretos. Na primeira rodada pediu espaço entre os itens; os estilos ganharam espaçamento (`pPrDefault` after=80, títulos com before/after, borda inferior no título de cada problema) e a segunda amostra foi aprovada.
