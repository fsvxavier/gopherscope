# CLAUDE.md

Este arquivo orienta o Claude Code ao trabalhar neste repositório.

As regras para agentes estão em `AGENTS.md`; o resumo do projeto está em `README.md`.

@AGENTS.md

## Estado do repositório

Greenfield: hoje só existe o acervo `Arch/` (documentação). Ainda não há `go.mod`, `Makefile` nem
código Go; eles nascem nas tarefas de `Arch/Plano/Backend/` (F0 Fundação).

Toda interação é em pt-BR e conduzida pela skill `brainstorming` (`AGENTS.md`). Identificadores,
códigos de problema, campos e rotas em inglês.

Os ADRs estão como `proposto`: antes de executar a primeira tarefa, confirme com o owner que eles
foram aceitos (`Arch/ADR/README.md`). Antes da BE-F0-001, pergunte ao owner o idioma da
documentação do código (godoc) e registre no `README.md` (`AGENTS.md` §0, PRJ-08 §7).

## Comandos (rodar da raiz)

```bash
# validadores do acervo
python3 Arch/_tools/check_ids.py Arch                    # IDs citados existem; arquivos registrados existem
python3 Arch/Plano/check_order.py Arch/Plano/Backend     # nenhuma dependência aponta para frente
python3 Arch/Plano/check_tarefas.py Arch/Plano/Backend   # cada tarefa da fila tem o seu arquivo em Tarefas/, consistente
```

Quando houver código Go (os alvos do `Makefile` nascem em BE-F0-001 e BE-F0-002):

```bash
go test -race -timeout 30s ./...    # sempre; única exceção: benchmark de desempenho
go vet ./... && gofmt -l . && golangci-lint run ./...
go mod tidy && go mod verify        # em cada módulo tocado
make acervo-check                   # os três validadores acima
make doc-check                      # cabeçalho em todo .go (BE-F0-002, PRJ-08 §7)
make mutation PKG=./detector/...    # mutation testing local; o gate roda no job diário (BE-F1-016, ADR-0019)
```

Ferramentas opcionais (accordion-context, RTK, caveman, CodeGraph, Repomix, Ponytail): ver
`AGENTS.md` §6. Se o projeto adotar o RTK, rode `rtk init` para acrescentar as instruções dele a
este arquivo.

## Arquitetura (visão geral)

- **Produto:** biblioteca Go embutível que lê os perfis do pprof do próprio processo (ou arquivos `.pprof`, pelo CLI), detecta problemas por regras e os traduz em texto humanizado, com função e linha do código do usuário; página HTML e exportação em CSV, DOCX e PDF (ADR-0001, ADR-0004, ADR-0005).
- **Texto humanizado:** catálogo determinístico por código de problema, com a evidência interpolada e números formatados por idioma (pt-BR, en-US); nenhuma IA no caminho do relatório (RFC-0015, ADR-0004).
- **Núcleo sem framework:** um `http.Handler`; adaptadores de gin, echo, fiber e fasthttp em módulos Go separados (ADR-0002).
- **OpenTelemetry opcional:** módulo `integrations/otel`, só com a API do OTel; spans, métricas e logs dos achados e correlação com `trace_id` por rótulos de pprof (ADR-0016).
- **Pipeline:** coleta → normalização → detectores → relatório → exportação (PRJ-05 §2; pacotes em ADR-0017).
- **Dependências do módulo raiz:** só a biblioteca padrão, `github.com/google/pprof/profile` e `golang.org/x/exp/trace` (PRJ-05 §3).
- **Qualidade:** três camadas de teste por detector, cobertura de 98% no módulo raiz (PRJ-08); mutation testing com gremlins e gate em `detector/**` (ADR-0019).
- **Agentes:** skill `/anti-hallucination` do início à entrega (ADR-0015); `.claude/skills/` traz as skills que os agentes consultam antes de implementar.
- **Documentação do código:** todo exportado, pacote e arquivo documentados no padrão godoc (https://go.dev/doc/comment); regras em PRJ-08 §7 e `AGENTS.md` §7. Não há Swagger: o contrato HTTP está em RFC-0009 e DER-02.
- **Revisão:** skill `/pr-review <link-do-PR> --comment`; relatório em `docs/pr-review/<repo>/<número>/<timestamp>/`, publicado como comentário no PR (`AGENTS.md` §5).
- **Execução com subagentes:** no máximo 3 em paralelo; antes de cada rodada, pergunte ao owner se será com ou sem worktree, com a análise de ganho de tempo (`AGENTS.md` §5).
- **Skills de pprof:** `go-pprof-profiling`, `golang-profile-cpu`, `golang-profile-heap`, `golang-profile-goroutine`, `golang-pprof-collect`, `go-benchmark-pprof`, `go-performance-evidence` apoiam detectores, cobaias e perfis gravados (`AGENTS.md` §5).
- **Acervo `Arch/`:** `Projeto/` (PRJ) → `ADR/` → `RFC/` (ler primeiro `10.1 Revisões registradas`) → `DER/` → `Plano/`. Autoridade em conflito: `ADR > RFC > DER > Projeto > Plano`. Registro de IDs em `Arch/_meta/ids.tsv`.
- **Plano:** fila em `Arch/Plano/Backend/next_steps.md` e `next_steps/<fase>.md`; execução passo a passo em `Tarefas/F<n>/<ID>.md`. Fases F0..F4, ordem estrita, marcos `MS-NN` em `roadmap.md`.

## Modelo por papel (`AGENTS.md` §5)

| Papel | Funções que o agente assume | Trabalho | Modelo |
|---|---|---|---|
| Análise | Software Engineering Lead · Tech Lead · Squad Lead | Questionamentos, pensamento profundo e pesquisa; direcionar as tarefas e definir a skill de cada subagente | Opus 5.5 (`claude-opus-5-5`) |
| Desenvolvimento | Senior Software Engineer | Implementar os passos de uma tarefa | Haiku 5.5 (`claude-haiku-5-5`) |
| Revisão e testes | Software Engineer Specialist · System Design · AI-Assisted Engineering | Code review, QA, testes E2E e testes unitários | Sonnet 5.5 (`claude-sonnet-5-5`) |
