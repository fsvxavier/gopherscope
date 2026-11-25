# AGENTS.md — regras para agentes que executam o Plano em `gopherscope`

Você é um agente implementando o GopherScope a partir deste acervo. Leia o `README.md` da raiz
(resumo do projeto) e o `Arch/README.md` (estrutura, autoridade, IDs) antes. Este arquivo diz **como trabalhar**.

> **Idioma:** toda interação é em português do Brasil: mensagens ao owner, entregas, descrições
> de PR, comentários de revisão e documentos. Código, identificadores, códigos de problema e
> mensagens de commit seguem as convenções do acervo.
>
> **Interação:** sempre que houver interação com o owner (pedido novo, dúvida, decisão a tomar,
> mudança de escopo), o agente a conduz com a skill `brainstorming`
> (`.claude/skills/brainstorming/SKILL.md`) antes de implementar qualquer coisa. A skill de
> verificação continua valendo em todo o trabalho (ADR-0015, §5).

## 0. Este repositório

Repositório único: biblioteca Go, adaptadores, exportador de PDF, CLI e acervo. Não há repositório
de frontend; a página HTML é gerada pela própria biblioteca (ADR-0009, ADR-0014). A trilha é
`Arch/Plano/Backend/`.

**Antes da primeira tarefa:** os ADRs desta linha de base estão como `proposto`. Só comece a
BE-F0-001 depois de o owner aceitar os ADRs, em especial ADR-0001, ADR-0004, ADR-0010, ADR-0011 e
ADR-0012 (`Arch/ADR/README.md` §2). ADR recusado ou alterado muda RFCs e tarefas; o acervo é
corrigido antes do código.

**Idioma da documentação do código:** antes da BE-F0-001, o agente **pergunta** ao owner em que
idioma ficam os comentários godoc, os cabeçalhos de arquivo e os `README.md` de pacote (inglês ou
pt-BR) e registra a resposta no `README.md` da raiz. Sem resposta, a BE-F0-001 não começa: o
`doc.go` de cada pacote já nasce nessa tarefa (§7, PRJ-08 §7).

## 1. Como pegar a próxima tarefa

1. A fila é `Arch/Plano/Backend/next_steps.md` (ou `next_steps/<fase>.md`, em ordem de fase), lida de cima para baixo.
2. A próxima tarefa é a **primeira não concluída da fila, na ordem de aparição**. Não pule, não reordene, não pegue duas.
3. Confirme que toda tarefa em `Depende de:` está concluída (`PLANO_STATUS.md`).
4. Leia **somente** os documentos citados em `Referências:` da tarefa, nas seções indicadas. Em RFC, leia primeiro `### 10.1 Revisões registradas`. Se precisar de algo fora deles, o acervo tem um furo: registre a falta na entrega em vez de inventar.
5. Respeite `Fora de escopo:`. O que está lá pertence a outra tarefa.
6. Execute pelo arquivo `Arch/Plano/Backend/Tarefas/F<n>/<ID>.md`: siga os passos na ordem, marque `[x]` em cada um ao terminar e, no fim, troque a linha de status (`Arch/Plano/README.md` §9). Se o arquivo e o bloco de `next_steps/` divergirem, vale o bloco; registre a diferença na entrega.

## 2. Definition of Done

Uma tarefa só está concluída quando **todos** valem:

- Todo item de `Critérios de aceite:` é verificável e foi verificado, com comando e saída na entrega.
- Todo teste listado em `Testes:` existe e passa, com a cobertura mínima de PRJ-08 §2 (98% no módulo raiz a partir da BE-F1-015).
- Todo `go test` rodou com `-race -timeout 30s`, local e no CI. Única exceção: a medição de desempenho por benchmark.
- `go vet ./...`, `gofmt -l .`, `golangci-lint run ./...` e `go mod tidy && go mod verify` estão limpos em todo módulo tocado.
- Os validadores do acervo estão verdes: `python3 Arch/_tools/check_ids.py Arch`, `python3 Arch/Plano/check_order.py Arch/Plano/Backend` e `python3 Arch/Plano/check_tarefas.py Arch/Plano/Backend`.
- Tarefa de detector: os três casos sintéticos, o programa-cobaia, o perfil gravado e o guia de `Arch/Runbooks/Backend/` revisado (PRJ-08 §3).
- Nenhuma dependência para frente foi introduzida, nem em `Depende de:`, nem implícita (consumir pacote, tipo ou rota que só nasce em tarefa posterior).
- Só os arquivos listados em `Arquivos:` foram criados ou alterados, ou a diferença está justificada na entrega.
- Todo identificador exportado, pacote e arquivo criado ou alterado está documentado conforme §7 (PRJ-08 §7).
- A revisão foi feita conforme §5 (skill `/pr-review`, relatório em `docs/pr-review/` e comentário no PR), e o veredito da última rodada é "aprovado" ou "aprovado com ressalvas", com as ressalvas tratadas ou registradas.
- A entrega cita o ID da tarefa e os IDs de ADR, RFC e DER que fundamentam cada decisão, traz os campos de registro do ADR-0015 (skill de verificação invocada, skill de implementação com o caminho, o que ficou sem conferência), e a linha foi acrescentada em `PLANO_STATUS.md`.

