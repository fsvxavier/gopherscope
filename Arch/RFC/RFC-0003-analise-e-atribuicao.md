# RFC-0003 — Análise: `ProfileView`, atribuição ao quadro do usuário e contrato de detector

- **Status:** rascunho
- **Data:** 2026-11-22
- **Decisões que implementa:** ADR-0003, ADR-0004, ADR-0005, ADR-0013
- **Origem:** pedido do owner na thread do projeto
- **Referências:** PRJ-04, PRJ-10, PRJ-11, PRJ-12, DER-02

## 1. Problema

Transformar o perfil bruto numa estrutura que os detectores consultam sem conhecer o formato pprof, e definir como um problema ganha função, arquivo e linha do código do usuário.

## 2. Escopo e fora de escopo

- **Escopo:** leitura do perfil, simbolização, classificação de quadros, agregações (`flat`, `cum`), diferença entre retratos, interface `Detector`, fusão e ordenação de problemas.
- **Fora de escopo:** as regras de cada área (RFC-0004 a RFC-0008); a apresentação (RFC-0010).

## 3. Modelo

| Tipo | Papel |
|---|---|
| `Input` | um `collector.Raw` ou um arquivo de perfil, com o tipo declarado ou inferido de `SampleType` |
| `ProfileView` | perfil normalizado de um tipo: lista de `StackSample`, índice por função e por linha, total e unidade de cada valor |
| `StackSample` | pilha (folha primeiro), valores, rótulos e o índice do quadro do usuário |
| `Frame` | função, arquivo, linha, `Origin` (`user`, `dependency`, `stdlib`, `runtime`) e se veio de inlining (DER-02 §4) |
| `Bundle` | todos os `ProfileView` de uma sessão, mais metadados (versão do Go, módulo principal, `GOMAXPROCS`, janela) |

Valores de um `ProfileView` por tipo:

| Tipo | Valores (`SampleType`) |
|---|---|
| `cpu` | `samples/count`, `cpu/nanoseconds` |
| `heap`, `allocs` | `alloc_objects/count`, `alloc_space/bytes`, `inuse_objects/count`, `inuse_space/bytes` |
| `goroutine`, `goroutineleak`, `threadcreate` | `goroutine/count`, `goroutineleak/count`, `threadcreate/count` |
| `block`, `mutex` | `contentions/count`, `delay/nanoseconds` |

A tabela foi conferida executando um programa de sondagem no Go 1.27.4 (PRJ-12 §2 V15). Mesmo assim, o código localiza o valor pelo nome lido do perfil e falha com erro claro se o nome não existir.

`flat` de uma função é a soma dos valores das amostras em que ela é a folha; `cum`, das amostras em que ela aparece em qualquer posição, contada uma vez por amostra (recursão não duplica).

## 4. Contratos

### 4.1 Ports (assinaturas Go)

```go
package analysis

func Load(in []Input, meta Meta, opts Options) (*Bundle, error)

func (b *Bundle) View(kind collector.Kind) (*ProfileView, bool)
func (b *Bundle) Delta(kind collector.Kind) (*ProfileView, bool) // segundo retrato menos o primeiro

func (v *ProfileView) Total(value string) int64
func (v *ProfileView) TopFlat(value string, n int) []FuncStat
func (v *ProfileView) TopCum(value string, n int) []FuncStat
func (v *ProfileView) Match(m Matcher) []StackSample // amostras cuja pilha contém a função
func (v *ProfileView) ByUserFrame(value string, samples []StackSample) []SiteStat

package detector

type Detector interface {
	Code() string               // código de PRJ-04 §3, ex.: "cpu.hot_path"
	Needs() []collector.Kind    // perfis necessários
	Detect(ctx context.Context, b *analysis.Bundle, t Thresholds) ([]report.Finding, error)
}

func Register(d Detector)
func Default() []Detector
```

### 4.2 Rotas HTTP

Não se aplica.

### 4.3 Eventos

Não se aplica.

## 5. Algoritmos e regras

