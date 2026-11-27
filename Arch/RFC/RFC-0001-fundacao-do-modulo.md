# RFC-0001 — Fundação do módulo: layout, API pública, opções e erros

- **Status:** rascunho
- **Data:** 2026-11-22
- **Decisões que implementa:** ADR-0001, ADR-0002, ADR-0012, ADR-0013
- **Origem:** pedido do owner na thread do projeto
- **Referências:** PRJ-05, PRJ-08, PRJ-12

## 1. Problema

Definir a árvore do repositório, a superfície pública mínima e as convenções que todas as tarefas seguem, de modo que cada pacote possa nascer isolado e testável.

## 2. Escopo e fora de escopo

- **Escopo:** módulos Go, pacotes, API de topo, opções funcionais, erros sentinela, convenções de teste e de CI.
- **Fora de escopo:** coleta (RFC-0002), análise (RFC-0003), HTTP (RFC-0009), CLI (RFC-0013).

## 3. Modelo

### 3.1 Árvore

A árvore é a de PRJ-05 §3. Módulos Go do repositório:

| Módulo | Caminho | Dependências externas |
|---|---|---|
| raiz | `github.com/fsvxavier/gopherscope` | `github.com/google/pprof`, `golang.org/x/exp` |
| adaptador | `.../adapters/<gin\|echo\|fiber\|fiberv2\|fasthttp>` | raiz + o framework |
| exportador | `.../exporters/pdf` | raiz + biblioteca de PDF |

O caminho do módulo raiz é proposta; o owner confirma ao criar o repositório (§10).

### 3.2 Regras de dependência

As quatro regras de PRJ-05 §3, verificadas por `internal/archtest` com `go list -deps`.

### 3.3 Pacote padrão

Todo pacote tem `doc.go`, `errors.go` quando declara erro, `options.go` quando tem configuração, e os três tipos de arquivo de teste de PRJ-08 §2.

## 4. Contratos

### 4.1 Ports (assinaturas Go)

```go
package gopherscope

type Scope struct{ /* não exportado */ }

func New(opts ...Option) (*Scope, error)

// Run coleta os perfis da receita, analisa e devolve o relatório.
func (s *Scope) Run(ctx context.Context, recipe collector.Recipe) (*report.Report, error)

// Analyze analisa perfis já coletados (arquivos ou bytes).
func (s *Scope) Analyze(ctx context.Context, in []analysis.Input) (*report.Report, error)

// Handler devolve a interface web (RFC-0009).
func (s *Scope) Handler() http.Handler

type Option func(*config) error

func WithAuthorizer(fn func(*http.Request) error) Option // RFC-0012
func WithInsecureNoAuth() Option                         // RFC-0012
func WithUserPackages(prefixes ...string) Option         // RFC-0003 §5 R2
func WithThresholds(t detector.Thresholds) Option        // ADR-0013
func WithDetectors(d ...detector.Detector) Option        // RFC-0003 §4.1
func WithExporter(e report.Exporter) Option              // RFC-0011
func WithLogger(l *slog.Logger) Option
func WithLimits(l Limits) Option                         // RFC-0012 §5
func WithFlightRecorder(cfg trace.FlightRecorderConfig) Option // RFC-0008

var (
	ErrBusy         = errors.New("gopherscope: session already running")
	ErrUnauthorized = errors.New("gopherscope: unauthorized")
	ErrRateLimited  = errors.New("gopherscope: too many sessions")
	ErrNoProfiles   = errors.New("gopherscope: no profiles to analyze")
)
```

### 4.2 Rotas HTTP

Em RFC-0009 §4.2.

### 4.3 Eventos

Não se aplica.

## 5. Algoritmos e regras

- **R1.** `New` valida a configuração e falha cedo: limiar negativo, prefixo vazio e exportador duplicado são erro.
- **R2.** `New` não inicia goroutine nem altera taxa de amostragem (PRJ-09 §1).
- **R3.** Todo erro devolvido é embrulhado com contexto (`fmt.Errorf("collector: cpu: %w", err)`) e comparável com `errors.Is`.
- **R4.** Toda função que faz coleta ou I/O recebe `context.Context` como primeiro parâmetro.
- **R5.** Log só por `log/slog`, com o logger injetado; a biblioteca nunca escreve em `os.Stdout`.
- **R6.** A diretiva `go` de todo `go.mod` é `1.26` (ADR-0012).

