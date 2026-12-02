# PRD — Product Requirements Document do GopherScope

[English](PRD.md) · [Português (Brasil)](PRD.pt-BR.md) · [Español](PRD.es-ES.md)

**Versão:** 0.1 (proposta) · **Data:** 2026-11-22 · **Dono:** owner do projeto

Este PRD reúne num só lugar o que o produto é, para quem, o que precisa fazer e como se mede o
sucesso. É uma **síntese**: cada seção aponta para o documento de origem do acervo, que é quem
manda. Se este texto e a fonte divergirem, vale a fonte, pela regra
`ADR > RFC > DER > Projeto > Plano`; registre a divergência como bug do acervo.

Caminhos entre crases (`Arch/...`) são relativos à raiz do repositório. O documento irmão é `Architecture.pt-BR.md`.

---

## 1. Resumo

| Item | Definição | Fonte |
|---|---|---|
| Produto | biblioteca Go embutível que diagnostica problemas de desempenho a partir dos perfis do pprof | ADR-0001; PRJ-01 §2 |
| Tese | lê os perfis do próprio processo e devolve uma lista de problemas, cada um com a função e a linha do código do usuário, a evidência e a correção sugerida | PRJ-01 §2 |
| Público | times que mantêm serviços HTTP em Go | PRJ-01 §3; PRJ-02 §1 |
| Entradas | handler HTTP embutido, API Go e CLI offline | PRJ-03 §1 |
| Saídas | página HTML, JSON, CSV, DOCX e PDF | PRJ-03 §3.4, §3.5 |
| O que não é | profiling contínuo, tracing distribuído, corretor de código | PRJ-01 §5 |

## 2. Problema

O `pprof` entrega dados; transformar esses dados em diagnóstico exige saber qual perfil coletar,
como ler os números e quais funções do runtime são sintoma de quê. Esse conhecimento é raro e some
na hora do incidente. As ferramentas existentes ou só mostram os dados, ou exigem infraestrutura
ou contrato. Fonte: PRJ-01 §1; `Arch/Concorrentes/00_MATRIZ.md`.

## 3. Objetivos e não-objetivos

### 3.1 Objetivos de produto

1. Detectar os 22 problemas do catálogo e apontar função e linha do código do usuário (PRJ-04 §3; ADR-0005).
2. Cobrir todos os perfis do runtime: CPU, heap nas quatro visões, `allocs`, `goroutine`, `goroutineleak`, `block`, `mutex`, `threadcreate` e trace (PRJ-04 §1).
3. Integrar em uma linha com `net/http`, chi, gin, echo, fiber e fasthttp (PRJ-06 §2).
4. Mostrar o resultado numa página HTML autocontida e exportar em CSV, DOCX e PDF (ADR-0009, ADR-0010).
5. Ser seguro sem configuração: fechado por padrão, com limites de uso (ADR-0011; PRJ-07).

### 3.2 Não-objetivos

- Armazenar histórico ou série temporal de perfis.
- Medir latência de uma requisição entre serviços.
- Diagnosticar o que está fora do processo (rede, banco, disco), além de mostrar que o processo espera.
- Usar IA no caminho de decisão (ADR-0004).
- Depender de binário externo (ADR-0003, ADR-0010).

## 4. Usuários

| Persona | O que quer | Fonte |
|---|---|---|
| Dev de serviço | saber onde está o gargalo sem aprender a ler flame graph | PRJ-02 §1 |
| SRE de plantão | diagnóstico rápido e arquivo para o incidente | PRJ-02 §1 |
| Tech lead | relatório comparável entre versões | PRJ-02 §1 |
| Integrador | montar em qualquer framework e proteger o endpoint | PRJ-02 §1 |

## 5. Modelo de produto

### 5.1 Um pipeline, três entradas

Coleta → normalização → detectores → relatório → exportação. As três entradas (handler, API Go, CLI) produzem o mesmo `Report` (PRJ-03 §1; DER-02).

### 5.2 Do sintoma à receita

A pessoa escolhe o sintoma, não o perfil: CPU alta, memória subindo, latência com CPU baixa, pausas de GC, goroutines crescendo, serviço travado, ou diagnóstico completo (PRJ-04 §4).

### 5.3 Severidade e confiança

Todo problema traz as duas. Confiança `high` é prova; `medium` e `low` pedem confirmação, e o guia do problema diz como (PRJ-04 §2).

## 6. Requisitos funcionais

Os requisitos completos estão em PRJ-03 §3. Por módulo:

