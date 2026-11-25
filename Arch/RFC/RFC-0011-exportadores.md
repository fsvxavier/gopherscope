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
