# ADR-0004 — Detecção exclusivamente determinística, por regras documentadas; nenhuma IA no caminho de decisão

- **Status:** 🟡 Proposto (aguarda aceite do owner)
- **Data:** 2026-11-22
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** nenhuma versão anterior (pedido do owner na thread do projeto, 2026-11-22)
- **Referências:** ADR-0005, ADR-0008, ADR-0013 · RFC de análise (RFC-0003) · RFCs de detectores (RFC-0004 a RFC-0008) · PRJ-01, PRJ-04, PRJ-08
- **Nota de revisão (2026-11-23, formato):** reescrito no padrão dos ADRs de exemplo enviados pelo owner (decisão numerada, estrutura de pastas quando cabe, consequências neutras). A decisão não muda.

## Contexto

O valor do relatório depende de a pessoa confiar nele e conseguir conferir por que um problema apareceu. O mesmo perfil precisa gerar o mesmo relatório, hoje e depois de uma correção, para que a comparação entre duas sessões faça sentido (RFC-0010 §5 R8).

O parente mais próximo em intenção, um servidor MCP que entrega os dados do perfil a um modelo de linguagem (CMP-04), mostra o caminho oposto: resultado que varia entre execuções, envio de dado interno para fora e custo por análise. O catálogo de PRJ-04 tem 22 problemas com sinal conhecido no perfil; cada um pode ser escrito como regra.

## Decisão

1. **Um detector por regra.** Cada problema do catálogo sai de um detector que implementa a interface `Detector` (RFC-0003 §4.1), com entrada, algoritmo, limiar e evidência documentados no RFC da área (RFC-0004 a RFC-0008).
2. **Mesmo insumo, mesmo relatório.** O mesmo conjunto de perfis e a mesma configuração produzem o mesmo `Report`, byte a byte no JSON. Nenhuma iteração sobre `map` influencia a ordem de saída; empates se resolvem por código e por local (RFC-0003 §5 R10).
3. **Todo problema traz a prova.** Severidade, confiança, valor medido, limiar usado e o perfil de origem acompanham cada problema (DER-02 §3). Problema sem evidência ou sem local não é emitido (PRJ-04 §6).
4. **Detector só entra com cobaia.** Cada detector tem um programa-cobaia com o defeito plantado que dispara a regra, uma versão corrigida que não dispara, três casos sintéticos (dispara, não dispara, limiar exato) e um perfil gravado (PRJ-08 §3).
5. **Nenhum modelo de linguagem no caminho de decisão.** Fica proibido usar modelo de linguagem, serviço externo ou heurística não reproduzível para decidir se um problema existe, onde está ou qual é a severidade.
6. **Explicação assistida fica fora do `Report`.** Se um dia existir explicação por IA, ela é um extra opcional, alimentado pelo `Report` já pronto, fora da trilha do Plano e fora do JSON exportado.
7. **O que a regra não cobre é dito.** O relatório lista os detectores não avaliados e o motivo (perfil ausente, versão do Go, leitura de trace falhou), e PRJ-04 §5 lista o que o pprof não mostra.

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Enviar o perfil a um modelo de linguagem e pedir o diagnóstico | Não reproduzível; envia dado interno para fora do ambiente; custo por análise; impossível de testar com cobaia. |
| Detecção estatística de anomalia | Exige histórico, que o produto não guarda (PRJ-01 §5). |
| Regras mais modelo de linguagem para ordenar e resumir | A ordem do relatório deixaria de ser reproduzível, e é ela que a pessoa lê primeiro. |

## Consequências

- **Positivas:** resultado reproduzível, testável e explicável; funciona sem rede; a comparação entre sessões é confiável; cada regra pode ser lida e contestada.
- **Negativas / custos:** só encontra o que tem regra; cada problema novo exige detector, cobaia e guia; regra frágil a mudança de nome de função do runtime entre versões do Go (mitigada pelo catálogo de símbolos, RFC-0003 §5 R6).
- **Neutras:** detectores escritos pelo usuário entram pela mesma interface e seguem a mesma regra de determinismo (PRJ-03/FR-027).
- **Impacto em outros documentos:** PRJ-04 §3 e §6; RFC-0003 §4.1, §5 R9 e R10; RFC-0004 a RFC-0008; PRJ-08 §3; toda tarefa de detector do Plano.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta para acrescentar ou retirar detectores; baixa para trocar o princípio, porque testes, comparação e confiança do relatório dependem dele.
- **Gatilhos:** nenhum para reintroduzir decisão não determinística; um extra de explicação assistida, se pedido, abre ADR próprio sem alterar este.
