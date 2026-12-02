# GopherScope

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

GopherScope é uma **biblioteca Go que lê os perfis do pprof do próprio processo e devolve uma
lista de problemas, cada um com a função e a linha do seu código, a evidência e a correção
sugerida**. Ela monta numa linha em `net/http`, chi, gin, echo, fiber e fasthttp, mostra o
resultado numa página HTML e exporta em CSV, DOCX e PDF. Um CLI do mesmo código analisa arquivos
de perfil já coletados.

> **Estado: v1.0.0, não publicada.** As fases F0 a F4 estão concluídas no código. A fase F5 (dashboards e v1.0) está em andamento: 11 das suas 15 tarefas estão concluídas. As abertas são BE-F5-010 (p99 do trace), BE-F5-014 (p99 de `rt.sched_latency`), BE-F5-015 (custo de CPU do resumo do trace) e BE-F5-011 (publicação), listadas em [`Arch/Plano/Backend/next_steps.md`](Arch/Plano/Backend/next_steps.md). O release depende dessas tarefas e do owner, que cria as tags na ordem de [`docs/api-stability.pt-BR.md`](docs/api-stability.pt-BR.md) §5. Em 2026-11-29 o owner confirmou a promessa de compatibilidade, a licença (Apache-2.0) e o caminho do módulo `github.com/fsvxavier/gopherscope`: ver [`docs/api-stability.pt-BR.md`](docs/api-stability.pt-BR.md) e [`LICENSE`](LICENSE) (`PLANO_STATUS.md`, `Arch/Plano/Backend/roadmap.md`).

## Instalação

```bash
go get github.com/fsvxavier/gopherscope
```

Requer Go 1.26 ou mais novo (ADR-0012).

API pública, o que a promessa de compatibilidade cobre e o que fica fora dela: [`docs/api-stability.pt-BR.md`](docs/api-stability.pt-BR.md).

## Uso pela API Go

```go
s, err := gopherscope.New(gopherscope.WithService("checkout"), gopherscope.WithLang("en-US"))
if err != nil {
	log.Fatal(err) // a configuração inválida falha aqui, com o nome da opção
}
r, err := s.Run(ctx, collector.Recipe{Name: "full", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
```

`New` não inicia goroutine. `Run` coleta a receita numa sessão (uma por processo: a segunda devolve `ErrBusy`), analisa e devolve o
`*report.Report`; `Analyze` analisa perfis já gravados. O texto humanizado sai no idioma de `WithLang` (`pt-BR` por padrão). O exemplo
completo está em `examples/library` (módulo próprio, com `replace` para a raiz: `cd examples/library && go run .`). `Handler` e `HandlerAt`
servem a página e a API (F2); sem autorizador, toda rota responde 403 (ADR-0011).

## Uso com HTTP

Um `http.Handler` monta a página e a API em `net/http` ou no framework que a aplicação usa. Este início rápido monta em `net/http`:

```go
package main

import (
	"errors"
	"log"
	"net/http"

	"github.com/fsvxavier/gopherscope"
)

// authorize recusa tudo até o serviço trocar esta função: sessão, token ou rede interna (docs/security.md).
func authorize(*http.Request) error { return errors.New("configure o autorizador") }

func main() {
	s, err := gopherscope.New(
		gopherscope.WithService("checkout"),
		gopherscope.WithAuthorizer(authorize),
	)
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/debug/gopherscope/", s.HandlerAt("/debug/gopherscope"))
	log.Fatal(http.ListenAndServe("127.0.0.1:8080", mux))
}
```

Em `/debug/gopherscope/` a página lista as receitas e inicia uma sessão; o relatório sai em HTML, JSON e nos formatos exportados.

| Framework | Módulo | Documentação |
|---|---|---|
| `net/http`, chi v5 | `github.com/fsvxavier/gopherscope` | [`docs/integration.pt-BR.md`](docs/integration.pt-BR.md) |
| gin | `github.com/fsvxavier/gopherscope/adapters/gin` | [`docs/integration.pt-BR.md`](docs/integration.pt-BR.md) |
| echo v5 | `github.com/fsvxavier/gopherscope/adapters/echo` | [`docs/integration.pt-BR.md`](docs/integration.pt-BR.md) |
| echo v4 | `github.com/fsvxavier/gopherscope/adapters/echov4` | [`docs/integration.pt-BR.md`](docs/integration.pt-BR.md) |
| fiber v3 | `github.com/fsvxavier/gopherscope/adapters/fiber` | [`docs/integration.pt-BR.md`](docs/integration.pt-BR.md) |
| fiber v2 | `github.com/fsvxavier/gopherscope/adapters/fiberv2` | [`docs/integration.pt-BR.md`](docs/integration.pt-BR.md) |
| fasthttp | `github.com/fsvxavier/gopherscope/adapters/fasthttp` | [`docs/integration.pt-BR.md`](docs/integration.pt-BR.md) |

