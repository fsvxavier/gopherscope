# ADR-0017 — Estrutura de pacotes em pipeline de cinco etapas, com portas por interface e módulos satélites

- **Status:** ✅ Aceito (owner, 2026-11-25)
- **Data:** 2026-11-23
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** ADR de estrutura do projeto de origem, enviado pelo owner como exemplo em 2026-11-23; conteúdo antes só em PRJ-05 §3
- **Nota de revisão (2026-11-27, ADR-0025):** os catálogos de texto passam a `{pt-BR,en-US,es-ES}.json` (ADR-0025). O resto não muda.
- **Referências:** ADR-0001, ADR-0002, ADR-0003, ADR-0007, ADR-0010, ADR-0016 · RFC de fundação do módulo (RFC-0001) · PRJ-05, PRJ-08
- **Nota de revisão (2026-11-23, wrappers):** por determinação do owner, acrescentado o item 11: driver, cliente ou SDK de infraestrutura só entra por wrapper em `pkg/`. Os demais itens não mudam.

- **Nota de revisão (2026-11-25, árvore):** a árvore ganhou `report/catalog.go`, `report/format.go` e `report/catalog/` (RFC-0015), `tools/` (ferramentas de desenvolvimento, fora do caminho de execução) e `.gremlins.yaml` (ADR-0019). A decisão não muda.

## Contexto

Agentes executam as tarefas do Plano lendo um documento por vez. Um layout ambíguo gera três custos: cada pacote nasce com uma forma diferente, as regras de dependência (núcleo sem framework, leitor de perfil e leitor de trace isolados) ficam difíceis de impor por máquina sem caminhos previsíveis, e a tarefa não consegue dizer "criar `detector/cpu/hotpath.go`" sem explicação adicional.

O projeto de origem resolve isso com arquitetura hexagonal em camadas e bounded contexts. O GopherScope não tem domínio de negócio nem banco: é um pipeline que transforma perfis em relatório. A ideia que se aproveita é a mesma (dependências apontando para dentro e mundo externo atrás de interface), numa forma proporcional a uma biblioteca.

## Decisão

1. **Cinco etapas, um pacote por etapa.** Coleta (`collector`), normalização (`analysis`), detecção (`detector/...`), relatório (`report`) e apresentação (`render/...`, `exporters/pdf`). Cada etapa depende só do resultado da anterior (PRJ-05 §2).
2. **O centro é o modelo.** `report` (o `Report` de DER-02) e `analysis` (`ProfileView`) não importam `collector`, `httpapi`, `render` nem nada de fora além do que as regras 4 e 5 permitem. Detectores recebem `ProfileView` e devolvem `Finding`; nunca leem o runtime.
3. **Portas por interface.** O mundo externo entra por interfaces pequenas, definidas onde são consumidas: `collector.Collector` (RFC-0002 §4.1), `detector.Detector` (RFC-0003 §4.1), `report.Exporter` (RFC-0011 §4.1), `httpapi.Service` (RFC-0009 §4.1), `Store` (RFC-0012 §5 R6) e o observador de eventos (RFC-0012 §8).
4. **Dependências externas do módulo raiz: duas.** `github.com/google/pprof/profile`, só em `analysis` (ADR-0003), e `golang.org/x/exp/trace`, só em `tracex` (ADR-0007). Dependência nova no módulo raiz exige ADR.
5. **Módulos satélites.** Tudo o que traz dependência de terceiro fica em módulo Go próprio: `adapters/<framework>` (ADR-0002), `exporters/pdf` (ADR-0010), `integrations/otel` (ADR-0016) e `cmd/gopherscope` (RFC-0013 §5 R5). Satélite importa o módulo raiz; o módulo raiz nunca importa satélite.
6. **Um pacote por área do catálogo.** `detector/cpu`, `detector/mem`, `detector/conc`, `detector/ioint` e `detector/rt`, espelhando PRJ-04 §3. Os arquivos de cada pacote são os que a tarefa do Plano nomeia: um por regra, ou um por grupo de regras que compartilham o algoritmo.
7. **Forma de pacote.** Todo pacote tem `doc.go`, erros sentinela em `errors.go` quando os expõe, e testes ao lado: `<arquivo>_test.go`, `<arquivo>_benchmark_test.go` e `<arquivo>_integration_test.go` (tag `integration`).
8. **Injeção manual.** `gopherscope.New` monta as dependências com opções funcionais (RFC-0001 §4.1). Sem framework de injeção, sem variável global mutável além do registro de detectores padrão.
9. **Regras impostas por teste de arquitetura no CI.** (a) módulo raiz só importa a biblioteca padrão e as duas dependências do item 4; (b) nenhum framework HTTP e nenhum pacote `go.opentelemetry.io` no módulo raiz; (c) `detector/**` não importa `collector`, `httpapi` nem `render/**`; (d) só `tracex` importa o leitor de trace e só `analysis` importa o leitor de perfil. Cada regra tem um arquivo de fixture que a viola e precisa falhar (PRJ-08 §2).
10. **Programas-cobaia dentro de `internal/testprog`,** um por problema, cada um com a versão defeituosa e a corrigida (PRJ-08 §3). Não são importáveis de fora.
11. **Infraestrutura só por wrapper em `pkg/`.** Driver, cliente ou SDK de infraestrutura (banco, cache, fila, storage, HTTP externo, KMS) só é importado por um wrapper em `pkg/`; os pacotes do pipeline não conhecem o fornecedor. Hoje o módulo raiz não tem nenhuma dessas infraestruturas e não abre conexão de rede; o único HTTP de saída do repositório é o do `gopherscope collect`, isolado em `cmd/gopherscope/pkg/httpclient`. Os casos equivalentes já decididos seguem a mesma forma: `pprof/profile` só em `analysis`, `x/exp/trace` só em `tracex`, `apd` só em `pkg/decimal` (ADR-0018). Infraestrutura nova entra por ADR e por wrapper.