## 3. Proibições

Nunca, em nenhuma tarefa:

- **Inventar API.** Assinatura de função do Go ou de biblioteca só entra no código depois de conferida com `go doc` ou na fonte. O que o acervo marca como `[não verificado]` é conferido na tarefa e registrado no RFC (PRJ-12).
- **Framework HTTP no módulo raiz.** gin, echo, fiber e fasthttp só em `adapters/<nome>` (ADR-0002).
- **OpenTelemetry no módulo raiz,** ou SDK e exportador do OTel em `integrations/otel`. O módulo de integração usa só a API (ADR-0016).
- **Dependência nova no módulo raiz** além de `github.com/google/pprof/profile` e `golang.org/x/exp/trace`, sem ADR (PRJ-05 §3).
- **Importar driver, cliente ou SDK de infraestrutura fora dos wrappers `pkg/`.** Banco, cache, fila, storage, HTTP externo e KMS só entram pelo wrapper correspondente em `pkg/`; o domínio não conhece o fornecedor. Neste projeto: a biblioteca não tem banco, cache, fila, storage nem KMS, e o módulo raiz não abre conexão de rede; o único HTTP externo é o do `gopherscope collect`, que passa pelo wrapper `cmd/gopherscope/pkg/httpclient`. Se uma dessas infraestruturas entrar, entra por ADR e por um wrapper em `pkg/` (ADR-0017 §11; PRJ-05 §3 regra 6).
- **Biblioteca decimal fora de `github.com/cockroachdb/apd/v3`, ou `apd` fora de `pkg/decimal`.** A biblioteca decimal é só a do ADR-0018. `shopspring/decimal`, `ericlagergren/decimal`, `govalues/decimal`, `alpacahq/alpacadecimal`, `db47h/decimal`, `robaho/fixed` e `Rhymond/go-money` são proibidas em todo pacote, teste e fixture, e nem como dependência direta do `go.mod` (teste de arquitetura do ADR-0018). `pkg/decimal` só nasce na primeira tarefa que precisar de decimal.
- **`float64` ou `float32` em valor monetário,** se o projeto vier a ter um (ADR-0018 §5). Frações estatísticas de perfil continuam em `float64` (DER-01).
- **`golang.org/x/exp/trace` fora de `tracex`** e **`github.com/google/pprof/profile` fora de `analysis`** (ADR-0003, ADR-0007).
- **Binário externo** no caminho de execução: `go tool pprof`, Chrome, Graphviz, LibreOffice (ADR-0003, ADR-0010).
- **Recurso externo na página:** nenhuma URL de script, estilo, fonte ou imagem (ADR-0009).
- **Número mágico em detector.** Todo limiar é configurável e tem padrão no RFC (ADR-0013).
- **Detector sem prova.** Sem programa-cobaia que dispara e versão corrigida que não dispara, o detector não entra (PRJ-08 §3).
- **Problema sem evidência** ou sem local. Vazamento afirmado com um único retrato (PRJ-04 §6).
- **Goroutine permanente** ou mudança de taxa de amostragem fora de sessão. Alterar `runtime.MemProfileRate` (ADR-0006).
- **Endpoint aberto por padrão**, linha de comando ou variável de ambiente no relatório, argumento de função do dump no relatório (ADR-0011, PRJ-07).
- **Dependência para frente** no Plano.
- **Nome de cliente ou de serviço real** em código, teste, fixture, comentário ou documento.
- **Alterar ADR aceito.** Se mudou, escreva um novo ADR que substitui o anterior e aponte os dois. RFC aceito muda por revisão registrada em `§10.1`, não por edição silenciosa.

Além disso: não escreva código de aplicação dentro do acervo (a exceção são os exemplos dos guias) e não "interprete" conflito entre documentos; aplique `ADR > RFC > DER > Projeto > Plano` e registre o bug.

## 4. Modelo de tarefa