- **R1 — Leitura.** `profile.ParseData` para cada `Input`. Perfil que não passa em `CheckValid` é erro do passo, não da sessão.
- **R2 — Origem do quadro.** Para cada função, pelo caminho de importação extraído do nome:
  1. `runtime` se o pacote é `runtime` ou começa por `runtime/` ou `internal/runtime/`;
  2. `user` se começa pelo caminho do módulo principal (`debug.ReadBuildInfo().Main.Path`) ou por um prefixo de `WithUserPackages`;
  3. `stdlib` se o primeiro elemento do caminho não tem ponto (`encoding/json`, `net/http`, `internal/poll`);
  4. `dependency` no restante.
  A regra 3 é heurística; pacote `main` sem módulo é tratado como `user`.
- **R3 — Quadro do usuário.** Em cada amostra, da folha para a raiz, o primeiro quadro `user`. Se não houver, o primeiro que não é `runtime`, com `attribution: nearest` (ADR-0005).
- **R4 — Inlining.** Um `Location` do pprof pode ter várias `Line`: cada uma vira um `Frame`, com a função inlinada mais perto da folha. A linha reportada é a da `Line`, não a de início da função.
- **R5 — Caminho de arquivo.** O arquivo é mostrado relativo ao módulo quando o prefixo é reconhecível; caminho absoluto da máquina de build é cortado até o caminho do módulo (PRJ-07 §3).
- **R6 — Símbolos versionados.** Cada detector declara as funções que procura num catálogo `symbols`, com variantes por versão do Go. O casamento é por nome exato ou por prefixo de pacote, nunca por expressão regular solta. Os catálogos são testados contra perfis gravados de cada versão suportada (PRJ-08 §3). Motivo: PRJ-12 §2 V9.
- **R7 — Autoexclusão.** Amostras cujo quadro do usuário pertence ao próprio GopherScope, ou que carregam o rótulo de pprof `gopherscope=1`, saem da análise. A sessão roda dentro de `pprof.Do` com esse rótulo.
- **R8 — Diferença.** `Delta` devolve `b − a` por pilha. Valor negativo é mantido (indica redução) e os detectores de crescimento consideram só os positivos.
- **R9 — Fusão e ordem.** Problemas com o mesmo código e o mesmo local são fundidos, somando evidências e mantendo a maior severidade e a maior confiança. A lista final é ordenada por severidade, depois por confiança, depois pelo valor da evidência. Problema silenciado por configuração (PRJ-03/FR-028) sai da lista principal e entra em `Report.Suppressed`.
- **R10 — Determinismo.** Nenhuma iteração sobre `map` influencia a ordem de saída; empates são resolvidos por código e por local (ADR-0004).
- **R11 — Aquecimento.** Se o processo tem menos tempo de vida que o limiar `warmup` (padrão 60 s), o `Bundle` marca `Warmup: true` e os detectores de regime rebaixam a confiança (PRJ-04 §6 regra 4).

## 6. Estados e erros

Erros tipados: `ErrUnknownKind` (tipo não reconhecido), `ErrNoSymbols` (perfil sem nomes de função; o relatório avisa e não atribui linha).

## 7. Segurança

Rótulos de pprof passam pela máscara de RFC-0012 §5 R5 antes de entrar no `Bundle`.

## 8. Observabilidade

Por perfil: número de amostras, de pilhas distintas e fração de amostras sem quadro do usuário. Fração alta é sinal de configuração de prefixo errada e aparece no relatório.

## 9. Plano de teste

- **T1.** R2 em tabela: `runtime.mallocgc`, `internal/runtime/maps.x`, `encoding/json.Marshal`, `github.com/x/y.F`, `<módulo>/pkg.F`, `main.main`.
- **T2.** R3: pilha só de runtime; pilha com dependência entre runtime e usuário; pilha sem usuário.
- **T3.** R4: perfil gravado com função inlinada aponta a linha certa.
- **T4.** `flat` e `cum` conferem com a saída de `go tool pprof -top` no mesmo arquivo gravado (comparação feita na geração da fixture, não no CI).
- **T5.** `cum` não duplica em recursão.
- **T6.** R8: delta de dois retratos sintéticos; valor negativo preservado.
- **T7.** R10: cem execuções produzem o mesmo JSON, byte a byte.
- **T8.** R7: a própria sessão não aparece nos resultados.