## 6. Estados e erros

Erros sentinela em §4.1. Estados de sessão em RFC-0002 §6.

## 7. Segurança

`New` sem autorizador produz um `Scope` cujo handler recusa tudo (ADR-0011). `Run` e `Analyze` não passam por autorização: quem chama a API Go já está dentro do processo.

## 8. Observabilidade

Um registro `slog` por sessão, no início e no fim (RFC-0012 §8).

## 9. Plano de teste

- **T1.** `New()` sem opções devolve `Scope` válido e handler que responde `403`.
- **T2.** Cada opção inválida devolve erro que identifica a opção.
- **T3.** `New` não cria goroutine: `runtime.NumGoroutine()` igual antes e depois.
- **T4.** Teste de arquitetura: cada regra de §3.2 tem uma fixture que a viola e precisa falhar.
- **T5.** `go vet`, `gofmt -l` e `golangci-lint` limpos; `go mod tidy` sem diferença em todos os módulos.

## 10. Abertos

- ~~Caminho do módulo e licença do repositório~~: resolvido em 2026-11-25 (§10.1).

### 10.1 Revisões registradas

- **2026-11-27 — idioma es-ES (ADR-0025, BE-F2-013).** `WithLang` aceita `pt-BR` (padrão), `en-US` e `es-ES`; outro valor é erro de `New`, como hoje.

