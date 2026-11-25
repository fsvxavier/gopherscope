# PRJ-00 — Índice do Projeto

**Projeto GopherScope** · v0.1 (proposta) · 2026-11-22 · Origem: pedido do owner na thread do projeto

`Arch/Projeto/` é a camada de **produto** do acervo GopherScope: o que a ferramenta é, para quem, o que detecta, como se organiza, com o que se integra e como é protegida, testada e operada. O **como** de cada subsistema fica nos RFCs; as decisões, nos ADRs.

## 1. Ordem de leitura

| Leitor | Ordem sugerida |
|---|---|
| Primeira vez no acervo | PRJ-01 → PRJ-03 → PRJ-04 → PRJ-10 |
| Agente que vai implementar | PRJ-04 → PRJ-05 → PRJ-06 → PRJ-08 → ADRs citados na tarefa |
| Quem integra num serviço | PRJ-06 → PRJ-07 → PRJ-09 |
| Segurança e operação | PRJ-07 → PRJ-09 → PRJ-11 |
| Quem quer conferir a pesquisa | PRJ-12 → `Arch/Concorrentes/00_MATRIZ.md` |

## 2. Documentos

| ID | Título | Resumo |
|---|---|---|
| PRJ-01 | Visão e posicionamento | O problema (pprof mostra dados, não diagnósticos), a tese, o público, o que a ferramenta não é e a métrica de sucesso. |
| PRJ-02 | Personas e jornadas | Quem usa (dev de serviço, SRE de plantão, tech lead) e as seis jornadas de referência J1..J6. |
| PRJ-03 | Especificação funcional | Módulos M1..M7 e requisitos `PRJ-03/FR-NNN`, cada um com fase e fonte. |
| PRJ-04 | Domínio: catálogo de problemas | A fonte dos **nomes canônicos**: os 22 problemas `PRJ-04/P-*`, o perfil que revela cada um, o sinal de detecção, a confiança e o mapa sintoma → perfil. |
| PRJ-05 | Arquitetura | Biblioteca Go embutível com núcleo sem framework, pipeline coleta → normalização → detectores → relatório → exportação. |
| PRJ-06 | Integrações com frameworks HTTP | `net/http`, chi, gin, echo, fiber, fasthttp e outros; o que foi verificado em cada um. |
| PRJ-07 | Segurança e privacidade | Por que um endpoint de profiling é sensível e as regras que o protegem. |
| PRJ-08 | Qualidade e testes | Pirâmide de testes, programas-cobaia com defeito plantado, cobertura, gates (incluindo mutation testing, ADR-0019) e documentação obrigatória do código. |
| PRJ-09 | Operação e custo de coleta | Custo de cada perfil, limites de segurança, uso em produção. |
| PRJ-10 | Glossário | Termos de profiling em pt-BR com a chave técnica em inglês; a tradução em linguagem simples usada no relatório está em RFC-0015 §3.2. |
| PRJ-11 | Riscos | Registro único de riscos com gatilho e mitigação. |
| PRJ-12 | Pesquisa: possibilidades técnicas e fontes | O que foi verificado, como e com que confiança; alternativas avaliadas por tema. |

## 3. Como agentes de IA devem usar `Arch/Projeto/`

1. **Leia só o que a tarefa cita.** Uma tarefa aponta seções por ID (`PRJ-04 §3.2`); leia essas seções e os ADRs que elas citam.
2. **Nomes vêm de PRJ-04 e PRJ-10.** Código de problema, tipo de perfil e estado usam o nome canônico. Se o nome não existe, a tarefa está incompleta: registre, não invente.
3. **Fato técnico tem fonte.** Toda afirmação sobre a API do Go ou de uma biblioteca aponta para PRJ-12, que diz como foi verificada. O que não foi verificado aparece como `[não verificado]`.
4. **Critério de aceite é executável.** Sem comando e resultado observável, a tarefa não está pronta (PRJ-08 §6).
5. **Um fato, um lugar.** Para repetir algo, cite o ID e a seção.

## 4. Identificadores e autoridade

| Prefixo | Documento | Registro |
|---|---|---|
| `PRJ-NN` | Projeto | `Arch/_meta/ids.tsv` |
| `PRJ-03/FR-NNN` | requisito funcional | declarado em PRJ-03 §3 |
| `PRJ-04/P-<área>-NN` | problema do catálogo | declarado em PRJ-04 §3 |
| `PRJ-11/R-<área>-NN` | risco | declarado em PRJ-11 |

Autoridade em conflito: `ADR > RFC > DER > Projeto > Plano` (`Arch/README.md`).