Todas as tarefas do Plano seguem este modelo, sem exceção:

<!-- check-ids:off -->
```
### BE-F1-011 — <verbo + resultado>

- Depende de: BE-F1-010
- Marco: MS-01 (só na tarefa que fecha o marco)
- Referências: RFC-0006 §5 R1, ADR-0008, PRJ-04 §3.3
- Objetivo: <1–3 frases>
- Arquivos: criar/alterar <caminhos exatos>
- Especificação: <interfaces, regras — ou ponteiro exato para o RFC>
- Critérios de aceite: <lista verificável>
- Testes: <unit/integração/E2E; casos obrigatórios; cobertura mínima>
- Fora de escopo: <o que não fazer aqui>
- Estimativa: <pd>
```
<!-- check-ids:on -->

**Regra de linearidade:** a trilha é uma lista ordenada. `Depende de` só cita IDs anteriores.
`Arch/Plano/check_order.py` falha se alguma dependência apontar para frente.

Notas de leitura do modelo:

- `Depende de: —` significa sem dependência.
- `Marco:` só aparece preenchido na última tarefa de um marco.
- `Referências:` cita ID e seção. Nunca o documento inteiro quando uma seção basta.
- `Estimativa:` em pessoa-dia (`pd`).

## 5. Execução com subagentes

O agente orquestrador executa o Plano delegando trabalho a subagentes. Regras obrigatórias:

- **No máximo 3 subagentes em paralelo.** Um quarto só começa quando um dos três termina.
- **Sempre pergunte como será a execução.** Antes de disparar subagentes, o orquestrador pergunta
  ao owner se a execução será **com worktree** ou **sem worktree**, e só começa depois da resposta.
  A pergunta vai com uma análise de ganho de tempo para o trabalho em questão:
  - quantas frentes são de fato independentes e podem rodar em paralelo;
  - se essas frentes tocam os mesmos arquivos (com worktree, isso vira conflito de merge no fim;
    sem worktree, impede o paralelismo);
  - o custo que o worktree acrescenta: criar as cópias, repetir a preparação do ambiente em cada
    uma (módulos satélites, `make record`) e integrar as branches ao final;
  - a recomendação do orquestrador, dizendo se espera ganho de tempo ou não, e por quê.

  A pergunta se repete a cada nova rodada de execução, porque a resposta depende do trabalho.
  - **Sem worktree:** todo subagente trabalha no mesmo checkout. Dois subagentes em paralelo nunca
    editam o mesmo arquivo; o orquestrador divide o trabalho por arquivo antes de disparar.
  - **Com worktree:** cada subagente trabalha num worktree e numa branch próprios. O orquestrador
    integra as branches na ordem da fila, resolve os conflitos e roda testes, lint e validadores
    do acervo sobre o resultado integrado antes de marcar qualquer tarefa como concluída.
- **Skill antes de agir (ADR-0015).** Todo agente e subagente invoca a skill `/anti-hallucination`
  no início de qualquer trabalho, antes de qualquer outra ação, e a mantém até a entrega: confere na
  fonte o que afirma ou usa e declara o que não conseguiu conferir. Só então procura a skill necessária em
  `.claude/skills/**/*` dentro do repositório do projeto, lê o `SKILL.md` que se aplica, define a
  skill no momento de implementar (nunca de memória) e segue o que ele manda. Se nenhuma skill se
  aplica, diz isso na entrega. O orquestrador cita no pedido ao subagente a skill esperada quando
  já souber qual é. Na entrega, o agente informa a skill escolhida pelo caminho do `SKILL.md` lido.
  As skills indicadas pelo owner para este projeto são `brainstorming`, `find-skills`,
  `anti-hallucination` e `engenheiro-senior-golang` (ADR-0015). As três primeiras estão em
  `.claude/skills/`; `engenheiro-senior-golang` não está no repositório, só no ambiente do
  Claude Code do owner: o agente a usa se estiver disponível e, se não estiver, registra na entrega.
