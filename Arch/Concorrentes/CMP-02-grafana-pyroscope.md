# CMP-02 — Grafana Pyroscope · Dossiê

**Projeto GopherScope** · v0.1 · 2026-11-22 · Categoria: Profiling contínuo (código aberto)

**Legenda de confiança:** **ALTA** = página oficial do projeto ou da empresa, lida em 2026-11-22; **MÉDIA** = fonte secundária única; `[não verificado]` = não consta na página lida ou não foi consultado.

---

## 1 O que é

Plataforma de profiling contínuo com integração nativa ao Grafana, SDKs para várias linguagens e perfis de CPU e memória. Confiança MÉDIA (comparativo de terceiro).

## 2 Como funciona

O serviço envia perfis de forma contínua a um servidor que os armazena. Existe SDK para Go (`github.com/grafana/pyroscope-go`, v1.5.0 de 2026-11-10, pelo proxy de módulos). Detalhes de arquitetura: `[não verificado]`.

## 3 O que detecta sozinho

`[não verificado]`. A página lida não descreve diagnóstico automático.

## 4 Saída e exportação

Flame graphs no Grafana. Exportação de relatório: `[não verificado]`.

## 5 Limites

Exige operar um servidor e armazenamento, ou contratar o serviço gerenciado `[não verificado]`.

## 6 Implicações para o GopherScope

Cobre o que o GopherScope declara não fazer: histórico e comparação no tempo (PRJ-01 §5). Os dois convivem: perfis exportados de lá podem ser analisados pelo CLI (RFC-0013).

## 7 Fontes

- https://betterstack.com/community/comparisons/parca-alternatives/ (2026-11-22)
- Proxy de módulos do Go, `github.com/grafana/pyroscope-go` (2026-11-22)
