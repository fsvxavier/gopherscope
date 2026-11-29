# Estabilidade da API

[English](api-stability.md) · [Português (Brasil)](api-stability.pt-BR.md) · [Español](api-stability.es-ES.md)

> **Estado: proposta, aguardando confirmação do owner.** A seção 2 é a promessa de compatibilidade da v1.0.0, como proposta na
> BE-F4-008 (lacuna 1). Ela não vale até o owner confirmar. A tag `v1.0.0` não é criada antes dessa confirmação, e a licença e o
> caminho do módulo também precisam ser confirmados (lacuna 3).

## 1. O que é API pública

API pública é o que quem importa o gopherscope pode depender. Ela tem estas partes:

- **Identificadores Go.** Todo identificador exportado de todo pacote público de cada módulo da release: o módulo raiz
  `github.com/fsvxavier/gopherscope` e os satélites `adapters/*`, `exporters/pdf`, `integrations/otel` e `cmd/gopherscope`.
  A superfície exata está em `api/<módulo>.txt` e é conferida por `make apicheck`. Uma mudança na superfície reprova o build até o
  arquivo ser regerado (`make apicheck-update`) e a mudança ser justificada no pull request.
- **JSON do relatório.** O esquema é a versão 1 (`schema_version`, DER-02). `report.Decode` recusa qualquer outra versão com um erro
  que cita `schema_version`.
- **Colunas do CSV de problemas.** As 18 colunas de DER-02 §5, na ordem (`render/csv`, `Columns`).
- **Códigos de problema.** Os códigos do catálogo, listados em `api/codes.txt`. Os três catálogos de idioma têm os mesmos códigos.
- **Contrato HTTP do handler.** As rotas e o JSON estão em RFC-0009 §4.2 e DER-02. Não há OpenAPI gerado.

Não é API pública: os pacotes sob `internal/`, `tools/`, `tests/` e `examples/`. Os módulos de `examples/` são programas para quem lê,
não bibliotecas.

## 2. Promessa de compatibilidade (proposta)

Dentro da linha 1.x:

1. As versões seguem o [Versionamento Semântico](https://semver.org/lang/pt-BR/).
2. Nenhum identificador exportado é removido, renomeado nem alterado de forma incompatível.
3. Nenhum campo do JSON do relatório é removido, renomeado nem muda de tipo. Nenhuma coluna do CSV é removida, renomeada nem
   reordenada. Uma coluna nova no CSV é um esquema novo, não uma edição da v1.
4. Acréscimos são permitidos: identificadores exportados novos, campos opcionais novos no JSON, códigos de problema novos. Cada
   acréscimo aparece em `api/*.txt` na mesma mudança.
5. Os códigos de problema são contrato. Um código nunca é removido nem renomeado.
6. Limiares padrão e a redação dos textos do catálogo podem mudar em versão menor. O código, a severidade e a evidência de um
   achado não mudam de significado.
7. Identificador descontinuado leva um comentário `Deprecated:` com o substituto. Ele é removido no mais cedo na próxima versão
   maior.

Fica fora da promessa:

- `tracex` e tudo que depende de `golang.org/x/exp/trace`, enquanto esse pacote for experimental (ADR-0007).
- Números de desempenho, inclusive as medições de custo de `docs/overhead.md`.
- O layout da página HTML, do PDF e do DOCX, e o texto dos logs.
- Versões do Go fora da matriz suportada em `docs/go-versions.md`.
- Dependências dos módulos satélites além das versões mínimas registradas no `go.mod` de cada um.

## 3. Versões de esquema aceitas

Só a versão 1 do esquema é aceita. Não existem versões anteriores: o esquema 1 é o único desde a BE-F0-003. O teste
`report.TestSchemaReadsOnlyVersion1` confere que as versões 0, 2 e 99 são recusadas, e `report.TestSchemaV1Golden` confere que o JSON
de um relatório completo é igual a `report/testdata/schema_v1.golden.json`.

## 4. Como a promessa é conferida

| Regra | Conferência |
|---|---|
| Superfície de cada módulo (§1) | `make apicheck`, teste `tools/apicheck.TestAPISurfaceUnchanged` |
| Nenhum identificador exportado cita tipo interno ou experimental | `tools/apicheck.TestNoInternalLeak` |
| Todo identificador exportado tem comentário godoc que começa pelo nome | `tools/apicheck.TestEveryExportedHasDoc` |
| Esquema JSON 1 | `report.TestSchemaV1Golden`, `report.TestSchemaReadsOnlyVersion1` |
| Colunas do CSV | `internal/archtest.TestCSVColumnsFrozen` |
| Códigos de problema | `internal/archtest.TestCodesFrozen` |
| Satélites publicados sem `replace` e com uma versão da raiz | `internal/archtest.TestNoReplaceInPublishedModules`, `TestModulesRequireSameRoot` |

## 5. Antes da v1.0.0

A tag só é criada quando todos estes itens valem:

- o owner confirma a seção 2 (este documento);
- o owner responde as perguntas de licença e de caminho do módulo (lacuna 3 da BE-F4-008);
- os satélites exigem a release da raiz e não têm diretiva `replace` (`TestNoReplaceInPublishedModules`);
- as decisões sobre a superfície pública listadas em `NEXT_STEPS.md` estão tomadas.