## 10. Abertos

Nenhum.

### 10.1 Revisões registradas

- **2026-11-23 — rótulos de correlação (ADR-0016).** A análise passa a ler, das amostras de `cpu`, `goroutine` e `goroutineleak`, os rótulos de pprof cujas chaves estão em `WithExemplarLabels` (padrão `trace_id` e `span_id`) e a preencher `Finding.exemplars`. Regras em RFC-0014 §5 R10 a R13; campo em DER-02 §3. Nada muda para amostra sem rótulo. Motivo: correlação entre problema e trace.
- **2026-11-23 — onde vive o tipo `Kind`.** O tipo `Kind` e as suas constantes são declarados no pacote `report` (`report.Kind`, arquivo `report/kind.go`), e `collector.Kind` é um alias (`type Kind = report.Kind`). As assinaturas deste RFC que usam `collector.Kind` continuam válidas, e `analysis` e `detector` usam `report.Kind`. Motivo: `Detector.Needs()` e `Bundle.View` precisam do tipo, e `detector/**` não pode importar `collector` (PRJ-05 §3 regra 3; ADR-0017 §9); além disso, `analysis` é criado na F0, antes de `collector`. Achado ao escrever os arquivos de `Tarefas/`. `analysis.Input` carrega `Kind report.Kind`, `Name string`, `Data []byte`, `Text []byte`, `TakenAt time.Time`, `Duration time.Duration` e `Skipped string`; quem converte `collector.Raw` em `Input` é o chamador (`gopherscope.Run`).
- **2026-11-23 — nome dos limiares.** Todo limiar é declarado com o nome `<área>.<nome>`, em que `<nome>` é o da tabela do RFC que o define e `<área>` é a área do código de problema (`cpu`, `mem`, `conc`, `io`, `rt`) ou, para limite que não é de detector, o pacote que o usa (`analysis`, `html`, `report`, `trace`). Exemplos: `cpu.hot_flat_share`, `rt.sched_p99`, `html.max_html_bytes`, `analysis.max_exemplars`. É esse o nome aceito por `WithThresholds`, pelo arquivo de `--thresholds` do CLI e mostrado no apêndice da página. Motivo: as tabelas dos RFCs usam nomes curtos, que colidem entre áreas.
- **2026-11-26 — `FuncStat` de TopFlat e TopCum (BE-F0-004).** O tipo de linha das tabelas de topo fica em `report.FuncStat` (`report/report.go`, criado na BE-F0-003), e não em `analysis` como lista §4.1. A forma também difere do que §4.1 e a tarefa BE-F0-004 sugeriam: `report.FuncStat` tem `Function` e um único `Value`, e não `Flat` e `Cum`. Por isso `TopFlat` devolve o valor próprio e `TopCum` o acumulado, cada um em `Value`, e o chamador escolhe o tipo de valor pelo nome (`value string`). Motivo: `report.FuncStat` já é o tipo do relatório (`Report.Profiles[].TopFlat`), e `analysis` não pode declarar um segundo tipo igual. Achado ao implementar `analysis`.
- **2026-11-26 — valor de nome desconhecido (BE-F0-004).** Esta entrada substitui a versão do mesmo dia, que deixava a decisão em aberto. É revisão do mesmo dia, ainda não mergeada. §3 exige erro claro quando o nome do valor não existe, e §4.1 não tinha canal de erro. Assinaturas vigentes: `func (v *ProfileView) Total(value string) (int64, error)`, `TopFlat(value string, n int) ([]report.FuncStat, error)` e `TopCum(value string, n int) ([]report.FuncStat, error)`. Os demais parâmetros ficam como estão. Nome desconhecido devolve erro que satisfaz `errors.Is(err, ErrUnknownValue)` (sentinela exportado em `analysis/stats.go`) e cita o nome pedido e os valores disponíveis. Motivo: detectores e BE-F0-005 consomem a leitura por nome; um nome errado não pode virar total zero em silêncio. O corpo de §4.1 não é editado nesta revisão; esta entrada é a assinatura vigente até a atualização do corpo.
- **2026-11-26 — razão atribuída ao quadro do usuário (BE-F0-005).** §8 fala em "fração de amostras" sem quadro do usuário, e a tarefa BE-F0-005 fixa `UserAttributedRatio(value string)`. Como a assinatura recebe o nome de um valor, a razão é ponderada pelo valor: a soma do valor pedido nas amostras com quadro do usuário sobre o total desse valor, de 0 a 1. O sentido é o do nome (fração atribuída ao usuário), e não a fração sem quadro do usuário que §8 cita. `ByUserFrame(value string, samples)` e `UserAttributedRatio` devolvem erro que satisfaz `errors.Is(err, ErrUnknownValue)` para nome desconhecido; total zero devolve 0. Motivo: a assinatura da tarefa exige valor, e contar amostras exigiria mudar a assinatura. Decisão pendente do owner: contagem ou valor, e sentido (atribuída ou sem quadro). Revisão do mesmo dia, ainda não mergeada.
- **2026-11-26 — pacote de teste externo (BE-F0-005, achado M1).** `originOf` tira o sufixo `_test` do último elemento do caminho do pacote antes de aplicar R2. Assim `<módulo>_test` tem a origem de `<módulo>` (`user` quando é o módulo principal) e `encoding/json_test` tem a de `encoding/json` (`stdlib`). Motivo: um exemplo ou detector que põe a função plantada em `package <nome>_test` não pode cair em `dependency` e fazer o sítio recuar para `nearest`. Limite: um pacote de dependência cujo nome termina em `_test` recebe a origem do nome sem o sufixo, o que só muda o resultado se esse nome casar com o módulo principal ou com `WithUserPackages`.
- **2026-11-26 — caminho relativo sem diretório de build (BE-F0-005, achado M2).** R5 passa a achar o diretório do módulo pelo pacote da função: é a ocorrência de `/<último elemento do módulo>/` cujo resto tem, como diretório, o pacote relativo ao módulo (`example.com/app/app` em `/src/app/app/x.go` dá `app/x.go`; `example.com/app/pkg` em `/home/app/build/app/pkg/a.go` dá `pkg/a.go`, e não `build/app/pkg/a.go`). Sem ocorrência que case (pacote `main`, ou pacote fora do módulo), vale a última ocorrência, que não deixa nada acima do diretório do módulo. Motivo: a primeira ocorrência vazava o diretório de build, contra PRJ-07 §3; só o pacote concilia isso com o subdiretório de mesmo nome. Atalho registrado no godoc de `relPath`: sem diretório conhecido, um subdiretório com o nome do módulo perde o nome. Quando melhorar: informação de build (`debug.BuildInfo` ou `-trimpath`).
- **2026-11-26 — sentido e limite de `UserAttributedRatio` (BE-F0-005, achados M3 e B1).** Mantém-se a razão ponderada pelo valor, que é a fração do valor atribuída a quadro do usuário, e o alerta de prefixo errado passa a ler a razão baixa. Com a leitura de §8 registrada aqui: "fração do valor atribuída a quadro do usuário; baixa indica prefixo errado" (o corpo de §8 fica como está até a revisão do corpo). Com valor negativo (R8) a razão pode sair de [0,1]; o resultado é limitado a esse intervalo. Motivo: `user_attributed_ratio` de DER-02 tem esse sentido, e a nota de 2026-11-26 registrada no DER-02 aponta para esta entrada.

