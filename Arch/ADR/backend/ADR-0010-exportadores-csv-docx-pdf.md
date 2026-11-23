# ADR-0010 — Exportação: CSV e DOCX só com a biblioteca padrão; PDF em módulo separado, em Go puro

- **Status:** 🟡 Proposto (aguarda aceite do owner)
- **Data:** 2026-11-22
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** nenhuma versão anterior (pedido do owner na thread do projeto, 2026-11-22)
- **Referências:** ADR-0002, ADR-0003, ADR-0009, ADR-0017 · RFC de exportadores (RFC-0011) · DER do relatório (DER-02) · PRJ-07, PRJ-11, PRJ-12
- **Nota de revisão (2026-11-23, formato):** reescrito no padrão dos ADRs de exemplo enviados pelo owner (decisão numerada, estrutura de pastas quando cabe, consequências neutras). A decisão não muda.

## Contexto

O owner pede exportação em CSV, DOCX e PDF. As bibliotecas avaliadas estão em PRJ-12 §3.5. Para DOCX, as bibliotecas livres estão paradas e a ativa é comercial. Para PDF há bibliotecas ativas em Go puro (`github.com/signintech/gopdf` v0.38.6 e `github.com/johnfercher/maroto/v2` v2.4.4, pelo proxy de módulos); converter o HTML com um navegador exige o navegador na máquina de produção.

Um arquivo DOCX é um pacote ZIP com partes em XML. O relatório precisa só de títulos, parágrafos e tabelas, que cabem num subconjunto pequeno do formato.

## Decisão

1. **Uma interface.** Todo exportador implementa `report.Exporter` e recebe o `Report`, nunca o HTML (RFC-0011 §4.1). JSON, CSV e DOCX vêm registrados; PDF entra com `gopherscope.WithExporter(pdf.New())`.
2. **CSV com `encoding/csv`.** UTF-8 com BOM, separador vírgula, cabeçalho na primeira linha, colunas e ordem fixas (DER-02 §5; RFC-0011 §5 R2). Mudança de coluna é mudança de contrato.
3. **Injeção de fórmula tratada.** Célula que começa por `=`, `+`, `-`, `@`, tabulação ou retorno de carro recebe um apóstrofo na frente (RFC-0011 §5 R3; PRJ-07 §4).
4. **DOCX mínimo, sem dependência.** O arquivo é gerado com `archive/zip` e `encoding/xml`, com as partes mínimas do formato e só parágrafos com estilo e tabelas (RFC-0011 §5 R4). A viabilidade em Word, LibreOffice e Google Docs é conferida na primeira tarefa de DOCX, com registro manual (PRJ-12 §4).
5. **PDF em módulo separado.** `exporters/pdf` tem `go.mod` próprio; o módulo raiz não importa biblioteca de PDF. A biblioteca proposta é `github.com/signintech/gopdf`, a confirmar na primeira tarefa de PDF, com a decisão registrada em RFC-0011 §10.1.
6. **Mesmo conteúdo em DOCX e PDF,** com o aviso de confidencialidade no cabeçalho (RFC-0011 §5 R5 e R6) e o nome de arquivo padronizado (RFC-0011 §5 R7).
7. **Nenhum binário externo.** Chrome, wkhtmltopdf e LibreOffice ficam proibidos no caminho de exportação.
8. **Alternativa sem dependência.** A folha de impressão da página HTML (ADR-0009) permite gerar PDF pelo navegador de quem lê, sem o módulo de PDF.

## Estrutura de pastas

Exportadores do módulo raiz e o módulo de PDF (§1, §5):

```
gopherscope/
├── report/
│   └── exporter.go                # interface Exporter (§1)
├── render/
│   ├── csv/                       # encoding/csv (§2, §3)
│   └── docx/                      # archive/zip + encoding/xml (§4)
└── exporters/
    └── pdf/                       # módulo Go separado (§5)
        ├── go.mod                 # única dependência de biblioteca de PDF do repositório
        ├── pdf.go                 # New() report.Exporter
        └── fonts/                 # fonte embutida, com licença que permite redistribuir
```

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| `unioffice` para DOCX | Produto comercial. |
| `chromedp` ou wkhtmltopdf para PDF | Exige navegador ou binário em produção; quebra em contêiner mínimo. |
| PDF dentro do módulo raiz | Toda instalação traria a dependência de PDF, mesmo quem nunca exporta. |
| Não exportar DOCX; só PDF | O owner pediu os três formatos. |
| Exportar a partir do HTML | Acopla os exportadores ao desenho da página; o `Report` é o contrato estável. |

## Consequências

- **Positivas:** núcleo sem dependência nova; exportação funciona em contêiner mínimo; PDF trocável sem tocar o núcleo; CSV com colunas estáveis serve a planilha e a script.
- **Negativas / custos:** o DOCX mínimo é código próprio a manter e a testar em três leitores; o PDF não reproduz o HTML pixel a pixel; usar PDF exige importar um módulo a mais.
- **Neutras:** o JSON do `Report` é o formato de referência; os outros são projeções dele.
- **Impacto em outros documentos:** RFC-0011 inteiro; DER-02 §5 (colunas do CSV); PRJ-05 §3; PRJ-07 §4; tarefas de exportação na F3 do Plano.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta — exportadores ficam atrás de interface.
- **Gatilhos:** (a) DOCX mínimo não abrir bem num leitor relevante; (b) a biblioteca de PDF ficar sem versão por 12 meses (PRJ-11/R-DEP-02); (c) pedido de fidelidade visual entre PDF e página.