Guias: [`docs/integration.pt-BR.md`](docs/integration.pt-BR.md) (montagem em cada framework, prefixo e proxy) e [`docs/security.pt-BR.md`](docs/security.pt-BR.md)
(autorização, limites, máscara de rótulos e o que o relatório não traz).

## Exportação e CLI

| Formato | Rota | Como sai |
|---|---|---|
| JSON | `GET /sessions/{id}/report.json` | sempre |
| CSV | `GET /sessions/{id}/report.csv` | padrão; 18 colunas (DER-02 §5) |
| DOCX | `GET /sessions/{id}/report.docx` | padrão; só biblioteca padrão |
| PDF | `GET /sessions/{id}/report.pdf` | com `gopherscope.WithExporter(pdf.New())` |

Detalhes em [`docs/export.pt-BR.md`](docs/export.pt-BR.md). O CLI `gopherscope analyze` analisa perfis já baixados, em JSON, HTML, CSV, DOCX ou PDF,
com códigos de saída para pipeline (`--fail-on`); veja [`docs/cli.pt-BR.md`](docs/cli.pt-BR.md). A integração com OpenTelemetry está em
[`docs/opentelemetry.pt-BR.md`](docs/opentelemetry.pt-BR.md), e a stack local com os seis dashboards está em [`examples/dashboards`](examples/dashboards/README.pt-BR.md).

## Observabilidade e dashboards

O módulo `integrations/otel` (pacote `otelscope`, que usa só a API do OpenTelemetry) liga cada achado ao trace, nas métricas e nos logs, e grava o valor da evidência como métrica ([`docs/opentelemetry.pt-BR.md`](docs/opentelemetry.pt-BR.md); RFC-0014).

- [`examples/dashboards`](examples/dashboards) é uma stack local (OpenTelemetry Collector, Prometheus, Loki, Tempo e Grafana, em `compose.yaml`) com seis dashboards do Grafana gerados do catálogo de problemas: um de visão geral e um por área (ADR-0026, RFC-0017).
- [`examples/otel-demo`](examples/otel-demo/README.pt-BR.md) executa os 22 códigos com cargas reais e envia a telemetria ao OpenTelemetry, na saída padrão ou por OTLP/HTTP.
- `make live-dashboards` sobe a stack com Docker e confere se os painéis recebem dados. A stack e os dashboards estão documentados em [`examples/dashboards/README.pt-BR.md`](examples/dashboards/README.pt-BR.md).

## Licença

Licença Apache 2.0; ver [`LICENSE`](LICENSE). Caminho do módulo: `github.com/fsvxavier/gopherscope`.

## Idioma da documentação do código

Os comentários godoc, os cabeçalhos de arquivo `.go` e os `README.md` de pacote ficam em
**inglês**. O owner definiu isso em 2026-11-25 (`AGENTS.md` §0, PRJ-08 §7), e a escolha não muda
no meio do projeto. Documentos do acervo, mensagens e interação seguem em pt-BR.

## Resumo do produto

- **O que analisa:** CPU, heap nas quatro visões, `allocs`, `goroutine`, `goroutineleak`, `block`, `mutex`, `threadcreate` e execution trace (PRJ-04 §1).
- **Custo de coleta:** ver [docs/overhead.pt-BR.md](docs/overhead.pt-BR.md). Com 100 mil goroutines vivas, uma sessão de `goroutine` para o mundo por cerca de 1,1 a 1,5 s (medido em 2026-11-29, seção 7.2). A página avisa acima de 100 mil.
- **O que encontra:** 22 problemas em cinco áreas (PRJ-04 §3): CPU (função quente, serialização, regex por requisição, pressão de GC, log, laço sem bloqueio), memória (vazamento, alocação excessiva, leitura inteira em memória, escape para o heap, concatenação em laço), concorrência (goroutine leak, travamento, contenção de mutex, bloqueio em channel, falta de paralelismo, excesso de threads), I/O (chamada externa lenta, pool de conexões, N+1) e runtime (latência de GC e de escalonador).
- **Como aponta:** todo problema traz função, arquivo e linha do código do usuário, não do runtime (ADR-0005), com severidade, confiança e a evidência numérica.
- **Como explica:** traduz os números do pprof em texto humanizado, em pt-BR, en-US ou es-ES: o que acontece, onde, quanto custa, por que importa e o que fazer (RFC-0015).
- **Como decide:** por regras documentadas e reproduzíveis; nenhuma IA no caminho de decisão nem na redação do texto (ADR-0004).
- **O que não é:** não é profiling contínuo, não é tracing distribuído e não corrige código (PRJ-01 §5).

