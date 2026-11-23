# CLAUDE.md

Este arquivo orienta o Claude Code ao trabalhar neste repositório.

As regras para agentes estão em `AGENTS.md`; o resumo do projeto está em `README.md`.

@AGENTS.md

## Estado do repositório

Greenfield: hoje só existe o acervo `Arch/` (documentação). Ainda não há `go.mod`, `Makefile` nem
código Go; eles nascem nas tarefas de `Arch/Plano/Backend/` (F0 Fundação). Toda a interação é em
pt-BR; identificadores, códigos de problema, campos e rotas em inglês.

Os ADRs estão como `proposto`: antes de executar a primeira tarefa, confirme com o owner que eles
foram aceitos (`Arch/ADR/README.md`).

## Comandos (validadores do acervo — rodar da raiz)

```bash
python3 Arch/_tools/check_ids.py Arch                    # IDs citados existem; arquivos registrados existem
python3 Arch/Plano/check_order.py Arch/Plano/Backend     # nenhuma dependência aponta para frente
python3 Arch/Plano/check_tarefas.py Arch/Plano/Backend   # cada tarefa da fila tem o seu arquivo em Tarefas/, consistente
```

Quando houver código Go: todo `go test` com `-race -timeout 30s` (única exceção: benchmark de desempenho).

## Arquitetura (visão geral)

- **Produto:** biblioteca Go embutível que lê os perfis do pprof do próprio processo, detecta problemas por regras e aponta função e linha do código do usuário; página HTML e exportação em CSV, DOCX e PDF (ADR-0001, ADR-0004, ADR-0005).
- **Núcleo sem framework:** um `http.Handler`; adaptadores de gin, echo, fiber e fasthttp em módulos Go separados (ADR-0002).
- **OpenTelemetry opcional:** módulo `integrations/otel`, só com a API do OTel; spans, métricas e logs dos achados e correlação com `trace_id` por rótulos de pprof (ADR-0016).
- **Pipeline:** coleta → normalização → detectores → relatório → exportação (PRJ-05 §2).
- **Acervo `Arch/`:** `Projeto/` (PRJ) → `ADR/` → `RFC/` (ler primeiro `10.1 Revisões registradas`) → `DER/` → `Plano/`. Autoridade em conflito: `ADR > RFC > DER > Projeto > Plano`. Registro de IDs em `Arch/_meta/ids.tsv`.
- **Plano:** fila em `Arch/Plano/Backend/next_steps.md` e `next_steps/<fase>.md`; execução passo a passo em `Tarefas/F<n>/<ID>.md`. Fases F0..F4, ordem estrita, marcos `MS-NN` em `roadmap.md`.
