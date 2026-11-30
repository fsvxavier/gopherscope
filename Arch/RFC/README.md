# RFC — desenhos implementáveis do GopherScope

O ADR registra a decisão; o RFC registra **o desenho implementável** de um subsistema: modelo,
contratos, regras numeradas e plano de teste. Tarefas do Plano apontam para seções (`RFC-0004 §5 R3`),
por isso a numeração das seções é estável. Modelo em `TEMPLATE.md`.

**Estado desta linha de base:** todos em `rascunho`, à espera da confirmação dos ADRs pelo owner.

## 1. Índice

| ID | Subsistema | Implementa | Fase |
|---|---|---|---|
| [RFC-0001](RFC-0001-fundacao-do-modulo.md) | Fundação do módulo: layout, API pública, opções e erros | ADR-0001, ADR-0002, ADR-0012, ADR-0013 | F0 |
| [RFC-0002](RFC-0002-coletor-de-perfis.md) | Coletor de perfis: receitas, janelas e retratos | ADR-0006, ADR-0008 | F1 |
| [RFC-0003](RFC-0003-analise-e-atribuicao.md) | Análise: `ProfileView`, quadro do usuário, contrato de detector | ADR-0003, ADR-0004, ADR-0005, ADR-0013 | F0, F1 |
| [RFC-0004](RFC-0004-detectores-de-cpu.md) | Detectores de CPU | ADR-0004, ADR-0005, ADR-0013 | F1 |
| [RFC-0005](RFC-0005-detectores-de-memoria.md) | Detectores de memória | ADR-0004, ADR-0005, ADR-0013 | F1 |
| [RFC-0006](RFC-0006-detectores-de-concorrencia.md) | Detectores de concorrência | ADR-0004, ADR-0005, ADR-0008, ADR-0013 | F1 |
| [RFC-0007](RFC-0007-detectores-de-io-e-integracao.md) | Detectores de I/O e integração | ADR-0004, ADR-0005, ADR-0013 | F1 |
| [RFC-0008](RFC-0008-execution-trace.md) | Execution trace: coleta, gravador de voo e detectores | ADR-0007, ADR-0013 | F3 |
| [RFC-0009](RFC-0009-handler-http-e-adaptadores.md) | Handler HTTP e adaptadores de framework | ADR-0002, ADR-0009, ADR-0011 | F2 |
| [RFC-0010](RFC-0010-relatorio-html.md) | Relatório HTML | ADR-0005, ADR-0009 | F2, F3 |
| [RFC-0011](RFC-0011-exportadores.md) | Exportadores: JSON, CSV, DOCX e PDF | ADR-0010 | F2, F3 |
| [RFC-0012](RFC-0012-seguranca-e-operacao.md) | Segurança e operação em produção | ADR-0006, ADR-0011 | F2, F4 |
| [RFC-0013](RFC-0013-cli-offline.md) | CLI: análise offline e coleta remota | ADR-0001, ADR-0003, ADR-0010, ADR-0017 | F3, F4 |
| [RFC-0014](RFC-0014-integracao-opentelemetry.md) | Integração com OpenTelemetry | ADR-0016, ADR-0002, ADR-0017 | F3 |
| [RFC-0015](RFC-0015-texto-humanizado-dos-problemas.md) | Texto humanizado dos problemas: catálogo, formatação de números e regras de redação | ADR-0004, ADR-0005, ADR-0013 | F0, F1, F2, F3 |
| [RFC-0016](RFC-0016-exemplos-de-uso.md) | Exemplos de uso: forma de `examples/<nome>/`, relatórios gerados e gate no CI | ADR-0020, ADR-0021, ADR-0002, ADR-0011 | F1, F2 |
| [RFC-0017](RFC-0017-dashboards-grafana-e-stack-local.md) | Dashboards do Grafana e stack local de referência para a integração OpenTelemetry | ADR-0026, ADR-0016, ADR-0020, ADR-0022 | F5 |

## 2. Convenções

1. Seções de 1 a 10 sempre presentes e na mesma ordem; a que não se aplica diz "Não se aplica".
2. Regras numeradas `R1, R2, …` em §5 e casos de teste `T1, T2, …` em §9, para citação em tarefa.
3. Limiar de detector aparece numa tabela única ao fim de §5 (ADR-0013).
4. Mudança depois de aceito entra em `### 10.1 Revisões registradas`, com data e motivo; leia essa seção primeiro.
5. O que não foi verificado na pesquisa aparece como `[não verificado: …]` e tem dono em §10.

## 3. Como citar

`RFC-NNNN §S` para seção, `RFC-NNNN §5 Rn` para regra, `RFC-NNNN §9 Tn` para teste.