## Estrutura de pastas

A árvore de referência. É a mesma de PRJ-05 §3, aberta até o nível que as tarefas usam:

```
gopherscope/                       # módulo raiz: github.com/fsvxavier/gopherscope
├── go.mod                         # biblioteca padrão + 2 dependências (§4)
├── gopherscope.go                 # New, Run, Analyze, Handler (ADR-0001)
├── options.go  errors.go  doc.go  # injeção manual por opções (§8)
├── collector/                     # etapa 1: coleta in-process e receitas (ADR-0006)
├── analysis/                      # etapa 2: ProfileView, quadro do usuário, delta (ADR-0003, ADR-0005)
├── detector/                      # etapa 3: interface Detector e registro
│   ├── cpu/                       # um pacote por área do catálogo (§6)
│   │   ├── hotpath.go  busyloop.go
│   │   ├── category.go            # serialização, regex e logging
│   │   └── gc.go
│   ├── mem/
│   ├── conc/
│   ├── ioint/
│   └── rt/
├── tracex/                        # leitura do execution trace (ADR-0007)
├── report/                        # etapa 4: Report, Finding, Evidence, Exporter (DER-02)
│   ├── catalog.go  format.go      # texto humanizado e formatação por idioma (RFC-0015)
│   └── catalog/{pt-BR,en-US}.json # catálogo embutido
├── render/                        # etapa 5, só biblioteca padrão
│   ├── html/                      # ADR-0009
│   ├── csv/                       # ADR-0010
│   └── docx/                      # ADR-0010
├── httpapi/                       # http.Handler: página, API JSON, downloads (ADR-0002)
├── internal/
│   ├── archtest/                  # teste de arquitetura e fixtures (§9)
│   └── testprog/<problema>/       # programas-cobaia (§10)
├── adapters/                      # satélites: um módulo Go por framework (ADR-0002)
│   ├── gin/  echo/  fiber/  fiberv2/  fasthttp/
├── exporters/pdf/                 # satélite: dependência de PDF (ADR-0010)
├── integrations/otel/             # satélite: API do OpenTelemetry (ADR-0016)
├── cmd/gopherscope/               # satélite: CLI (RFC-0013)
├── examples/<framework>/          # um exemplo executável por framework
├── tools/                         # ferramentas de desenvolvimento: coverage, doccheck, record, rbcheck, mutation (fora do caminho de execução)
├── .gremlins.yaml                 # mutation testing (ADR-0019)
└── Arch/                          # o acervo (ADR-0014)
```

Sentido das dependências: `httpapi` e `render` dependem de `report`; `detector` depende de `analysis` e de `report`; `collector` não depende de nenhum deles; satélites dependem do módulo raiz.

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Layout plano, todos os arquivos no pacote raiz | Com 22 detectores, coletor, renderizadores e HTTP, a regra de dependência fica impossível de impor por caminho. |
| Hexagonal completo como no projeto de origem (`internal/core`, `internal/adapter`, `pkg/`) | Feito para serviço com domínio de negócio e banco; numa biblioteca, quase tudo precisa ser importável, e `internal/` esconderia a API de extensão (detectores e exportadores do usuário). |
| Um módulo Go por etapa do pipeline | Fronteira imposta pelo compilador, mas custo de versionamento interno sem ganho para quem importa. |
| Framework de injeção de dependência | Reflexão ou geração de código escondem a ordem de construção; opções funcionais bastam. |

## Consequências

- **Positivas:** toda tarefa do Plano nomeia arquivos exatos; as regras de dependência são verificáveis por máquina; detectores testáveis com perfil gravado, sem runtime; dependência de terceiro nunca chega a quem não a usa.
- **Negativas / custos:** vários módulos no mesmo repositório exigem versionamento e CI por módulo; mais pacotes pequenos; mover um pacote público depois da v1.0 é quebra de API.
- **Neutras:** o layout não impõe nada à aplicação que importa a biblioteca.
- **Impacto em outros documentos:** PRJ-05 §3 passa a apontar para cá; RFC-0001 §3 publica a árvore; toda tarefa `BE-` cita caminhos desta árvore; BE-F0-002 implementa o teste de arquitetura.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** média antes da v1.0 (mover pacote é barato); baixa depois, porque caminho de importação é contrato público.
- **Gatilhos:** (a) um pacote de detector passar de trinta arquivos (avaliar subdivisão); (b) uma dependência de terceiro se mostrar necessária no núcleo; (c) pedido de extensão que as portas atuais não atendam.
