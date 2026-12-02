# Estabilidade da API

[English](api-stability.md) · [Português (Brasil)](api-stability.pt-BR.md) · [Español](api-stability.es-ES.md)

> **Estado: confirmada pelo owner em 2026-11-29.** A seção 2 é a promessa de compatibilidade da v1.0.0 (BE-F4-008, lacuna 1). A
> licença é Apache-2.0 e o caminho do módulo é `github.com/fsvxavier/gopherscope`; o owner confirmou os dois na mesma data
> (lacuna 3). A tag `v1.0.0` é criada pelo owner, depois dos passos de release da seção 5 e das tarefas abertas de `Arch/Plano/Backend/next_steps.md`.
>
> Fontes: `Arch/Plano/Backend/Tarefas/F4/BE-F4-008.md`, linha de status e lacunas 1 e 3 (owner, 2026-11-29). As mesmas duas confirmações (licença e caminho do módulo) também constam em `Arch/RFC/RFC-0001-fundacao-do-modulo.md` §10.1 (2026-11-25).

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
não bibliotecas. Os identificadores exportados que não fazem parte da promessa estão na seção 6.

## 2. Promessa de compatibilidade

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
- Números de desempenho, inclusive as medições de custo de `docs/overhead.pt-BR.md`.
- O layout da página HTML, do PDF e do DOCX, e o texto dos logs.
- Versões do Go fora da matriz suportada em `docs/go-versions.pt-BR.md`.
- Dependências dos módulos satélites além das versões mínimas registradas no `go.mod` de cada um.
- Os identificadores da seção 6.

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
| Satélites publicados sem `replace` e com uma versão da raiz | `internal/archtest.TestNoReplaceInPublishedModules` (com `GOPHERSCOPE_RELEASE=1`), `TestModulesRequireSameRoot` |

## 5. Ordem do release

A tag só é criada nesta ordem, e cada passo espera o anterior:

1. O módulo raiz recebe a tag `v1.0.0`.
2. Cada satélite passa a exigir `github.com/fsvxavier/gopherscope v1.0.0` no `go.mod` e perde a diretiva `replace`.
   `TestNoReplaceInPublishedModules` roda nesse passo (`GOPHERSCOPE_RELEASE=1`).
3. Cada satélite recebe a tag `<módulo>/v1.0.0`.

Os demais itens do release estão em `Arch/Plano/Backend/next_steps.md`, tarefa BE-F5-011.

## 6. Fora da promessa

Os pacotes e identificadores abaixo estão exportados na v1.0.0 e são mantidos, porque remover um identificador exportado já é uma
mudança incompatível. Eles **não** são cobertos pela seção 2: podem mudar em qualquer release, com entrada em `CHANGELOG.pt-BR.md`, e código
novo não deve depender deles sem abrir uma issue.

| Onde | Identificadores | Motivo |
|---|---|---|
| `analysis/analysistest` (pacote) | `CPU`, `Multi`, `Profile`, `Frame`, `Sample`, `Values`, `ValueType` | Fixtures de teste da análise; acompanham o pacote `analysis`. |
| `pkg/sqltest` (pacote) | `Open`, `Options`, `DB` | Auxiliar de testes de SQL da biblioteca. |
| `integrations/otel/otelscopetest` (pacote) | `Names` | Auxiliar dos testes da integração com OpenTelemetry. |
| `cmd/gopherscope/pkg/httpclient` (pacote) | `New`, `Client`, `Get` | Wrapper HTTP do CLI (ADR-0017 §11), não superfície de biblioteca. |
| `tracex` (pacote) | todos | Leitor de trace sobre `golang.org/x/exp/trace`, experimental (ADR-0007). |
| `analysis` (auxiliares) | `MaskLabels`, `MaskProfileBytes`, `DefaultMaskedKeys`, `ParseGoroutineDump`, `GoroutineDump`, `GoroutineGroup`, `GoroutineInfo`, `Frame`, `IsIOWait`, `IsSyncWait`, `PackageOf`, `SelfExempt`, `SelfMatcher`, `MainModuleFromBuildInfo`, `MainPackageFromBuildInfo`; métodos de visão `BuildFlame`, `Exemplars`, `CarriesLabels`, `ByUserFrame`, `TopCum`, `TopFlat`, `Total`, `UserAttributedRatio`, `Match`, `Site` | Auxiliares do pipeline, usados pelos detectores e pelos renderizadores; não são ponto de entrada estável. |
| `render/html` (auxiliares) | `ScriptSource`, `StyleSource`, `T`, `Langs`, `IndexData`, `LimitsInfo`, `RecipeInfo`, `SessionRow`, `TopRow` | Recursos e modelos de visão da página HTML; o layout da página também fica fora da promessa. |
| `report` (auxiliares) | `Codes`, `Key`, `Lookup`, `Message`, `RenderText`, `FormatBytes`, `FormatCount`, `FormatDuration`, `FormatPercent`, `FormatValue`, `FileName`, `Localize`, `Rates` | Auxiliares de apresentação do relatório; os textos que produzem seguem o item 6 da seção 2. |
| `detector` (registro) | `Register`, `DeclareSymbols`, `DeclareThreshold`, `Declared`, `CatalogNames`, `Symbols`, `Default`, `Merge`, `NotEvaluable` | Registro global dos detectores, usado por `examples/custom-detector`; o contrato ainda está sendo definido. |

Fonte desta seção: a decisão do owner de 2026-11-29, registrada na linha de status de `Arch/Plano/Backend/Tarefas/F4/BE-F4-008.md`, que deixa os símbolos auxiliares fora da promessa. Os identificadores acima são os de `api/*.txt`.

Dentro da promessa, mesmo sendo auxiliares: `Event.Parent`, `ActorFrom` e `WithActor`, e os "helpers de disparo" (a fonte não os nomeia; no pacote raiz, `api/gopherscope.txt` traz `WithTrigger` e o tipo `Trigger`). Eles não estão na tabela acima, então a seção 2 vale para eles integralmente. Fonte: a mesma linha de status da BE-F4-008 (owner, 2026-11-29) e `api/gopherscope.txt`.
