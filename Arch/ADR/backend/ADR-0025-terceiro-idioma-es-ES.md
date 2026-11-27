# ADR-0025 — O relatório e a página saem em três idiomas: pt-BR, en-US e es-ES

- **Status:** ✅ Aceito (owner, 2026-11-27)
- **Data:** 2026-11-27
- **Decisores:** Owner (Fabricio) · Tech Lead (agente de análise)
- **Origem:** pedido do owner em 2026-11-27: "as traduções de `render/html/i18n` devem ser en-US, pt-BR, es-ES" e "ajuste o sistema para atender a tradução es-ES"
- **Referências:** ADR-0004 · ADR-0009 · ADR-0016 · ADR-0017 · RFC do relatório HTML (RFC-0010) · RFC do texto humanizado (RFC-0015) · RFC-0013 · RFC-0001

## Contexto

ADR-0009 item 6 fixa a página em dois idiomas (`pt-BR` e `en-US`), e RFC-0015 fixa os catálogos de texto dos problemas nos mesmos dois. O idioma é escolhido por `WithLang` (RFC-0001), por `?lang=` na página (RFC-0009 §10.1) e por `--lang` no CLI (RFC-0013). Traduzir só a interface da página deixaria o relatório misturado: rótulos num idioma e problemas em outro.

## Decisão

1. **Três idiomas.** `pt-BR` (padrão), `en-US` e `es-ES` em todo texto voltado ao usuário: interface da página (`render/html/i18n/`), texto dos problemas (`report/catalog/`), exportadores que levam texto (RFC-0011) e CLI (`--lang pt-BR|en-US|es-ES`).
2. **Mesmo idioma em tudo.** O idioma escolhido vale para a interface e para os problemas de uma vez; não há combinação.
3. **Números em es-ES.** Separador decimal vírgula e milhar ponto, como `pt-BR` (RFC-0015 §5 R3); unidades e nomes técnicos não são traduzidos.
4. **Completude testada.** Os testes de catálogo exigem toda chave e todo código de PRJ-04 §3 nos três idiomas, e goldens em `es-ES`.
5. **Inalterado.** O padrão continua `pt-BR`; o log do OpenTelemetry continua em `en-US` (ADR-0016). Idioma desconhecido cai no padrão.
6. **Substitui** a parte de idiomas de ADR-0009 item 6 ("dois idiomas") e a árvore de ADR-0017 nos catálogos (`{pt-BR,en-US,es-ES}.json`). O resto dos dois ADRs não muda.

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| es-ES só na interface da página | Relatório misturado: rótulos em espanhol, problemas em português |
| Idioma genérico `es` | O owner pediu `es-ES`, e os outros dois códigos já usam região |

## Consequências

- **Positivas:** relatório completo em espanhol para times hispanófonos.
- **Negativas / custos:** um terceiro catálogo de ~34 KB para manter a cada código ou texto novo; revisão de linguagem por pessoa nativa antes da v1.0.0, como já previsto para `en-US` (RFC-0015 §10).
- **Impacto em outros documentos:** RFC-0010 R6, RFC-0015 §6 e R3, RFC-0013 (`--lang`) e RFC-0001 (`WithLang`) ganham revisão em §10.1; tarefa nova BE-F2-013 no plano; tarefas futuras que criam texto (F3 exportadores, CLI) passam a entregar os três idiomas.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta — remover um idioma é apagar um catálogo e uma entrada da lista.
- **Gatilhos:** (a) pedido de um quarto idioma; (b) catálogo es-ES ficar defasado em relação aos outros dois por mais de uma tarefa.
