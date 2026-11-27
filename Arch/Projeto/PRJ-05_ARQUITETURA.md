# PRJ-05 — Arquitetura

**Projeto GopherScope** · v0.1 (proposta) · 2026-11-22 · Origem: pedido do owner na thread do projeto

## 1. Forma do produto

GopherScope é uma **biblioteca Go embutível** (ADR-0001). Ela roda dentro do processo que analisa, lê os perfis pelo `runtime/pprof` e serve o resultado por um `http.Handler`. Um CLI do mesmo código analisa arquivos já coletados (RFC-0013). Não há servidor, agente nem banco de dados.

## 2. Pipeline

| Etapa | Pacote | Entrada | Saída | RFC |
|---|---|---|---|---|
| 1. Coleta | `collector` | receita (PRJ-04 §4) | perfis brutos em memória | RFC-0002 |
| 2. Normalização | `analysis` | perfil bruto | `ProfileView`: amostras com pilha simbolizada e quadro do usuário marcado | RFC-0003 |
| 3. Detecção | `detector/...` | `ProfileView` de um ou mais perfis | lista de `Finding` | RFC-0004 a RFC-0008 |
| 4. Relatório | `report` | `Finding` + metadados da sessão | `Report` (DER-02) | RFC-0003 §3 |
| 5. Apresentação | `render/html`, `render/csv`, `render/docx`, `exporters/pdf` | `Report` | bytes no formato pedido | RFC-0010, RFC-0011 |

Cada etapa depende só da anterior. Os detectores nunca leem o runtime diretamente: recebem `ProfileView`, o que permite testá-los com arquivos de perfil gravados (PRJ-08 §3).

## 3. Organização do repositório

<!-- check-ids:off -->
```
gopherscope/                         módulo raiz: github.com/fsvxavier/gopherscope
├── gopherscope.go                   API pública: New, Run, Handler
├── options.go, errors.go, doc.go    opções funcionais, erros sentinela, godoc
├── collector/                       coleta in-process e receitas
├── analysis/                        ProfileView, atribuição de quadro, diferença entre retratos
├── detector/                        interface Detector e registro
│   ├── cpu/  mem/  conc/  ioint/  rt/   um pacote por área do catálogo
├── tracex/                          leitura do execution trace (único importador de x/exp/trace)
├── report/                          Report, Finding, Evidence (DER-02); catálogo de texto humanizado (RFC-0015)
├── render/html/  render/csv/  render/docx/   só biblioteca padrão
├── httpapi/                         http.Handler: página, API JSON, downloads
├── cmd/gopherscope/                 CLI
├── internal/archtest/               teste de arquitetura (regras desta seção)
├── internal/testprog/               programas-cobaia com defeito plantado
├── tools/                           ferramentas de desenvolvimento (coverage, doccheck, record, rbcheck, mutation)
├── adapters/                        um módulo Go por framework
│   ├── gin/  echo/  fiber/  fiberv2/  fasthttp/
├── exporters/pdf/                   módulo Go separado (dependência de PDF)
├── integrations/otel/               módulo Go separado (API do OpenTelemetry, ADR-0016)
├── tests/live/                      módulo Go separado: testes ao vivo com Docker e testcontainers-go (ADR-0022)
├── examples/<nome>/                 um exemplo por pasta, módulo próprio, com README e relatórios gerados: healthy, um problem-* por código e um por framework (ADR-0020, ADR-0021, RFC-0016)
└── Arch/                            este acervo
```
<!-- check-ids:on -->

A decisão sobre esta árvore, com as portas e os módulos satélites, está no ADR-0017.

Regras de dependência (impostas por teste de arquitetura, PRJ-08 §2):

1. O módulo raiz importa só a biblioteca padrão, `github.com/google/pprof/profile` e `golang.org/x/exp/trace` (ADR-0003, ADR-0007).
2. Nenhum pacote do módulo raiz importa framework HTTP nem pacote `go.opentelemetry.io`. Framework só entra em `adapters/<nome>` (ADR-0002); o OTel só entra em `integrations/otel` (ADR-0016).
3. `detector/**` não importa `collector`, `httpapi` nem `render/**`.
4. Só `tracex` importa `golang.org/x/exp/trace`; só `analysis` importa `github.com/google/pprof/profile`.
5. Biblioteca decimal: só `github.com/cockroachdb/apd/v3`, e só dentro de `pkg/decimal`, que nasce quando a primeira tarefa precisar. As sete bibliotecas listadas no ADR-0018 §3 são proibidas em todo pacote, teste e fixture de todos os módulos, e nem como dependência direta de `go.mod` (ADR-0018).
6. Driver, cliente ou SDK de infraestrutura (banco, cache, fila, storage, HTTP externo, KMS) só é importado por um wrapper em `pkg/`; os pacotes do pipeline não conhecem o fornecedor. Hoje não existe nenhum no módulo raiz, que não abre conexão de rede; o cliente HTTP do `gopherscope collect` fica em `cmd/gopherscope/pkg/httpclient` (ADR-0017 §11).

## 4. API pública (visão)

As assinaturas completas estão em RFC-0001 §4.1. Em uma frase cada:

- `gopherscope.New(opts ...Option) (*Scope, error)`: cria a instância com limiares, autorização e exportadores.
- `(*Scope).Run(ctx, recipe) (*report.Report, error)`: coleta, analisa e devolve o relatório.
- `(*Scope).Analyze(ctx, inputs) (*report.Report, error)`: analisa perfis já coletados.
- `(*Scope).Handler() http.Handler`: a interface web.

## 5. Concorrência e ciclo de vida

- Uma sessão por vez no processo (PRJ-03/FR-007): o runtime aceita um único perfil de CPU ativo, e o resultado de duas coletas simultâneas se contamina.
- Toda coleta respeita `context.Context`: cancelar a requisição encerra a sessão e restaura as taxas de `block` e `mutex`.
- A ferramenta não cria goroutine permanente. O flight recorder é a única exceção e é opcional (ADR-0007).
- As goroutines e alocações do próprio GopherScope são filtradas da análise por rótulo de pprof e por prefixo de pacote (RFC-0003 §5 R7).

## 6. Dados

Não há banco. O modelo do relatório está em DER-02. As últimas N sessões ficam em memória (padrão 5), com limite de bytes; nada vai para disco sem pedido explícito (RFC-0012 §5 R6).

## 7. Diagramas

- Contexto: `Arch/Diagramas/c4/c4-1-contexto.md`
- Contêineres: `Arch/Diagramas/c4/c4-2-containers.md`
- Componentes: `Arch/Diagramas/c4/c4-3-componentes.md`
- Sequência de uma sessão: `Arch/Diagramas/sequencia/01-sessao-de-diagnostico.md`
