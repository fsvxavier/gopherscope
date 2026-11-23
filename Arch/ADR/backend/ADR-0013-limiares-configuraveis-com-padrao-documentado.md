# ADR-0013 — Todo limiar de detector é configurável e tem valor padrão documentado no RFC

- **Status:** 🟡 Proposto (aguarda aceite do owner)
- **Data:** 2026-11-22
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** nenhuma versão anterior (pedido do owner na thread do projeto, 2026-11-22)
- **Referências:** ADR-0004, ADR-0008 · RFCs de detectores (RFC-0004 a RFC-0008) · RFC de análise (RFC-0003) · DER do relatório (DER-02) · PRJ-04, PRJ-11
- **Nota de revisão (2026-11-23, formato):** reescrito no padrão dos ADRs de exemplo enviados pelo owner (decisão numerada, estrutura de pastas quando cabe, consequências neutras). A decisão não muda.

## Contexto

O que é "CPU demais em serialização" depende do serviço: 20% é normal num gateway e grave num serviço de cálculo. Limiar fixo gera falso positivo num caso e falso negativo no outro (PRJ-11/R-DET-01 e R-DET-02).

O produto não guarda histórico (PRJ-01 §5), então o limiar não pode ser relativo ao passado do próprio serviço. E, sem limiar algum, o relatório volta a ser uma lista ordenada, que é o que um visualizador já entrega.

## Decisão

1. **Limiar declarado.** Cada detector declara seus limiares na estrutura `detector.Thresholds`, cada um com nome, unidade e valor padrão; `WithThresholds` substitui os padrões (RFC-0001 §4.1).
2. **Padrão e justificativa no RFC.** O valor padrão e o motivo ficam numa tabela única em §5 do RFC da área (RFC-0004 a RFC-0008). O código lê o padrão de um lugar só, e um teste confere o código contra a tabela.
3. **O relatório mostra a régua.** Cada evidência traz o valor medido **e** o limiar usado (DER-02 §3, campos `value` e `threshold`).
4. **Número mágico proibido.** Nenhuma constante numérica de decisão fica dentro do algoritmo do detector; o lint e a revisão barram.
5. **Configuração validada cedo.** `New` falha com limiar negativo ou fora do domínio (RFC-0001 §5 R1).
6. **Padrões da v0 são hipóteses.** Eles são calibrados com os programas-cobaia e com um serviço de referência antes da v1.0, e a calibração é registrada em §10.1 de cada RFC.
7. **O CLI aceita arquivo de limiares** (`--thresholds`, RFC-0013 §4), para o mesmo ajuste valer na análise offline.
8. **Limiar não substitui silenciamento.** Para um local específico que é conhecido e aceito, a saída é silenciar por código e função, com justificativa (PRJ-03/FR-028), não subir o limiar para todos.

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Limiares fixos | Não servem a serviços de naturezas diferentes. |
| Limiar relativo ao histórico | O produto não guarda histórico. |
| Sem limiar: listar tudo ordenado | Volta a ser um visualizador; não diz o que é problema. |
| Perfis de limiar por tipo de serviço (gateway, cálculo, lote) | Possível depois da calibração; sem dados reais, seriam números inventados. |

## Consequências

- **Positivas:** ajustável ao serviço; quem lê entende por que o problema apareceu; a calibração vira mudança de tabela, não de algoritmo.
- **Negativas / custos:** superfície de configuração maior; padrões ruins na v0 afetam a primeira impressão; a tabela do RFC e o código precisam andar juntos.
- **Neutras:** detectores do usuário declaram limiares pela mesma estrutura.
- **Impacto em outros documentos:** tabela de limiares em §5 de RFC-0004 a RFC-0008; DER-02 §3; RFC-0001 §4.1 e §5 R1; tarefa de calibração na F4 do Plano.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta.
- **Gatilhos:** (a) a calibração da F4 mostrar padrão inadequado; (b) pedidos repetidos pelo mesmo ajuste, sinal de que o padrão está errado.