- **2026-11-23 — opções novas (ADR-0016).** A API pública de §4.1 ganha `WithObserver(fn func(Event)) Option` e `WithExemplarLabels(keys ...string) Option`, e os tipos `Event`, `EventKind` e `StepInfo`. As assinaturas estão em RFC-0014 §4.1. A árvore de §3 ganha o módulo satélite `integrations/otel` (ADR-0017 §5). Motivo: pedido do owner de integração com OpenTelemetry.
- **2026-11-23 — API pública completada ao escrever os arquivos de `Tarefas/`.** A API de §4.1 ganha: `func (s *Scope) HandlerAt(basePath string) http.Handler` (os adaptadores passam o prefixo de montagem; RFC-0009 §5 R3); `func (s *Scope) Close() error` (para o gravador de voo e o disparo automático); e as opções `WithService(name string)`, `WithLang(lang string)`, `WithTrustProxy()`, `WithMaskedLabels(keys ...string)`, `WithStore(st httpapi.Store)`, `WithMaxProfileBytes(n int64)`, `WithSuppression(code, functionPrefix, reason string)` e `WithTrigger(t Trigger)`. Cada uma nasce na tarefa que a usa (BE-F1-015, BE-F2-003, BE-F2-006, BE-F2-008, BE-F3-006, BE-F4-002, BE-F4-003). Motivo: §4.1 listava só as opções conhecidas na primeira redação, e as regras de RFC-0009, RFC-0012 e RFC-0003 pedem as demais.
- **2026-11-23 — quinta regra de dependência (ADR-0018).** §3.2 passa a valer para as cinco regras de PRJ-05 §3: a quinta proíbe as bibliotecas decimais listadas no ADR-0018 e restringe `github.com/cockroachdb/apd/v3` a `pkg/decimal`. O teste de arquitetura a confere com `go list -deps -test` em todo módulo e pela leitura dos `go.mod`. Motivo: determinação do owner.
- **2026-11-23 — sexta regra de dependência (ADR-0017 §11).** §3.2 passa a valer para as seis regras de PRJ-05 §3: a sexta restringe driver, cliente e SDK de infraestrutura a wrappers em `pkg/`. O teste de arquitetura reprova, fora de `pkg/`, a importação de `database/sql` e dos prefixos de fornecedor da sua lista, e o uso de `http.Client` de saída fora de `cmd/gopherscope/pkg/httpclient`. Motivo: determinação do owner.
- **2026-11-25 — `WithLang` antecipada.** `WithLang(lang string)` nasce em BE-F1-015 (não em BE-F2-008): `Run` e `Analyze` já devolvem o texto humanizado no idioma pedido, porque o catálogo existe desde BE-F0-009 (RFC-0015 §10.1). Idioma fora de `pt-BR` e `en-US` é opção inválida (R1).
- **2026-11-25 — caminho do módulo confirmado.** O owner confirmou `github.com/fsvxavier/gopherscope` como caminho do módulo raiz (§3.1, §10) e a licença Apache 2.0 já presente no repositório. Motivo: lacunas registradas em BE-F0-001.
- **2026-11-26 — diretiva `go 1.26.0`.** O owner aprovou `go 1.26.0` (não `go 1.26`) no `go.mod` do raiz e de todo módulo satélite e de exemplo. As versões atuais de `github.com/google/pprof` e dos frameworks declaram `go 1.26.0`, e com `go 1.26` o `go mod tidy` reescreve a diretiva. O mínimo continua 1.26 (ADR-0012). `tools/checktree.sh` passa a esperar `go 1.26.0` e a ignorar pacotes de apoio em `tools/`, `internal/` e `pkg/`.
- **2026-11-27 — BE-F1-015: API de topo, lacunas e decisões.** (a) `WithService(name string) Option` entra na API: nome do serviço no `Session.Service` e no `Meta`; sem padrão e sem checagem. (b) `Scope` e `Handler` ficam como stub: `Handler()` devolve 403 em toda rota até a F2, para que nenhum endpoint fique aberto por padrão (RFC-0012); o `httpapi` ainda é só o `doc.go`. (c) Uptime: `Meta.Uptime` e `Session.UptimeNS` usam `startedAt`, o instante de inicialização do pacote raiz, e não o início do processo; a diferença é o tempo entre o início do processo e o carregamento do pacote, e o aquecimento (RFC-0003 §5 R11, 60 s) absorve essa diferença. (d) `Session.ID` segue DER-01 §1 item 6: 128 bits aleatórios em hexadecimal. (e) `WithAuthorizer`, `WithLimits`, `WithFlightRecorder`, `WithObserver` e `WithExemplarLabels` não entram nesta tarefa: o RFC-0012 e a F2 os trazem. Motivo: BE-F1-015 fecha o MS-01 sem HTTP. Código: `options.go`, `gopherscope.go`.
- **2026-11-27 — BE-F2-003: furo herdado de BE-F1-015 e opções de segurança.** (a) `WithInsecureNoAuth() Option` não foi declarada na BE-F1-015, embora o roteiro dissesse que foi; nasce na BE-F2-003. Com ela, `New` registra `gopherscope.insecure` em Warn depois de aplicar todas as opções, e a opção não pode ser combinada com `WithAuthorizer`. (b) Entram também `WithAuthorizer(Authorizer) Option`, com `type Authorizer func(r *http.Request) error` (RFC-0012 §4.1), `WithLimits(Limits) Option` (zero preenche o padrão do campo; negativo é erro), `WithStore(httpapi.Store) Option`, `WithMaxProfileBytes(int64) Option` e `WithMaskedLabels(...string) Option`, além de `WithActor`, `ActorFrom` e `DefaultLimits`. (c) `WithTrustProxy` não entra: é de BE-F2-006. Motivo: o endpoint nasce fechado (ADR-0011) e as opções que o fecham precisam existir antes da página. Código: `options.go`.

- **2026-11-27 — BE-F2-006: `WithTrustProxy` entra na API pública.** `func WithTrustProxy() Option` liga a leitura de `X-Forwarded-Prefix` pelo `httpapi` (RFC-0009 §5 R3), sem a qual o cabeçalho é ignorado. Sem ele o padrão continua fechado: um cliente não pode forjar o prefixo dos links. `HandlerAt(basePath)` passa a servir sob o prefixo, com o prefixo retirado antes do roteamento (RFC-0009 §10.1). Código: `options.go`, `gopherscope.go`, `httpapi/basepath.go`. Motivo: a BE-F2-003 adiou a opção para esta tarefa, e a BE-F2-006 precisa dela para o cenário de proxy.