- **Skills de pprof como apoio ao desenvolvimento.** O produto lê perfis do pprof; estas skills de
  `.claude/skills/` ajudam a escrever e conferir detectores, programas-cobaia e perfis gravados.
  São apoio de conhecimento: não substituem o RFC do detector (a regra é a do RFC) nem autorizam
  `go tool pprof` no caminho de execução da biblioteca (ADR-0003). Leia o `SKILL.md` antes de usar
  (ADR-0015).

  | Skill | Quando usar |
  |---|---|
  | `go-pprof-profiling` | tipos de perfil, `flat` e `cum`, `-base`, `sample_index`: conferir a semântica que um detector assume (RFC-0003 a RFC-0007) |
  | `golang-profile-cpu` | ler o perfil de CPU de um programa-cobaia e confirmar que a função plantada aparece (detectores `cpu.*`) |
  | `golang-profile-heap` | idem para `heap` e `allocs` (detectores `mem.*`) |
  | `golang-profile-goroutine` | idem para `goroutine` e o dump `debug=2` (detectores `conc.*`, analisador do dump) |
  | `golang-pprof-collect` | colher perfis de um processo em execução para gravar fixtures e comparar com `make record` |
  | `go-benchmark-pprof` | benchmarks e custo da análise e da coleta (PRJ-09, BE-F4-005) |
  | `go-performance-evidence` | qualquer afirmação de desempenho em código, guia ou texto do catálogo: medir antes de afirmar |
  | `go-race-debugging`, `go-concurrency-safety`, `go-concurrency-patterns`, `go-context-lifecycle` | sessão única, cancelamento, coleta por janela e programas-cobaia de concorrência (RFC-0002, RFC-0006) |
  | `golang-observability-opentelemetry` | módulo `integrations/otel` (ADR-0016, RFC-0014) |

  O orquestrador cita a skill de pprof esperada no pedido de toda tarefa de detector, de
  programa-cobaia e de perfil gravado; o subagente a confirma na pasta.
- **Modelo por tipo de trabalho.** O projeto define qual modelo faz cada papel:

  | Papel | Funções que o agente assume | Trabalho | Modelo |
  |---|---|---|---|
  | Análise | Software Engineering Lead · Tech Lead · Squad Lead | Questionamentos, pensamento profundo e pesquisa; direcionar as tarefas e definir a skill de cada subagente | Opus 5.5 (`claude-opus-5-5`) |
  | Desenvolvimento | Senior Software Engineer | Implementar os passos de uma tarefa | Haiku 5.5 (`claude-haiku-5-5`) |
  | Revisão e testes | Software Engineer Specialist · System Design · AI-Assisted Engineering | Code review, QA, testes E2E e testes unitários | Sonnet 5.5 (`claude-sonnet-5-5`) |

  Tabela confirmada pelo owner em 2026-11-23; vale para toda tarefa do Plano.

  **Quem direciona.** O papel de análise também direciona o trabalho: decide qual tarefa vai para
  qual subagente e qual skill cada um vai usar. A skill indicada é lida em `.claude/skills/` antes
  de ser atribuída, e o subagente a confirma na pasta antes de usar (ADR-0015). O pedido ao
  subagente cita a tarefa, o papel e as funções que ele assume e a skill indicada, com o caminho
  do `SKILL.md`.

  Exemplo de ciclo de uma tarefa:
  1. O Opus direciona a tarefa: define o subagente e a skill. Se uma decisão da tarefa parecer
     errada, ele a questiona antes da implementação e devolve a análise ao orquestrador.
  2. Um subagente Haiku implementa os passos de `Arch/Plano/Backend/Tarefas/F<n>/<ID>.md`.
  3. Um subagente Sonnet revisa o diff contra o `Foco de revisão` com a skill `/pr-review`, que grava o
     relatório e o publica no PR (abaixo), completa os testes unitários que faltarem, escreve e
     roda os testes E2E pedidos e faz o QA contra os `Critérios de aceite`.

  O Opus também entra quando a tarefa esbarra em furo do acervo, conflito entre documentos ou
  pesquisa (fato externo, assinatura de biblioteca).
- **Revisão com a skill `/pr-review` e comentário no PR.** Toda revisão de código usa a skill
  `/pr-review` (`.claude/skills/pr-review/SKILL.md`), confirmada na pasta (ADR-0015), invocada
  com o link do PR: `/pr-review <link-do-PR> --comment`. Ela roda a skill `code-review` sobre o
  diff e grava o relatório (Markdown, HTML e JSON dos achados):
  - **Onde fica:** no caminho que a skill define, `docs/pr-review/<repo>/<número>/<timestamp>/`.
    Cada rodada tem o seu `<timestamp>`, então cada PR, subagente e worktree revisado tem o seu
    relatório para avaliar.
  - **O que traz, além do que a skill gera:** o que foi revisado (PR, branch, commit, tarefa), os achados com arquivo e
    linha e a gravidade de cada um, o resultado dos testes, do lint e dos validadores do acervo, a
    conferência da documentação do código (§7) e o veredito (aprovado, aprovado com ressalvas ou
    reprovado).
  - **Comentário no PR:** a opção `--comment` publica o `report.md` no PR (exige `gh` autenticado).
  - **Relatório não se reescreve:** nova rodada gera pasta nova e comentário novo.
  - **Commit:** o relatório vai na branch do PR e não conta como arquivo fora de `Arquivos:` (§2).
