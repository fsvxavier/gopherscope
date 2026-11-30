# CMP-04 — pprof-analyzer-mcp · Dossiê

**Projeto GopherScope** · v0.1 · 2026-11-22 · Categoria: Analisador para assistentes de IA

**Legenda de confiança:** **ALTA** = página oficial do projeto ou da empresa, lida em 2026-11-22; **MÉDIA** = fonte secundária única; `[não verificado]` = não consta na página lida ou não foi consultado.

---

## 1 O que é

Servidor MCP escrito em Go que analisa perfis pprof, com as ferramentas `analyze_pprof`, `generate_flamegraph`, `open_interactive_pprof`, `detect_memory_leaks` e `disconnect_pprof_session`. Confiança ALTA para o que o README diz.

## 2 Como funciona

Recebe o perfil por `file://`, `http://` ou `https://`. Suporta `cpu`, `heap`, `goroutine` e `allocs`; `mutex` e `block` constam como não implementados. O flame graph em SVG usa `go tool pprof` e depende do Graphviz.

## 3 O que detecta sozinho

`detect_memory_leaks` compara dois retratos de heap e mostra o crescimento por tipo de objeto e por local de alocação, com limiar configurável. Nenhuma outra detecção automática é descrita.

## 4 Saída e exportação

Texto, Markdown, JSON e JSON de flame graph; SVG.

## 5 Limites

Sem `mutex` e `block`; abertura interativa só no macOS; depende do toolchain e do Graphviz. Licença: não consta na página.

## 6 Implicações para o GopherScope

É o parente mais próximo em intenção (analisar, não só mostrar), mas entrega dados para um modelo de linguagem interpretar. O GopherScope faz o diagnóstico por regra (ADR-0004), cobre todos os perfis e não depende de binário externo (ADR-0003). A comparação de dois retratos de heap confirma o desenho de RFC-0005 §5 R1.

## 7 Fontes

- https://glama.ai/mcp/servers/@ZephyrDeng/pprof-analyzer-mcp/blob/e0dbd5f699a9bfe7a689133501227cfe7c53c2dd/README.md (2026-11-22)