- **2026-11-26 — decisões do `Bundle` e do delta (BE-F0-006, achados M1, B1 e B2).** (1) Com mais de dois retratos do mesmo `Kind`, o par do delta é o retrato mais antigo e o mais novo por `TakenAt` (R8 fala em dois; os demais são descartados da leitura). (2) Falha ao calcular o delta (por exemplo, tipos de valor incompatíveis) vira aviso em `Warnings` e `Bundle.Delta` devolve `false` para o `Kind`; a view de `View` continua valendo. (3) `Load` só devolve erro quando nenhum perfil é legível; perfis inválidos viram aviso. (4) `ProfileView.IsDelta()` devolve `true` só na view produzida por `Bundle.Delta`, e `false` na de `Bundle.View`; é a marca que `ProfileSummary.is_delta` (DER-02 §4) e BE-F1-008 e BE-F2-005 consomem. (5) Uptime desconhecido (zero em `Meta.Uptime`) conta como aquecimento: `Warmup` fica `true`, o lado seguro, que rebaixa a confiança (PRJ-04 §6 regra 4). Documentado no godoc de `Meta`. Motivo: o código já fazia isso e os testes do Plano dependem da mesma marca; o registro impede que cada tarefa futura escolha de outro jeito.
- **2026-11-26 — contrato do detector e da versão do Go (BE-F0-007).** Cinco pontos do pacote `detector` que §4.1 e §5 não fixam:
  1. **Versão do Go por maior.menor, com limites inclusivos.** `SymbolEntry.Since` e `Until` são versões `go<maior>.<menor>` e são comparados só por maior e menor: `go1.26.3` pertence à linha `go1.26`, e `Until: "go1.26"` vale para essa linha inteira. Versão que não tem essa forma (`devel go1.28`, `go1.26rc1`) não casa com entrada que tem limite; entrada sem limite vale sempre. `Catalog.Matcher` escolhe as entradas na chamada, e não por amostra. Motivo: R6 pede a versão, e a patch não muda o nome de símbolo que o detector procura.
  2. **Domínio do limiar.** Todo limiar é declarado com um `Domain{Min, Max}` inclusivo (`math.Inf(1)` quando não há máximo), além do padrão e da unidade. `Validate` rejeita valor fora do domínio com `ErrThreshold`, citando nome, valor e domínio; NaN fica fora. `DeclareThreshold` dá pânico com padrão fora do domínio. Razão (`ratio`) tem [0, 1]; contagem tem [0, +∞). Motivo: ADR-0013 §1 pede validação na configuração, e um valor negativo passa a ser rejeitado pelo domínio do próprio limiar, e não por uma regra geral.
  3. **Ordem de `Run` por `Code`.** `Run` ordena uma cópia dos detectores por `Code()`, qualquer que seja a ordem de entrada, e a saída passa por `Merge` (R9). Motivo: R10, e a ordem não depende de quem chama.
  4. **Erro de `Detect` vira `not_evaluated`.** Um detector que devolve erro não derruba a sessão: entra em `notEvaluated` com o motivo `error: <mensagem>`, e os outros detectores continuam. Pânico segue o mesmo caminho com o motivo `panic: <valor>` (R7 de RFC-0012). Motivo: a sessão não para por um detector.
  5. **Cancelamento.** `Run` confere `ctx.Err()` antes de cada detector. Quando o contexto está cancelado, nenhum detector restante é chamado: cada um entra em `notEvaluated` com o motivo `canceled: <erro>`, e `Run` devolve o que já foi feito e o erro `detector: run stopped: %w`, que satisfaz `errors.Is(err, context.Canceled)`. Motivo: cancelar a sessão deve parar a análise sem perder o resultado parcial.
