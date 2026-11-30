# CMP-01 — go tool pprof · Dossiê

**Projeto GopherScope** · v0.1 · 2026-11-22 · Categoria: Visualizador (referência)

**Legenda de confiança:** **ALTA** = página oficial do projeto ou da empresa, lida em 2026-11-22; **MÉDIA** = fonte secundária única; `[não verificado]` = não consta na página lida ou não foi consultado.

---

## 1 O que é

Ferramenta oficial de visualização de perfis do Go, de linha de comando e com interface web (`-http`). Confiança ALTA.

## 2 Como funciona

Lê um arquivo de perfil ou uma URL de `/debug/pprof` e oferece comandos como `top` e `web`. Desde o Go 1.26 a interface web abre no flame graph; a visão em grafo fica em "View -> Graph". Compara dois perfis com `-base` `[não verificado]` (prática citada pelo owner; não conferida na documentação nesta pesquisa).

## 3 O que detecta sozinho

Nada. Mostra os dados e deixa a interpretação com a pessoa.

## 4 Saída e exportação

Texto, grafo e flame graph na interface web. Exportação para outros formatos: `[não verificado]`.

## 5 Limites

Exige saber qual perfil coletar e como ler próprio e acumulado. Precisa do toolchain do Go onde roda.

## 6 Implicações para o GopherScope

É o piso: o GopherScope não substitui, complementa. Todo relatório oferece o perfil bruto para abrir aqui (PRJ-03/FR-008). A tabela de topo do relatório segue o `top` (RFC-0010 §5 R5).

## 7 Fontes

- Documentação do pacote `runtime/pprof` no Go 1.27.4 (lida localmente)
- https://go.dev/doc/go1.26 (2026-11-22)
