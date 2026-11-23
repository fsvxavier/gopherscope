# AGENTS.md — regras para agentes que executam o Plano em `gopherscope`

Você é um agente implementando o GopherScope a partir deste acervo. Leia o `README.md` da raiz
(resumo do projeto) e o `Arch/README.md` (estrutura, autoridade, IDs) antes. Este arquivo diz **como trabalhar**.

> **Idioma:** toda interação é em português do Brasil: mensagens ao owner, entregas, descrições
> de PR, comentários de revisão e documentos. Código, identificadores, códigos de problema e
> mensagens de commit seguem as convenções do acervo.

## 0. Este repositório

Repositório único: biblioteca Go, adaptadores, exportador de PDF, CLI e acervo. Não há repositório
de frontend; a página HTML é gerada pela própria biblioteca (ADR-0009, ADR-0014). A trilha é
`Arch/Plano/Backend/`.

**Antes da primeira tarefa:** os ADRs desta linha de base estão como `proposto`. Só comece a
BE-F0-001 depois de o owner aceitar os ADRs, em especial ADR-0001, ADR-0004, ADR-0010, ADR-0011 e
ADR-0012 (`Arch/ADR/README.md` §2). ADR recusado ou alterado muda RFCs e tarefas; o acervo é
corrigido antes do código.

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
- Só os arquivos listados em `Arquivos:` foram criados ou alterados, ou a diferença está justificada na entrega.
- A entrega cita o ID da tarefa e os IDs de ADR, RFC e DER que fundamentam cada decisão, e a linha foi acrescentada em `PLANO_STATUS.md`.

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
- **Nunca use worktree.** Todo subagente trabalha no mesmo checkout. Por isso, dois subagentes em paralelo nunca editam o mesmo arquivo: o orquestrador divide o trabalho por arquivo antes de disparar.
- **Skill antes de agir (ADR-0015).** Antes de definir qual skill usar, todo agente e subagente
  invoca a skill `/anti-hallucination`. Só então procura a skill necessária em
  `.claude/skills/**/*` dentro do repositório do projeto, lê o `SKILL.md` que se aplica, define a
  skill no momento de implementar (nunca de memória) e segue o que ele manda. Se nenhuma skill se
  aplica, diz isso na entrega. O orquestrador cita no pedido ao subagente a skill esperada quando
  já souber qual é. Na entrega, o agente informa a skill escolhida pelo caminho do `SKILL.md` lido.
  As skills indicadas pelo owner para este projeto são `brainstorming`, `anti-hallucination` e
  `engenheiro-senior-golang`.
- **Modelo por tipo de trabalho:**

  | Trabalho | Modelo |
  |---|---|
  | Code review, QA, teste E2E e testes unitários | Sonnet 5.5 (`claude-sonnet-5-5`) |
  | Desenvolvimento (implementar os passos de uma tarefa) | Haiku 5.5 (`claude-haiku-5-5`) |
  | Análise, questionamentos, pensamento profundo e pesquisa | Opus 5.5 (`claude-opus-5-5`) |

  Tabela confirmada pelo owner em 2026-11-23; vale para toda tarefa do Plano.

  Exemplo de ciclo de uma tarefa: se uma decisão da tarefa parecer errada, um subagente Opus a
  questiona antes da implementação e devolve a análise ao orquestrador; um subagente Haiku
  implementa os passos do arquivo `Arch/Plano/Backend/Tarefas/F<n>/<ID>.md`; um subagente Sonnet
  revisa o diff contra o `Foco de revisão`, completa os testes unitários que faltarem, escreve e
  roda os testes E2E pedidos e faz o QA da tarefa contra os `Critérios de aceite`. O Opus também
  entra quando a tarefa esbarra em furo do acervo, conflito entre documentos ou pesquisa (fato
  externo, assinatura de biblioteca).
- O subagente devolve ao orquestrador o que fez, os comandos de verificação com a saída e qualquer diferença em relação à tarefa. Quem marca a tarefa como concluída (`PLANO_STATUS.md`) é o orquestrador, depois da revisão.

## 6. Ambiente do agente

- **Versão do Go:** a do `.tool-versions` criado na BE-F0-001 (mínimo 1.26, ADR-0012). Os detectores são testados em todas as versões suportadas.
- **Conferência de API:** `go doc <pacote>.<símbolo>` na versão fixada no `go.mod`, antes de escrever a chamada (§3).
- **Perfis gravados:** `make record` regrava as fixtures por versão do Go; não edite um perfil gravado à mão.
- As demais convenções de ambiente do projeto de origem (proxy de contexto, compactação) não foram trazidas para cá; o owner decide se valem.