- **2026-11-26 — achados da revisão do PR #10 (BE-F0-007, achados M1, B1 a B5).** (M1) `Declared()` lista todo limiar declarado, ordenado por nome, com padrão, unidade e domínio (`ThresholdInfo`), e `Thresholds.Values()` devolve o valor em uso de cada um, que é o mapa de `Report.thresholds`. Motivo: o relatório e o apêndice precisam da régua completa sem duplicar a tabela dos RFCs (ADR-0013 §4). (B1) `DeclareThreshold` dá pânico quando o nome não tem a forma `<área>.<nome>`: um ponto só, sem vazio, com minúsculas, dígitos e `_`; a área não é conferida contra a lista, porque RFC-0003 §10.1 de 2026-11-23 aceita áreas novas. Motivo: evitar colisão entre áreas. (B2) `Code()` e `Needs()` ficam sob a proteção de pânico, e `Run` com `Bundle` nulo devolve erro sem pânico. Motivo: RFC-0012 §5 R7. (B3) Erro de `Detect` que satisfaz `context.Canceled` ou `context.DeadlineExceeded` vira motivo `canceled: ...`, `Run` para e devolve o erro envolvido, mesmo no último detector. (B4) Perfil pulado na coleta (`Bundle.Skipped()`) entra no motivo de `not_evaluated`: `profile <tipo> not collected: <motivo do pulo>`. (B5) `Register`, `DeclareThreshold` e `DeclareSymbols` só devem ser chamados em `init`; os registros não têm trava, e o atalho fica documentado no godoc, com o gatilho de melhoria (registro em tempo de execução). Mensagens de erro do pacote passam a inglês, inclusive `ErrThreshold`. Motivo: achados da revisão do PR #10 (`docs/pr-review/gopherscope/10/`).
- **2026-11-26 — intervalo do delta (BE-F1-008).** `Bundle` passa a expor `DeltaSpan(kind report.Kind) (time.Duration, bool)`: a diferença dos `TakenAt` dos dois retratos que `Delta` subtrai, e `false` quando `Delta` devolve `false` para o `Kind`. O detector `mem.leak` precisa dele para projetar a taxa por hora (RFC-0005 §5 R1), e a janela da CPU não serve para isso. Motivo: a análise guarda os `TakenAt` só para escolher o par e nunca os expunha; sem o acessor a regra não tem o intervalo real. Assinatura nova, nenhuma alterada.
- **2026-11-26 — `relPath` pelo caminho do pacote, sem depender do nome do diretório do checkout (correção de produto, fora da fila; achado de BE-F1-005 e BE-F1-010).** R5 passa a achar a raiz do módulo pelo caminho de importação do pacote da função, e não mais pelo nome do diretório do checkout. Para pacote sob o módulo principal `M`, o arquivo deve terminar em `/<diretório do pacote>/<base>`, e o caminho mostrado é `<diretório do pacote>/<base>` (ou só `<base>` na raiz do módulo); se o arquivo não termina assim, a regra não se aplica. O pacote de teste externo `<pkg>_test` usa o diretório de `<pkg>`. O pacote `main` não tem caminho de importação no perfil: `Options.MainPackage` o recebe de `MainPackageFromBuildInfo`, que lê `debug.ReadBuildInfo().Path`. Sem `MainPackage`, vale a regra de 2026-11-26 anterior (última ocorrência do diretório do módulo). Sem caminho de módulo derivável (stdlib, dependência), vale a regra de GOROOT e de módulo de dependência; no pior caso, o nome-base do arquivo. Nenhum caminho absoluto sai do pacote, inclusive o de Windows (`E:/...`, `E:\...`). Caminho relativo (perfil gravado com `-trimpath`) continua relativo ao módulo. Motivo: a regra anterior só achava a raiz quando o diretório do checkout tinha o nome do último elemento do módulo; sem isso, `Location.File` saía absoluto ou com prefixo errado, o que vaza o diretório da máquina (PRJ-07 §3) e quebra a atribuição de linha que o usuário lê. Atalho: pacote `main` sem `MainPackage` (um binário de `go run arquivo.go` tem `command-line-arguments`, verificado com `go run` em 2026-11-26) e pacote fora do módulo seguem na última ocorrência do diretório do módulo. Quando melhorar: todo build informar o caminho do pacote `main`, ou um build feito com `-trimpath`. A regra `/src/` de GOROOT só vale para pacote fora do módulo principal e que não seja `main` (achado M1 do PR #16): para `main` sem `MainPackage` e para arquivo de pacote do módulo que não termina no diretório do pacote, o resultado é o nome-base, para que um checkout em GOPATH/src não vaze o seu diretório.


- **2026-11-26 — `analysis/analysistest`, pacote de apoio a testes (revisão do PR #13, achado B5).** Pacote exportado sob `analysis/`, com `Frame`, `Sample`, `CPU` e `Profile`, que codificam amostras sintéticas em bytes pprof para `analysis.Load`. Motivo: o archtest r4 (ADR-0003, ADR-0007) só deixa `github.com/google/pprof/profile` dentro de `analysis`, e os testes de `detector/**` precisam montar perfis. Está fora de ADR-0017 como apoio de teste (não é etapa do pipeline). A cobertura do pacote é 94,7%: o ramo de `panic` de `Profile` só dispara se o `Write` do pprof falhar, o que não acontece com os valores de teste; fica justificado aqui e a exigência de 98% (BE-F1-015) vale para o módulo raiz.
- **2026-11-27 — BE-F1-015: autoexclusão (R7) e fusão io × conc (R9).** (a) `Options.Exclude` (`analysis/origin.go`) e `SelfMatcher(module, exempt...)` (`analysis/self.go`) tiram da análise as amostras da sessão, nos perfis e no dump de goroutines. Uma amostra sai se carrega o rótulo pprof `gopherscope=1` (`SelfLabel`) ou se tem um quadro de função do módulo (`github.com/fsvxavier/gopherscope.` ou `.../gopherscope/`), salvo pacotes isentos (`.../internal/testprog`, os programas-cobaia, que são o assunto da análise). (b) Prova do rótulo em `runtime/pprof` do Go 1.27.4: o rótulo chega ao proto de goroutine (1 de 1 amostra) e ao proto de CPU (6 de 6); no heap ele não chega (0 de 21). Por isso o filtro por quadro é necessário para heap e allocs. Verificação no Go 1.26.5 não feita: a toolchain não está instalada, e a conferência fica aberta. (c) Prova negativa: removendo `pprof.Do`, `TestSelfExcluded` continua verde, porque o filtro por quadro já retira os quadros da sessão; o rótulo é defesa em profundidade, não a única barreira. (d) Fusão io × conc (achado B1 do PR #29): quando um `io.*` e `conc.goroutine_leak` saem no mesmo `Location`, o `conc.goroutine_leak` daquele local sai do resultado (`fusion.go`, depois de `detector.Run` e de `Merge`, antes de `Localize`). `detector/conc` e `detector/ioint` não mudaram. Motivo: causa mais específica, sem duplicar o problema.
- **2026-11-27 — BE-F1-015, revisão do PR #32: prova negativa da autoexclusão (R7).** `TestSelfExcluded` não discrimina: continua verde sem `pprof.Do`, sem o filtro por quadro e até sem `Options.Exclude`, porque a janela de CPU da sessão quase não amostra a própria sessão. `TestSelfExcludedDiscriminates` (`integration_test.go`) fecha a lacuna: colhe heap e goroutine dentro do rótulo, confirma que os retratos carregados sem exclusão têm quadro da sessão (controle positivo) e que, com `SelfMatcher`, não sobra nenhum e a goroutine do cobaia `busyloop` permanece (isenção de `internal/testprog`). Remover o laço de quadros de `SelfMatcher` ou a isenção faz o teste falhar. O rótulo `gopherscope=1` continua sem prova negativa própria: sozinho ele só cobre CPU e goroutine, e o filtro por quadro já cobre os mesmos quadros.
- **2026-11-27 — BE-F1-018 (exemplo `problem-io-n-plus-one`): `pkg/sqltest` entra na isenção de `internal/testprog`.** Com a autoexclusão de R7 como estava, a amostra cuja pilha passa por `github.com/fsvxavier/gopherscope/pkg/sqltest.spin` era descartada como se fosse da sessão, porque `pkg/sqltest` é do módulo do GopherScope e a isenção cobria só `internal/testprog`. A cobaia `nplus` não sofria isso porque a pilha dela também tem quadro de `internal/testprog`; o exemplo, que usa o driver direto, perdia quase toda a CPU da consulta. Medido pela sonda `mprobe` (scratchpad), com 2 s de consultas de 1 ms: antes da exclusão 199 amostras e 13 pilhas com quadro de `pkg/sqltest`; depois, 15 amostras e nenhuma pilha com `pkg/sqltest`. Correção: `analysis.SelfExempt(module)` devolve `internal/testprog` e `pkg/sqltest`, e a raiz passa essa lista a `SelfMatcher` (`gopherscope.go`). Teste: `TestSelfExemptKeepsSqltest` em `analysis/self_test.go`, com a pilha `main.listOrders` → `database/sql.(*DB).QueryContext` → `pkg/sqltest.spin`, que antes era excluída e agora não é. `TestSelfExcludedDiscriminates` continua verde, porque usa a própria lista de isenção (só `internal/testprog`) e prova a exclusão da sessão, que não mudou.
- **2026-11-28 — ordem dos retratos sem `TakenAt` (BE-F3-008, decisão do orquestrador).** Quando `Input.TakenAt` é zero, `Load` ordena os retratos de um `Kind` pelo `TimeNanos` do próprio perfil (`ProfileView` guarda o instante; perfil sem `TimeNanos` mantém o zero e a ordem de entrada). Um `TakenAt` explícito prevalece. Motivo: o CLI `gopherscope analyze` lê arquivos e não tem o instante da captura; sem isso o par de heaps sai na ordem dos argumentos e `mem.leak` inverte o sinal do crescimento (§3, T2 de RFC-0013). Assinatura nova: nenhuma. Teste: `analysis/takenat_test.go`.

- **2026-11-29 — BE-F4-002: silenciamento e detector do usuário (decisão do orquestrador, opção A).** (a) Tipo de `Report.Suppressed`: continua `[]Finding`, como DER-02 §1 manda; o tipo `Suppressed{Finding, Reason, Rule}` da tarefa não foi criado. A justificativa e a regra vão nos campos opcionais `Finding.SuppressReason` (`suppress_reason`) e `Finding.SuppressRule` (`suppress_rule`), só nos itens de `suppressed`; `suppressed` não ganhou `omitempty`, porque DER-02 §1 lista a chave sempre. Motivo: DER-02 vence o Plano (ADR > RFC > DER > Projeto > Plano), e nenhum consumidor muda de tipo. (b) Lacuna do texto: o detector do usuário traz `title`, `why` e `fix` no próprio `Finding`, e o `runbook` fica vazio, porque o código não está no catálogo; `WithDetectors` recusa código do catálogo que não seja o detector nativo, e um achado sem `title`, `location.function` ou `evidence` é descartado com o aviso `custom_finding_discarded` (PRJ-04 §6). (c) Lacuna do prefixo: `functionPrefix` casa com o início do nome completo da função de `Finding.Location.Function` (por exemplo `github.com/acme/app/cache.`); prefixo vazio vale para toda função do código; sem curinga e sem expressão regular. (d) Regra do silenciamento: a primeira regra que casa vale, e `Rule` diz a posição e o código. Código vazio é erro de `New`. (e) Pânico em detector do usuário: segue BE-F2-003, a regra vai para `notEvaluated` com o pânico e a sessão continua; a tarefa dizia "sessão failed", e essa diferença fica registrada. (f) Mistura com os nativos (decisão do owner, 2026-11-29, substitui o "em aberto"): `WithDetectors` continua a substituir o catálogo padrão (RFC-0001 §4.1), e a forma de somar é `WithDetectors(append(detector.Default(), meu)...)`; `detector.Run` ordena nativos e do usuário juntos por código (R10). `WithDetectors` aceita os nativos de `detector.Default()` (mesmo tipo e mesmo código), recusa código repetido na lista e recusa detector do usuário que reutiliza código nativo (o catálogo não tem texto nem guia para outro autor). Acerta também (b): a recusa vale só para quem não é o nativo. (g) Lugar do silenciamento: `ApplySuppressions` roda em `Scope.analyze` (`gopherscope.go`), depois de `detector.Merge` e da fusão de `fuse`, e não dentro de `detector/merge.go` como a tarefa listava; o resumo, a ordem e o `--fail-on` do CLI leem só `Findings`. Motivo: a fusão final é do módulo raiz, e silenciar antes dela deixaria passar o problema fundido (R9). Teste: `detector/suppress_test.go`, `options_suppress_test.go` (`TestCustomDetectorMixedWithNative`, `TestWithDetectorsRefusals`), `examples/custom-detector`.
