# CMP-06 — Parca · Dossiê

**Projeto GopherScope** · v0.1 · 2026-11-22 · Categoria: Profiling contínuo (código aberto)

**Legenda de confiança:** **ALTA** = página oficial do projeto ou da empresa, lida em 2026-11-22; **MÉDIA** = fonte secundária única; `[não verificado]` = não consta na página lida ou não foi consultado.

---

## 1 O que é

Profiling contínuo de CPU baseado em eBPF, com armazenamento eficiente e flame graphs. Confiança MÉDIA (comparativo de terceiro).

## 2 Como funciona

Um agente coleta por eBPF, sem instrumentar o serviço (`github.com/parca-dev/parca-agent`, v0.51.5 de 2026-11-10, pelo proxy de módulos). Demais detalhes: `[não verificado]`.

## 3 O que detecta sozinho

`[não verificado]`.

## 4 Saída e exportação

Flame graphs. Exportação: `[não verificado]`.

## 5 Limites

Pelo comparativo lido, o foco é CPU. Perfis específicos do runtime do Go (goroutine, block, mutex): `[não verificado]`.

## 6 Implicações para o GopherScope

eBPF vê o processo de fora e não precisa de mudança no código; em troca, não tem acesso aos perfis do runtime do Go que sustentam os detectores de concorrência (PRJ-04 §3.3). Reforça a escolha pela coleta in-process (ADR-0006).

## 7 Fontes

- https://betterstack.com/community/comparisons/parca-alternatives/ (2026-11-22)
- Proxy de módulos do Go, `github.com/parca-dev/parca-agent` (2026-11-22)
