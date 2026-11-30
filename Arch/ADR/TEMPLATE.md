# ADR-NNNN — <título: a decisão em uma frase>

<!-- Arquivo: Arch/ADR/backend/ADR-NNNN-<slug>.md
     Registre o ID em Arch/_meta/ids.tsv. ADR aceito é imutável: mudança de decisão gera novo ADR
     que substitui este e cita os dois; esclarecimento que não muda a decisão entra como nota de
     revisão no cabeçalho. Formato: o dos ADRs de exemplo enviados pelo owner em 2026-11-23.
     Remova estes comentários no ADR final. -->

- **Status:** 🟡 Proposto | ✅ Aceito | ♻️ Substituído por ADR-NNNN | ⛔ Descontinuado
- **Data:** AAAA-MM-DD
- **Decisores:** Owner (Fabricio) · <outros papéis>
- **Origem:** <de onde veio a decisão: pedido do owner, pesquisa (PRJ-12), incidente, ADR do projeto de origem>
- **Referências:** <ADR-NNNN, … · RFC de <tema> (RFC-NNNN) · DER-NN · PRJ-NN; só IDs existentes>
- **Nota de revisão (AAAA-MM-DD, <assunto>):** <o que foi esclarecido ou acrescentado>. A decisão não muda.

## Contexto

<Que problema ou força leva à decisão. Fatos, restrições e números, com a fonte (PRJ-12 §2 Vn
para fato verificado). Sem histórico além do necessário para entender a decisão.>

## Decisão

1. **<Nome curto do item>.** <A decisão, no imperativo, já na forma final: o que fica obrigatório
   e o que fica proibido, com o ponteiro para a regra do RFC (RFC-NNNN §5 Rn).>
2. **<Outro item>.** <…>

## Estrutura de pastas

<Só quando a decisão desenha uma árvore. Uma frase dizendo quais itens da decisão a árvore mostra.>

```
gopherscope/
├── <pasta>/                       # <o que é> (§n)
└── <arquivo>                      # <o que é>
```

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| <opção> | <motivo objetivo> |

## Consequências

- **Positivas:** <o que fica melhor>
- **Negativas / custos:** <o que fica pior ou mais caro>
- **Neutras:** <o que não muda, quando vale dizer>
- **Impacto em outros documentos:** <RFC, DER, PRJ e tarefas que derivam daqui>

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta | média | baixa — <por quê>
- **Gatilhos:** (a) <evento mensurável que obriga a reabrir a decisão num novo ADR>; (b) <…>