## Stack proposta

- **Go 1.26 ou mais novo** (ADR-0012).
- **Núcleo:** biblioteca padrão, `github.com/google/pprof/profile` e `golang.org/x/exp/trace` (ADR-0003, ADR-0007).
- **HTTP:** um `http.Handler`; adaptadores por framework em módulos Go separados (ADR-0002).
- **Página:** `html/template` e `embed`, autocontida, sem recurso externo (ADR-0009).
- **Exportação:** CSV e DOCX só com a biblioteca padrão; PDF em módulo separado, em Go puro (ADR-0010).

## Regras que valem em todo o código

- Endpoint fechado por padrão: sem função de autorização, tudo responde `403` (ADR-0011).
- Uma sessão de coleta por vez; `block` e `mutex` ligados só na janela e restaurados depois (ADR-0006).
- Todo limiar de detector é configurável e documentado (ADR-0013).
- Todo detector tem um programa-cobaia que prova que ele acha o defeito na linha certa (PRJ-08 §3).
- Todo `go test` roda com `-race -timeout 30s`; cobertura mínima de 98% (PRJ-08 §2).
- Toda interação é em português do Brasil; identificadores e códigos de problema em inglês.

## Documentos de síntese

| Documento | Conteúdo |
|---|---|
| [`PRD.pt-BR.md`](PRD.pt-BR.md) | requisitos de produto: problema, usuários, módulos, jornadas, metas e fases |
| [`Architecture.pt-BR.md`](Architecture.pt-BR.md) | arquitetura da biblioteca |

São sínteses do acervo: cada afirmação aponta a fonte, e a fonte vence se divergirem.

## Por onde começar

1. [`Arch/Projeto/PRJ-04_DOMINIO_CATALOGO_DE_PROBLEMAS.md`](Arch/Projeto/PRJ-04_DOMINIO_CATALOGO_DE_PROBLEMAS.md): o que a ferramenta detecta.
2. [`Arch/ADR/README.md`](Arch/ADR/README.md): as decisões, todas aceitas pelo owner em 2026-11-25.
3. [`Arch/Projeto/PRJ-12_PESQUISA_E_FONTES.md`](Arch/Projeto/PRJ-12_PESQUISA_E_FONTES.md): o que foi verificado na pesquisa e o que ficou sem verificar.
4. [`AGENTS.md`](AGENTS.md): como executar o Plano.
5. [`Arch/Plano/Backend/`](Arch/Plano/Backend/): roadmap, fila de 75 tarefas e um arquivo de execução por tarefa em `Tarefas/`.

Fases: F0 Fundação → F1 Coleta e detectores (v0.1.0) → F2 HTTP e relatório (v0.2.0) → F3 Exportação, trace, CLI e OpenTelemetry (v0.3.0) → F4 Maturidade → F5 Dashboards e v1.0 (v1.0.0, em andamento).

## Onde está cada coisa

| Pasta | Conteúdo |
|---|---|
| [`Arch/Projeto/`](Arch/Projeto/) | o quê e o porquê (`PRJ-NN`) |
| [`Arch/ADR/`](Arch/ADR/) | decisões (`ADR-NNNN`) |
| [`Arch/RFC/`](Arch/RFC/) | desenho implementável de cada subsistema (`RFC-NNNN`) |
| [`Arch/DER/`](Arch/DER/) | modelo de dados do relatório |
| [`Arch/Plano/`](Arch/Plano/) | roadmap, fila e tarefas |
| [`Arch/Runbooks/`](Arch/Runbooks/) | guias de diagnóstico, um por problema |
| [`Arch/Diagramas/`](Arch/Diagramas/) | C4, sequências, estados e ER |
| [`Arch/Concorrentes/`](Arch/Concorrentes/) | dossiês de ferramentas relacionadas |

Regra de autoridade quando dois documentos divergem: `ADR > RFC > DER > Projeto > Plano`.

## Validadores

```bash
python3 Arch/_tools/check_ids.py Arch
python3 Arch/Plano/check_order.py Arch/Plano/Backend
python3 Arch/Plano/check_tarefas.py Arch/Plano/Backend
```

Status das tarefas em [`PLANO_STATUS.md`](PLANO_STATUS.md).
