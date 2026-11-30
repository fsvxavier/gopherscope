# Exportação do relatório

[English](export.md) · [Português (Brasil)](export.pt-BR.md) · [Español](export.es-ES.md)

O relatório de uma sessão sai em quatro formatos, todos pela própria página e pela API HTTP (RFC-0009 §4.2, RFC-0011). A tabela
mostra o que cada um traz e como é obtido.

| Formato | Rota | Como é registrado | Tipo de conteúdo | Para quê |
|---|---|---|---|---|
| JSON | `GET /sessions/{id}/report.json` | sempre | `application/json` | contrato de máquina (DER-01, DER-02) |
| CSV | `GET /sessions/{id}/report.csv` | padrão | `text/csv; charset=utf-8` | uma linha por problema, para planilha |
| DOCX | `GET /sessions/{id}/report.docx` | padrão | `application/vnd.openxmlformats-officedocument.wordprocessingml.document` | documento para ler e anexar |
| PDF | `GET /sessions/{id}/report.pdf` | com `gopherscope.WithExporter(pdf.New())` | `application/pdf` | documento de leitura fixa |

Sem o exportador do PDF registrado, o link do PDF não aparece na página e `GET report.pdf` responde `404` com o código
`exporter_unavailable`. A mensagem do erro diz o que importar.

## Registrar o PDF

O PDF fica num módulo próprio, `github.com/fsvxavier/gopherscope/exporters/pdf`, para que o módulo raiz não dependa da biblioteca de
PDF (ADR-0010). Para registrá-lo:

```go
import (
	"github.com/fsvxavier/gopherscope"
	"github.com/fsvxavier/gopherscope/exporters/pdf"
)

s, err := gopherscope.New(
	gopherscope.WithService("checkout"),
	gopherscope.WithAuthorizer(auth),
	gopherscope.WithExporter(pdf.New()),
)
```

Os exemplos em `examples/` fazem isso: `examples/nethttp/main.go`, `examples/gin/main.go` e os outros seis frameworks. O teste ponta a ponta
(`tools/e2e/export_test.go`) baixa os quatro formatos de cada exemplo e falha com `404 exporter_unavailable` no exemplo que perde a linha
do `WithExporter`.

## Nome do arquivo

O `Content-Disposition` da exportação tem o formato:

```
gopherscope-<serviço>-<AAAAMMDD-HHMMSS>-INTERNO.<extensão>
```

O `<serviço>` é o `WithService` em minúsculas, só com letras e dígitos ASCII (o resto vira hífen, sem hífen nas pontas, até 64
caracteres); sem serviço, vale `unknown`. A data é o fim da sessão em UTC.

O sufixo `-INTERNO` avisa que o arquivo é documento interno: ele traz nomes de função, de arquivo e de linha do código do usuário
(ADR-0011, PRJ-07). Não o publique fora da equipe sem revisar o conteúdo.

## CSV

O CSV começa com um BOM UTF-8, para o Excel ler os acentos, e tem uma linha de cabeçalho com 18 colunas, nesta ordem (DER-02 §5, que é o
contrato: uma coluna nova é um novo esquema, não uma edição):

| # | Coluna | # | Coluna |
|---|---|---|---|
| 1 | `session_id` | 10 | `line` |
| 2 | `service` | 11 | `attribution` |
| 3 | `finished_at` | 12 | `profile` |
| 4 | `code` | 13 | `metric` |
| 5 | `subtype` | 14 | `value` |
| 6 | `severity` | 15 | `unit` |
| 7 | `confidence` | 16 | `threshold` |
| 8 | `function` | 17 | `title` |
| 9 | `file` | 18 | `fix` |

Cada problema vira uma linha, na ordem do relatório. Relatório sem problema gera o arquivo com só o cabeçalho, e o `encoding/csv` lê
os dois casos.

Uma célula de texto que a planilha leria como fórmula (o primeiro caractere, depois de espaços e controles, é `=`, `+`, `-` ou `@`)
recebe um apóstrofo na frente, para não ser executada. O conteúdo é mantido; os números não mudam.

### Tabela de um perfil

`?table=top` troca o CSV pela tabela de um perfil: até 20 funções, na ordem de `flat` do perfil, com as colunas `function`, `flat`,
`flat_pct`, `cum`, `cum_pct` e `origin`. O perfil escolhe-se com `profile`:

```
GET /sessions/{id}/report.csv?table=top&profile=cpu
```

Outro valor de `table` responde `404 not_found`, e um perfil que a sessão não coletou também responde `404 not_found`.

## Idioma

`?lang=` escolhe o idioma do texto de qualquer formato (`pt-BR`, `en-US` ou `es-ES`); um valor desconhecido cai no idioma do `Scope`
(`WithLang`). O JSON guarda os textos já prontos no idioma da sessão e não muda com o `?lang=`.

## Garantias verificadas

- Os bytes do DOCX e do PDF servidos por HTTP são os mesmos da exportação do mesmo JSON feita em processo, nos oito exemplos de
  framework (`TestExportAllFrameworks`). O DOCX é montado só com a biblioteca padrão e tem as partes `[Content_Types].xml`,
  `_rels/.rels`, `word/_rels/document.xml.rels`, `word/document.xml` e `word/styles.xml`.
- O PDF começa com `%PDF-` e termina com `%%EOF`, e o `Content-Type` é `application/pdf`.
- A abertura do DOCX e do PDF nos leitores reais é o teste manual de BE-F3-002 e BE-F3-003; este guia não a substitui.