| Módulo | O essencial | Requisitos |
|---|---|---|
| M1 Coleta | todos os perfis, janela configurável, modo delta, uma sessão por vez, `block` e `mutex` só na janela | PRJ-03/FR-001 a FR-010 |
| M2 Detectores | 22 problemas, atribuição ao quadro do usuário, limiares configuráveis | PRJ-03/FR-020 a FR-028 |
| M3 HTTP | um `http.Handler`, adaptadores, sessão assíncrona, prefixo configurável | PRJ-03/FR-030 a FR-034 |
| M4 Relatório | página autocontida, resumo primeiro, flame graph, dois idiomas, comparação, texto humanizado de cada problema (RFC-0015) | PRJ-03/FR-040 a FR-047 |
| M5 Exportação | JSON, CSV, DOCX, PDF | PRJ-03/FR-050 a FR-053 |
| M6 Trace | janela curta, gravador de voo, três detectores | PRJ-03/FR-055 a FR-057 |
| M7 CLI e operação | análise offline, coleta remota, autorização, limites, auditoria, disparo automático | PRJ-03/FR-060 a FR-073 |
| M8 OpenTelemetry | módulo separado, só a API do OTel; spans, métricas e logs dos achados; correlação com o trace por rótulos de pprof e, na F5, pelas métricas e pelos logs; seis dashboards do Grafana e uma stack local (ADR-0026) | PRJ-03/FR-080 a FR-084 |

## 7. Jornadas de referência

J1 API lenta com CPU alta · J2 memória subindo até OOM · J3 latência alta com CPU baixa · J4 serviço travado · J5 relatório para o incidente · J6 análise offline (PRJ-02 §2).

## 8. Requisitos não funcionais

| Tema | Requisito | Fonte |
|---|---|---|
| Custo parado | nenhuma goroutine e nenhuma amostragem extra sem sessão ativa | PRJ-09 §1 |
| Custo em sessão | limitado à janela; perfis caros com aviso | PRJ-09 §2 |
| Dependências | módulo raiz com duas dependências externas | PRJ-05 §3 |
| Versão do Go | mínimo 1.26 | ADR-0012 |
| Qualidade | `-race` em todo teste; cobertura de 98% | PRJ-08 §2 |
| Determinismo | os mesmos perfis geram o mesmo relatório | ADR-0004 |

## 9. Regras de domínio que o produto nunca quebra

1. Nenhum problema sem local e sem evidência numérica.
2. Vazamento só por comparação entre retratos ou pelo perfil `goroutineleak`.
3. O perfil `mutex` aponta o `Unlock`, e o relatório diz isso.
4. Perfil colhido em aquecimento rebaixa a confiança dos detectores de regime.

Fonte: PRJ-04 §6.

## 10. Posicionamento

Diagnóstico embutido: entre o visualizador que não conclui nada e a plataforma que exige infraestrutura ou contrato. Convive com as plataformas de profiling contínuo em vez de competir com elas. Fonte: `Arch/Concorrentes/99_IMPLICACOES.md` §1.

## 11. Fases e marcos de entrega

| Fase | Entrega | Marco |
|---|---|---|
| F0 Fundação | base testável | — |
| F1 Coleta e detectores | diagnóstico pela API Go | MS-01, v0.1.0 |
| F2 HTTP e relatório | página em todos os frameworks | MS-02, v0.2.0 |
| F3 Exportação, trace, CLI e OpenTelemetry | CSV, DOCX, PDF, trace, CLI, OpenTelemetry | MS-03, v0.3.0 |
| F4 Maturidade | comparação, extensão, disparo automático, coleta remota, custo medido, calibração, matriz de versões do Go, API e esquema congelados | — (API congelada, sem tag) |
| F5 Dashboards e v1.0 | achado ligado ao trace, evidência como métrica, stack local de observabilidade, demonstração dos 22 códigos, dashboards do Grafana, investigação do p99 do trace, exemplos dos três códigos de trace, local de `rt.sched_latency` corrigido na raiz, p99 de `rt.sched_latency` só com as esperas do programa, publicação | MS-04, v1.0.0 (em andamento) |

74 tarefas, 133,5 pessoas-dia estimadas. Em 2026-12-01, 70 das 74 tarefas estão concluídas: todas as de F0 a F4 e 10 das 14 de F5. As abertas são BE-F5-009 (com o PR aberto), BE-F5-010, BE-F5-014 e BE-F5-011, que publica a v1.0.0. Fonte: `Arch/Plano/Backend/next_steps.md` (cabeçalho), `Arch/Plano/Backend/roadmap.md` §2, §5 e `PLANO_STATUS.md`.

## 12. Métricas de sucesso

Todo defeito plantado é encontrado na linha certa; nenhum problema grave num serviço saudável de referência; menos de dois minutos da página ao relatório; uma importação e uma linha para adotar. São hipóteses a confirmar. Fonte: PRJ-01 §6.

## 13. Riscos principais

Falso positivo (PRJ-11/R-DET-01), nomes do runtime que mudam entre versões do Go (R-DET-03), leitor de trace experimental (R-DEP-01), endpoint exposto (R-SEG-01) e a coleta piorar o incidente (R-OPE-01). Registro completo em PRJ-11.

## 14. Onde está o detalhe

| Tema | Documento |
|---|---|
| O que detecta | PRJ-04 |
| Como detecta | RFC-0004 a RFC-0008 |
| Como integra | PRJ-06; RFC-0009 |
| Como exporta | RFC-0011 |
| Segurança | PRJ-07; RFC-0012 |
| O que foi pesquisado | PRJ-12 |
| Como corrigir cada problema | `Arch/Runbooks/README.md` |