- O subagente devolve ao orquestrador o que fez, os comandos de verificação com a saída e qualquer diferença em relação à tarefa. Quem marca a tarefa como concluída (`PLANO_STATUS.md`) é o orquestrador, depois da revisão.

## 6. Ambiente do agente

- **Versão do Go:** a do `.tool-versions` criado na BE-F0-001 (mínimo 1.26, ADR-0012). Os detectores são testados em todas as versões suportadas.
- **Conferência de API:** `go doc <pacote>.<símbolo>` na versão fixada no `go.mod`, antes de escrever a chamada (§3).
- **Perfis gravados:** `make record` regrava as fixtures por versão do Go; não edite um perfil gravado à mão.

### Ferramentas opcionais

Nenhuma destas ferramentas é obrigatória. Cada uma só vale se o owner a adotar, registrando no
`README.md` quais adotou e em que versão. Três regras valem para todas:

- **Os ADRs e este arquivo prevalecem.** Se a orientação de uma ferramenta conflitar com uma regra daqui ou de um ADR, vale a regra.
- **Versão fixada.** Instalar ou atualizar uma ferramenta é mudança revisada, como qualquer dependência.
- **Instalação conferida na fonte.** Os comandos abaixo foram transcritos do modelo de origem; confira na documentação oficial ao instalar (ADR-0015).

| Ferramenta | Para que serve |
|---|---|
| accordion-context (`github.com/fsvxavier/accordion-context`) | Compactar o contexto da sessão de forma incremental e reversível. Abra o Claude Code por `acd-ctx claude` e não use `/compact`. Instalação: `go install github.com/fsvxavier/accordion-context/cmd/acd-ctx@<versão>`. |
| RTK | Reduzir os tokens da saída de comandos de terminal. Prefixe os comandos com `rtk`; `rtk init` acrescenta as instruções ao `CLAUDE.md`; `rtk proxy <cmd>` roda sem filtro. |
| caveman | Comprimir as respostas do agente. Nunca em entregas, descrições de PR, documentos do acervo, ADRs, RFCs, textos do catálogo (RFC-0015) nem nas interações conduzidas pela skill `brainstorming`. |
| CodeGraph (`github.com/colbymchenry/codegraph`) | Grafo do código servido por MCP. Quando `.codegraph/` existir, use-o para localizar símbolos, chamadores e impacto antes de varrer arquivos. Localizar não substitui ler o arquivo antes de afirmar algo sobre ele (ADR-0015). |
| Repomix (`github.com/yamadashy/repomix`) | Empacotar o repositório, ou uma pasta, num arquivo para o agente ler: `npx repomix --style xml -o repomix-output.xml`. É retrato de um momento: gere de novo depois de mudanças e restrinja ao que a tarefa precisa. O arquivo gerado não vai para o git (`repomix-output.*` no `.gitignore`). |
| Ponytail (`github.com/DietrichGebert/ponytail`) | Conter excesso de engenharia. Não dispensa nada que o acervo exige: portas por interface, módulos satélites, testes nas três camadas, cobertura de 98% e documentação do código (ADR-0002, ADR-0017, PRJ-08) não são excesso aqui. |

## 7. Documentação obrigatória do código

Toda função exportada, todo pacote e todo arquivo `.go` têm documentação; código sem documentação
não está pronto (§2). As regras completas estão em PRJ-08 §7 e seguem o padrão de
https://go.dev/doc/comment. Em resumo:

- comentário imediatamente acima da declaração, começando pelo nome do identificador;
- comentário de pacote `Package <nome>` só em `doc.go`, com a etapa do pipeline e o ADR que o rege;
- cabeçalho em todo arquivo `.go`, separado de `package` por uma linha em branco;
- regra de detector documentada na função que a implementa, com o RFC de origem (`RFC-0004 §5 R1`), o limiar (ADR-0013) e um exemplo numérico; regra sem RFC é furo do acervo, registrado na entrega;
- `Deprecated:` com o substituto antes de remover qualquer coisa exportada;
- não há Swagger: as rotas e o JSON de `httpapi` são contrato de RFC-0009 e DER-02.

**Idioma da documentação do código:** perguntado ao owner antes da BE-F0-001 (§0) e registrado no
`README.md`. Enquanto não houver resposta, nenhuma documentação de código é escrita.
