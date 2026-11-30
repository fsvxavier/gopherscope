# PRJ-02 — Personas e jornadas

**Projeto GopherScope** · v0.1 (proposta) · 2026-11-22 · Origem: pedido do owner na thread do projeto

## 1. Personas

| Persona | Quem é | O que quer |
|---|---|---|
| **Dev de serviço** | mantém uma API em Go; conhece `pprof` de nome | saber onde está o gargalo sem aprender a ler flame graph |
| **SRE de plantão** | recebe o alerta de CPU, memória ou latência | um diagnóstico rápido e um arquivo para anexar ao incidente |
| **Tech lead** | revisa desempenho antes de um lançamento | um relatório comparável entre versões, para PR e para a gestão |
| **Integrador** | adiciona a biblioteca ao serviço | montar em qualquer framework e proteger o endpoint |

## 2. Jornadas de referência

| ID | Jornada | Persona | Resultado esperado |
|---|---|---|---|
| J1 | **API lenta com CPU alta.** Abre a página, escolhe "Diagnóstico completo", espera a janela de coleta | Dev | lista com a função quente e a linha, e a sugestão de correção |
| J2 | **Memória subindo até OOM.** Pede análise de vazamento; a ferramenta tira dois retratos de heap com intervalo e compara | SRE | os pontos de alocação que cresceram entre os retratos |
| J3 | **Latência alta com CPU baixa.** Pede análise de concorrência; a ferramenta liga `block` e `mutex` só durante a janela | Dev | o lock disputado ou o channel que trava, com a linha |
| J4 | **Serviço travado.** Pede o retrato de goroutines | SRE | grupos de goroutines paradas na mesma linha, com o estado e há quanto tempo |
| J5 | **Relatório para o incidente.** Exporta o resultado | SRE, Tech lead | arquivo PDF ou DOCX com o mesmo conteúdo da página, e CSV dos problemas |
| J6 | **Análise offline.** Recebe arquivos `.pprof` de produção e roda o CLI | Tech lead | o mesmo relatório, sem tocar no serviço |

## 3. Regras que vinculam a interface

1. O relatório abre pelo **resumo**: quantos problemas por severidade e os três mais graves. Os detalhes vêm depois.
2. Todo problema mostra **função, arquivo e linha** do código do usuário, não a função do runtime onde a amostra caiu (ADR-0005).
3. Todo problema mostra **a evidência** (o número que disparou a regra) e **a confiança** (PRJ-04 §2).
4. A página avisa o custo antes de coletar perfis caros (PRJ-09 §2).
5. O texto do relatório é em pt-BR e en-US, escolhido por parâmetro; códigos de problema ficam em inglês (PRJ-03/FR-045).
