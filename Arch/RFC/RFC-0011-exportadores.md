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
- PDF dentro do módulo raiz, para não exigir importação extra: owner (ADR-0010). Adiado para depois da v1.0.0 (decisão do owner, 2026-12-02; ver §10.1).

### 10.1 Revisões registradas

- **2026-11-25 — Texto dos problemas.** Títulos, explicações e sugestões exportados são os de RFC-0015 (texto humanizado, números formatados por idioma); os valores crus continuam nas colunas e campos de evidência.
- **2026-11-28 — BE-F3-001: exportador CSV (decisões de implementação).** (a) Colunas do `?table=top&profile=<kind>`: `function`, `flat`, `flat_pct`, `cum`, `cum_pct`, `origin`, com as linhas de `top_flat` (no máximo 20, como a página) e os valores de `top_cum` pelo nome da função; função fora de `top_cum` deixa as duas células `cum` vazias. (b) R3 vale para as colunas de texto (`session_id`, `service`, `code`, `subtype`, `severity`, `confidence`, `function`, `file`, `attribution`, `profile`, `metric`, `unit`, `title`, `fix`), com espaço e controle antes de `= + - @` tratados como prefixo; as colunas numéricas (`line`, `value`, `threshold`) não recebem texto do perfil e não passam por R3. (c) Número negativo legítimo em `value` e `threshold` fica como número, sem apóstrofo (`-3.5`). (d) `value` e `threshold` saem crus, com `strconv` sem notação exponencial, sem o arredondamento de ratio de DER-01 §1.5, porque RFC-0015 §10.1 (2026-11-25) manda os valores crus nas colunas de evidência; valor não finito sai vazio. (e) `flat_pct` e `cum_pct` são percentuais com duas casas do total do último tipo de amostra; total zero dá `0.00`. (f) `?lang=` vale no CSV: `title` e `fix` saem no idioma da requisição (RFC-0015 §3.1, DER-02 §5), renderizados sobre uma cópia do relatório. (g) Nome do anexo de R7 vale para todas as formas da rota, JSON incluído, por `report.FileName`. (h) Erro do exportador antes do primeiro byte responde 500 `internal`; depois do primeiro byte só registra no log (`gopherscope.export_failed`). (i) **Furo da BE-F1-015 corrigido nesta tarefa (RFC-0001 §4, §4.1 acima):** `WithExporter(e report.Exporter) Option` existe em `options.go`; `gopherscope.New` registra `csv.New()` por padrão. Um `WithExporter` do mesmo `Format()` substitui o padrão; dois `WithExporter` do mesmo formato fazem `New` falhar com erro que cita `WithExporter`; `nil`, `json` e formato fora de `csv`, `docx`, `pdf` são erro, porque `json` é sempre servido e não se substitui. `render/csv` importado pela raiz não viola ADR-0017 nem `internal/archtest` (r1 só checa terceiros; r3 só restringe `detector`).
- **2026-11-28 — R7: limite do nome do serviço no anexo (revisão do PR #64, achado B1).** R7 não fixava tamanho: um `WithService` de 5 KB gerava um `Content-Disposition` de 5 KB. O trecho do serviço em `report.FileName` passa a ter no máximo 64 bytes (`maxServiceSlug`), cortado antes de tirar o hífen final; `TestFileNameLongService`.
- **2026-11-28 — BE-F3-002: conjunto mínimo de partes do DOCX (R4; teste manual pendente).** Partes geradas, nesta ordem: `[Content_Types].xml`, `_rels/.rels`, `word/_rels/document.xml.rels`, `word/document.xml` e `word/styles.xml`. A quinta parte é acrescentada às quatro de R4 porque, sem `word/_rels/document.xml.rels`, o `styles.xml` não fica ligado ao documento e Título, Título 1 a 3 e Código não são aplicados; a fonte consultada (Microsoft Learn sobre OOXML; *Open XML Explained*) diz que o estilo é ligado pela relação da parte principal. `[não verificado: leitura direta do ECMA-376 Parte 2 e o comportamento de cada leitor]`. Elementos aceitos: `w:document` com `w:body`; parágrafos `w:p` com `w:pStyle` (Title, Heading1, Heading2, Heading3, Normal, Code) e `w:t xml:space="preserve"`; tabelas `w:tbl` com `w:tblPr` (largura e bordas), `w:tblGrid` com um `w:gridCol` por coluna e `w:tr`/`w:tc` com `w:tcPr` e ao menos um `w:p` por célula. Nenhum texto do perfil entra sem `esc` (`xml.EscapeText`, que escapa a quebra de linha como `&#xA;` e troca por U+FFFD os caracteres proibidos em XML 1.0, UTF-8 inválido incluído). ZIP com `zip.CreateHeader`, data fixa de 2026-01-01 UTC e método Deflate, para que o mesmo relatório dê os mesmos bytes. Sem parte de imagem. Leitores: Word, LibreOffice e Google Docs `[não verificado: abertura manual pendente; o Passo 6 da BE-F3-002 espera a resposta do owner, com a versão de cada leitor e a data]`. Rótulos e aviso (R6) em três idiomas (pt-BR, en-US, es-ES), com `?lang=` e idioma ausente caindo em pt-BR. Tabela de topo em unidade humana e percentual de `report.FormatPercent`, como a página (`render/html/top.go`): valor por `report.FormatValue` da unidade do tipo de amostra padrão, cru se a unidade não tiver formato; data da sessão em UTC no formato `AAAA-MM-DD HH:MM UTC` (o RFC não fixa formatador de data), e `—` quando não há data de término.
- **2026-11-28 — BE-F3-002: teste manual T7 do DOCX aprovado.** O owner abriu `render/docx/testdata/sample.docx` no Word, no LibreOffice e no Google Docs, sem erro e com acentos corretos. Na primeira rodada pediu espaço entre os itens; os estilos ganharam espaçamento (`pPrDefault` after=80, títulos com before/after, borda inferior no título de cada problema) e a segunda amostra foi aprovada.
- **2026-11-28 — BE-F3-003, Passo 1: biblioteca de PDF e fonte escolhidas.** Conferência feita em módulos descartáveis fora do repositório, com Go 1.27.4 (`go version go1.27.4 linux/amd64`): `go list -m -versions` e `go list -m -json <mod>@<v>` (campo `Time`) pelo proxy de módulos; `go get`; `go doc` de cada símbolo citado; `go mod tidy`; `go mod graph | wc -l`; `go list -m all`; `CGO_ENABLED=0 go build ./...`; leitura do `LICENSE` no módulo baixado. Um programa de prova por candidata gerou um PDF A4 com "ação, função, coração, ñ, ü" em negrito, um nome de função de 300 caracteres sem espaço quebrado em várias linhas com a fonte monoespaçada, uma tabela de duas colunas e um rodapé; a saída foi conferida com `pdftotext` e `pdffonts` do poppler 24.02.0 (ferramenta só da conferência, fora do produto, ADR-0003, ADR-0010 §7). `github.com/go-pdf/fpdf` (v0.9.0, 2023-09-13) e `github.com/jung-kurt/gofpdf` (v1.16.2, 2019-11-19) ficam fora: última versão há mais de 12 meses (PRJ-12 §3.5).

  | Critério (lacuna 1 da BE-F3-003) | `github.com/signintech/gopdf` | `github.com/johnfercher/maroto/v2` |
  |---|---|---|
  | Última versão e data | v0.38.6, 2026-11-21 (v0.38.2 a v0.38.6 entre 2026-10-13 e 2026-11-21) | v2.4.4, 2026-10-22 (v2.4.1 a v2.4.4 entre 2026-08-18 e 2026-10-22) |
  | Licença | MIT | MIT |
  | Licença das dependências linkadas | `phpdave11/gofpdi` MIT; `pkg/errors` BSD-2 | MIT, BSD-3 e Apache-2.0 (`pdfcpu`, `xdg-go/stringprep`); `go.yaml.in/yaml/v3` MIT e Apache |
  | Go puro (`CGO_ENABLED=0 go build ./...`) | exit 0 | exit 0 |
  | `go mod graph \| wc -l` (após `go mod tidy`) | 7 | 114 |
  | `go list -m all` (inclui o módulo de prova) | 4 | 36 |
  | Módulos linkados no binário (`go list -deps`) | 3: `gopdf`, `phpdave11/gofpdi`, `pkg/errors` | 14, entre eles `pdfcpu`, `phpdave11/gofpdf`, `boombuler/barcode`, `golang.org/x/crypto`, `golang.org/x/image`, `golang.org/x/text` e `go.yaml.in/yaml/v3` |
  | Dependência transitiva parada | `phpdave11/gofpdi`, pseudo-versão de 2021-12-12; `pkg/errors` v0.8.1 | o motor de renderização é `phpdave11/gofpdf` v1.4.3, de 2025-05-01, a mais de 12 meses de 2026-11-28 |
  | Documento e página | `GoPdf.Start(Config)`, `Config.PageSize`, `PageSizeA4`, `GoPdf.AddPage()`, `GoPdf.WriteTo(io.Writer)`, `GoPdf.GetBytesPdf()` | `maroto.New(cfgs ...*entity.Config) core.Maroto`, `config.NewBuilder().WithPageSize(pagesize.A4)`, `Maroto.Generate() (core.Document, error)`, `Document.GetBytes()` |
  | TTF embutida por bytes | `GoPdf.AddTTFFontData(family string, fontData []byte) error`; negrito por `AddTTFFontDataWithOption(family, data, TtfOption{Style: gopdf.Bold})` | `fontrepository.New().AddUTF8FontFromBytes(family, fontstyle.Type, []byte).Load()` e `WithCustomFonts` |
  | Codificação da fonte no PDF (`pdffonts`) | CID TrueType, Identity-H, embutida, com ToUnicode | CID TrueType, Identity-H, embutida, com ToUnicode |
  | Acentos extraídos com `pdftotext` | "ação, função, coração, ñ, ü" inteiro | "ação, função, coração, ñ, ü" inteiro |
  | Quebra de linha | `GoPdf.SplitText(text, width) ([]string, error)` quebra no meio da palavra (300 caracteres em 4 linhas dentro de 515 pt); `SplitTextWithWordWrap` quebra em espaço; `MultiCell(*Rect, string)` | `props.Text.BreakLineStrategy`: `breakline.EmptySpaceStrategy` e `breakline.DashStrategy` (300 caracteres em 4 linhas, com hífen no fim) |
  | Tabela | `GoPdf.NewTableLayout(startX, startY, rowHeight float64, maxRows int) TableLayout` com `AddColumn`, `AddRow`, `DrawTable` | grade de linhas e colunas (`row.New`, `col.New`, `text.NewCol`); `list.Build[T Listable]` |
  | Cabeçalho, rodapé e "página N de M" | `AddHeader(func())` e `AddFooter(func())`, chamados por `AddPage`; total de páginas só por `PlaceHolderText` e `FillInPlaceHoldText`, marcados `[experimental]` na doc; na prova o total saiu cerca de 6 pt abaixo da linha base do resto do rodapé | `RegisterHeader`, `RegisterFooter` e `WithPageNumber(props.PageNumber{Pattern: "página {current} de {total}"})` |
  | MediaBox A4 | `[ 0 0 595.00 842.00 ]` | `[0 0 595.28 841.89]` (dentro da tolerância de 1 pt de `TestA4`) |
  | Compressão desligável (para extrair texto nos testes só com a biblioteca padrão) | `GoPdf.SetNoCompression()`, `SetCompressLevel(int)` | `WithCompression(false)` |
  | Fonte padrão sem TTF | não há: `SetFont` sem `AddTTF*` devolve `font family not found`, e `Cell` sem fonte definida entra em pânico (nil pointer dereference) | fontes core do gofpdf `[não verificado: comportamento com acento]` |
  | Glifo ausente na fonte | `TtfOption.OnGlyphNotFound func(rune)` e `OnGlyphNotFoundSubstitute func(rune) rune`; o padrão `DefaultOnGlyphNotFoundSubstitute` troca por espaço | `[não verificado]` |

  **Decisão: `github.com/signintech/gopdf` v0.38.6**, a proposta de ADR-0010 §5. Motivos: (1) 3 módulos linkados contra 14, e `go mod graph` com 7 linhas contra 114, o que pesa num módulo que existe para não carregar dependência (ADR-0010 §5); (2) ativo, com última versão há 7 dias; (3) o motor do maroto/v2 é `phpdave11/gofpdf`, sem versão desde 2025-05-01, o que já dispara o gatilho (b) de ADR-0010 e PRJ-11/R-DEP-02 por uma dependência transitiva; (4) tudo o que R5 pede tem API conferida: A4, TTF por bytes com ToUnicode, quebra no meio da palavra para nome de função longo, tabela, cabeçalho e rodapé por página e compressão desligável para os testes. Custos aceitos: `phpdave11/gofpdi`, pseudo-versão de 2021, vai linkado (serve para importar páginas de PDF, que o exportador não usa) e fica sob o mesmo gatilho R-DEP-02; o "de M" do rodapé exige ou a API experimental de placeholder (com a linha base acertada à mão) ou renderizar duas vezes, a primeira só para contar as páginas. A escolha entre as duas fica no Passo 4, que registra aqui o caminho tomado. Licença MIT, compatível com a Apache-2.0 do projeto (`LICENSE` da raiz), o que fecha a lacuna 3 da BE-F3-003 sem condição.

  **Fonte: Go fonts (Go Regular, Go Bold e Go Mono), versão 2.010 (tabela `name`),** de Bigelow & Holmes para o projeto Go, copiadas sem alteração de `golang.org/x/image@v0.48.0/font/gofont/ttfs/` (tag de 2026-11-09) para `exporters/pdf/fonts/`, sem importar `golang.org/x/image` no módulo do exportador. Licença: a BSD-3 do projeto Go, lida em `font/gofont/ttfs/README` do mesmo módulo ("Copyright (c) 2016 Bigelow & Holmes Inc."; redistribuição em fonte e em binário permitida, com o aviso reproduzido). Cobertura conferida com `golang.org/x/image/font/sfnt` (`Font.GlyphIndex` sobre cada rune; o programa acusa 16 de 16 glifos ausentes num intervalo CJK, o que prova que ele detecta falta): nenhum glifo ausente de U+00A0 a U+00FF (Latin-1, sem U+00AD) e de U+0100 a U+017F (Latin Extended-A) nas três fontes. SHA-256 dos arquivos avaliados, que o Passo 4 copia sem mudança:

  | Arquivo | Bytes | SHA-256 |
  |---|---|---|
  | `Go-Regular.ttf` | 148672 | `197d9f3703b4c00af609178876a8d73e396f64fe438b2c871778566632374be3` |
  | `Go-Bold.ttf` | 151748 | `c18494baa7ea35b8dbfac3861787d360b9c0ab91232562371a09e6fbf09aaa40` |
  | `Go-Mono.ttf` | 173248 | `8bc66a0154bbf69cd24e5bde41a12ec9495c8a242c5def2255e4a164900f1ed7` |

  Comparação de fontes (lacuna 2), regular + negrito + monoespaçada, mesma conferência de cobertura, todas sem glifo ausente nos dois intervalos:

  | Fonte | Licença | Origem conferida | Tamanho das três |
  |---|---|---|---|
  | **Go fonts 2.010** (escolhida) | BSD-3 (projeto Go) | `golang.org/x/image@v0.48.0` | 473668 bytes |
  | Noto Sans 2.015 e Noto Sans Mono 2.014 | SIL OFL 1.1 | `github.com/notofonts/notofonts.github.io`, `fonts/NotoSans` e `fonts/NotoSansMono`, `hinted/ttf` | 1849484 bytes |
  | DejaVu Sans e DejaVu Sans Mono 2.37 | Bitstream Vera, com mudanças do DejaVu em domínio público | release `version_2_37` de `github.com/dejavu-fonts/dejavu-fonts` | 1803472 bytes |
  | Liberation | SIL OFL 1.1 `[não verificado: o download da release 2.1.5 devolveu 404; licença e cobertura não conferidas]` | — | — |

  Motivos da fonte: cumpre o critério da lacuna 2 com um quarto do tamanho embutido das alternativas; vem do mesmo projeto do Go, com versão marcada no proxy de módulos; licença permissiva, compatível com a Apache-2.0. **Interpretação de licença adotada:** o aviso da BSD-3 vai em `exporters/pdf/fonts/Go-LICENSE.txt` e em `exporters/pdf/THIRD_PARTY.md`, que acompanham o módulo; cada PDF gerado embute um subconjunto da fonte, e se isso conta como "redistribuição em binário" que exige o aviso no próprio PDF fica `[não verificado]` e é pendência do owner. Se o owner preferir uma licença feita para fonte, a substituta é a Noto (OFL 1.1, que permite embutir em documento), ao custo de cerca de 1,4 MB a mais no módulo.

  **Fatos para os passos seguintes.** (a) O gopdf codifica o texto por índice de glifo (operador `TJ` com hex de 4 dígitos) e grava ToUnicode: `TestTitleExtractable` e `TestAccents` comparam pelo mapa ToUnicode, com `SetNoCompression()` na opção interna de teste. (b) A prova negativa da Verificação ("trocar a fonte embutida pela fonte padrão da biblioteca faz `TestAccents` falhar") não se aplica ao gopdf, que não tem fonte padrão; proposta para o orquestrador: uma TTF sem os glifos acentuados, ou um `OnGlyphNotFound` que conta os glifos ausentes e o teste exige zero. (c) `Cell` sem fonte entra em pânico: `TestRecover` e o `recover` de `Export` (Passo 4) cobrem esse caminho. (d) O padrão do gopdf troca glifo ausente por espaço, não por `?`: o teste de acento procura a palavra inteira, não a ausência de `?`.

- **2026-11-28 — BE-F3-003, Passos 2 a 7: exportador PDF (decisões de implementação e diferenças em relação à tarefa).** (a) **Interface:** `WithMonoFont(mono []byte) Option` acrescentado a `WithFont(regular, bold []byte)`, para a fonte da pilha; `nil` mantém a fonte embutida, e `WithFont(nil, nil)` é o padrão. (b) **Páginas N de M:** o layout roda duas vezes, a primeira para contar as páginas e a segunda para gravar "página N de M" com o total; o corpo não depende do rodapé, então as quebras são as mesmas. `PlaceHolderText` do gopdf ficou de fora por ser experimental. (c) **Leitura nos testes:** o teste inflama os fluxos `FlateDecode` com `compress/zlib` e mapeia cada glifo pela tabela ToUnicode da fonte do `Tf` atual; assim testa o arquivo que sai, sem opção interna de compressão. (d) **Prova negativa de T5 e R5:** `withoutAccents` edita o segmento de cmap que cobre U+00C0 a U+017F (o fim passa a U+00BF); com essa fonte o exportador conta 631 glifos ausentes, a frase de `TestAccents` não sai inteira, e `TestAccentsNegativeProof` exige isso. O glifo ausente vira espaço (padrão do gopdf), então a checagem de `?` sozinha não bastaria. (e) **Pânico da biblioteca:** `run` recupera o pânico e devolve erro; `TestRecover` prova o caminho com um `Cell` sem fonte. (f) **Atalho:** `clean` corta texto acima de 2000 runas com "..."; o gopdf mede cada prefixo ao quebrar linha, e um nome de 1 MiB levou 28 s no teste. Trocar quando a quebra do gopdf deixar de ser quadrática. (g) **Conteúdo:** as chaves e os blocos são os do DOCX (rótulos traduzidos de `render/docx/i18n` da branch `feat/BE-F3-002`, só como leitura, pt-BR, en-US e es-ES); o aviso de R6 vai no cabeçalho de toda página; `?lang=` vale por `ExportOptions.Lang`, com `Localize` sobre cópia, como no CSV. (h) **Furo da raiz (não corrigido nesta tarefa):** a rota sem exportador responde 404 `exporter_unavailable` com "no exporter is registered for this format", sem citar o caminho do módulo que RFC-0011 §6 pede; `TestWithScope` não afirma essa mensagem até a raiz citá-la. (i) **Módulo e CI:** `go.work` não existe no repositório e os satélites não o usam, então não foi criado; `exporters/pdf` entrou no laço do `make tidy-check` e na matriz `satellites` do CI; `exporters/pdf/.golangci.yml` é cópia da config de `adapters/` sem a regra `root`, como `tests/live`. (j) **Cobertura:** 84,7% do módulo; os ramos sem teste são retornos de erro de `SetFont`, `Cell` e `MeasureTextWidth`, que só ocorrem com falha da biblioteca. A meta de 98% das skills de engenharia não foi atingida nesta rodada pendência registrada. (k) **T7 pendente:** `exporters/pdf/testdata/sample.pdf` foi gerado (5 páginas, A4, `%PDF-`, três fontes embutidas com ToUnicode, conferido com `pdftotext` e `pdffonts` só para conferência); a abertura em dois leitores é do owner, e o resultado entra aqui depois dela.
- **2026-11-28 — §6: mensagem do 404 `exporter_unavailable` (BE-F3-003).** A rota dizia só "no exporter is registered for this format". Agora `exporterHint` nomeia o módulo: para `pdf`, importar `github.com/fsvxavier/gopherscope/exporters/pdf` e passar `gopherscope.WithExporter(pdf.New())`; para `csv` e `docx`, que vêm por padrão, registrar um exportador do formato com `WithExporter`. `TestExporterHint`. Fora de `Arquivos` (só `httpapi/routes.go` e teste), justificado por §6.
- **2026-11-28 — BE-F3-003, revisão da PR #66 (rodada 1).** (a) **Defeito corrigido:** `SplitTextWithWordWrap` do gopdf devolve `ErrEmptyString` para texto vazio, então uma célula vazia (função fora de `TopCum`, título ou origem vazios) fazia `report.pdf` responder 500 de forma intermitente; `wrap` agora devolve nenhuma linha para texto vazio. (b) **Tabela do topo:** valores em unidade humana da amostra padrão e fatias por `report.FormatPercent`, como a página e o DOCX (antes: inteiro cru e "0.00" com ponto). (c) **Data:** sessão sem fim mostra "—". (d) **Texto hostil:** `clean` também troca por espaço os controles C1, U+2028/2029 e os controles bidi (U+200E/F, U+202A–202E, U+2066–2069); o gopdf não reordena texto bidi, então o ganho é não levar o caractere ao arquivo. (e) **Furo (h) acima resolvido** pela raiz (`exporterHint`); `TestWithScope` afirma a mensagem. (f) **Cobertura:** PRJ-08 §2 fixa 98% só para o módulo raiz; o módulo satélite fica em 86%, e o resto são retornos de erro de `SetFont`, `Cell` e `MeasureTextWidth` do gopdf, que só ocorrem com falha da biblioteca.
- **2026-11-28 — BE-F3-003: teste manual T7 do PDF aprovado.** O owner abriu `exporters/pdf/testdata/sample.pdf` em dois leitores, sem erro, com acentos corretos, cabeçalho e rodapé em toda página. Na primeira rodada pediu espaço entre os itens; o layout ganhou espaço antes de seções e de cada problema, linha separadora entre problemas, entrelinha maior nos campos e quebra de página antes de título que não cabe; a segunda amostra foi aprovada.
- **2026-12-02 — BE-F5-011: PDF no módulo raiz fica para depois da v1.0.0 (decisão do owner).** O item de §10 "PDF dentro do módulo raiz" ficou fora da lista de itens adiados na conferência de publicação da v1.0.0 (BE-F5-011, Passo 4, item 7; ressalva B2 da revisão do PR #113). O owner decidiu adiá-lo também. A v1.0.0 sai com o PDF no módulo separado `exporters/pdf`, como manda o ADR-0010, e o módulo raiz não importa a biblioteca de PDF. Levar o PDF para o módulo raiz mudaria as dependências permitidas do módulo raiz (PRJ-05 §3) e exigiria ADR.
