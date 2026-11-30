# ADR-0021 — Exemplos: um de sucesso (`healthy`) e um por problema detectável por pprof, cada um com o relatório do problema e o relatório corrigido

- **Status:** ✅ Aceito (owner, 2026-11-26)
- **Data:** 2026-11-26
- **Decisores:** Owner (Fabricio) · Tech Lead (agente de análise)
- **Origem:** pedido do owner em 2026-11-26: "devem ter exemplos de sucesso e exemplos de problemas que podem ser encontrados com pprof, com relatório". A granularidade "um por problema" foi escolhida pelo owner na mesma data.
- **Nota de revisão (2026-11-27, ADR-0023):** a parte do item 5 sobre o driver de `database/sql` escrito no próprio exemplo foi substituída por ADR-0023: o driver simulado vem do wrapper `pkg/sqltest`. Os demais itens não mudam.
- **Referências:** ADR-0020 (item 8 substituído por este) · ADR-0005 · ADR-0011 · ADR-0017 · RFC de exemplos de uso (RFC-0016) · RFC-0003 · RFC-0004 · RFC-0005 · RFC-0006 · RFC-0007 · PRJ-04 §3 · PRJ-05 §3 · PRJ-08 §3

## Contexto

ADR-0020 item 8 previa quatro exemplos de problema, um por área (`defect-cpu`, `defect-mem`, `defect-conc`, `defect-io`), e nenhum exemplo que mostrasse um serviço saudável. O owner quer as duas coisas visíveis em `examples/`:

- **o sucesso:** um serviço sem defeito, e o relatório dele sem nenhum problema. Isso mostra que a ferramenta não inventa alarme;
- **cada problema que o pprof permite encontrar:** o código que causa o problema, o relatório que o aponta e o relatório depois da correção.

PRJ-04 §3 lista 22 códigos. Três precisam de execution trace, que só chega na F3 (RFC-0008): `conc.low_parallelism`, `rt.gc_latency` e `rt.sched_latency`. Os outros 19 vêm de perfis do pprof e têm detector na F1 (BE-F1-005 a BE-F1-014). Cada detector já nasce com um programa-cobaia que dispara e uma versão corrigida que não dispara (PRJ-08 §3), então o defeito de cada exemplo já existe em forma de teste.

## Decisão

1. **Exemplo de sucesso.** `examples/healthy/` é um serviço sem defeito plantado, sob carga sintética, com coleta completa (`cpu`, `heap`, `allocs`, `goroutine`, `block`, `mutex`). O relatório tem `findings` vazio e traz perfis e tabelas de topo. O teste do exemplo falha se algum problema aparecer, porque isso seria falso positivo (RFC-0016 §5 R4).
2. **Um exemplo por problema detectável por pprof.** Cada um dos 19 códigos de PRJ-04 §3.1 a §3.4 com perfil de pprof ganha `examples/problem-<código>/`. O `<código>` troca `.` e `_` por `-`: `cpu.hot_path` vira `problem-cpu-hot-path`. Lista fechada nesta linha de base:

   | Área | Exemplos |
   |---|---|
   | CPU | `problem-cpu-hot-path`, `problem-cpu-serialization`, `problem-cpu-regex-compile`, `problem-cpu-gc-pressure`, `problem-cpu-logging`, `problem-cpu-busy-loop` |
   | Memória | `problem-mem-leak`, `problem-mem-alloc-churn`, `problem-mem-read-all`, `problem-mem-heap-escape`, `problem-mem-string-concat` |
   | Concorrência | `problem-conc-goroutine-leak`, `problem-conc-deadlock`, `problem-conc-mutex-contention`, `problem-conc-channel-block`, `problem-conc-thread-creation` |
   | I/O e integração | `problem-io-slow-external-call`, `problem-io-conn-pool-starvation`, `problem-io-n-plus-one` |

   Os três códigos de trace (`conc.low_parallelism`, `rt.gc_latency`, `rt.sched_latency`) ganham exemplo na F3, junto com RFC-0008, seguindo esta mesma forma.
3. **Problema e correção no mesmo exemplo.** Cada `problem-*` roda em dois modos. O padrão reproduz o defeito. `-fixed` roda a versão corrigida. A pasta traz:
   - `output/`, com o relatório do problema;
   - `output-fixed/`, com o relatório corrigido, onde o código do exemplo não aparece;
   - no `README.md`: o sintoma, o trecho que causa o problema, o problema que o relatório aponta (código, função, arquivo e linha) e o diff da correção.

   O exemplo mostra um defeito só. Outro código que dispare junto fica no relatório e é explicado no README, nunca escondido (PRJ-04 §6).
4. **O defeito é o do programa-cobaia.** O código de cada `problem-*` reproduz o defeito do programa-cobaia do detector, em `internal/testprog/`, copiado para o pacote `main` do exemplo. Um módulo não importa `internal/` de outro, e o pacote `main` evita a autoexclusão (RFC-0016 I4, RFC-0003 §5 R7). Se o cobaia mudar, o exemplo muda na mesma tarefa.
5. **Infraestrutura simulada só com a biblioteca padrão.** Os exemplos de I/O simulam banco e serviço externo com servidor local (`net/http/httptest`) e driver de `database/sql` em memória, escrito no próprio exemplo. Nenhum driver, cliente ou SDK de terceiro entra em `examples/`. A regra 6 de PRJ-05 §3 (ADR-0017 item 11) vale para a biblioteca e seus satélites. Os exemplos representam o código do usuário, e o teste de arquitetura não aplica a regra 6 a `examples/`. As regras de dependência proibida (ADR-0018) continuam valendo lá.
6. **Quando nascem.** Os exemplos dependem da API de topo (BE-F1-015) e de todos os detectores da F1. Por isso nascem depois deles, em duas tarefas: BE-F1-017 (infraestrutura, `library`, `analyze-offline`, `healthy` e os 11 exemplos de CPU e memória) e BE-F1-018 (os 8 de concorrência e I/O). Nascer junto com cada detector exigiria a infraestrutura de exemplos antes da BE-F1-005, mas o exemplo precisa de `New` e `Run`, que só existem na BE-F1-015. Isso seria dependência para frente (`AGENTS.md` §3).
7. **Substitui ADR-0020 item 8, linhas `defect-*`.** O resto de ADR-0020 vale sem mudança: pasta, módulo próprio, conteúdo, relatório gerado, comandos verificados, interface de servidor e gate.

## Estrutura de pastas

A árvore mostra os itens 1 a 3.

```
examples/
├── healthy/                         # sucesso: relatório sem problemas (item 1)
│   └── output/report.json …
└── problem-cpu-hot-path/            # um por código de PRJ-04 §3.1–§3.4 (item 2)
    ├── main.go                      # defeito no pacote main; -fixed roda a versão corrigida (itens 3, 4)
    ├── README.md                    # sintoma, trecho, problema no relatório, diff da correção
    ├── output/                      # relatório com o problema
    └── output-fixed/                # relatório depois da correção, sem o código
```

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Um exemplo por área, com todos os defeitos da área juntos | Os defeitos se misturam no relatório e fica difícil ligar cada problema ao seu código. O owner escolheu um por problema. |
| Pares separados `problem-x` e `success-x` | Duplica o programa para mudar poucas linhas. A flag `-fixed` no mesmo exemplo mostra o diff da correção lado a lado. |
| Exemplo nascendo junto com cada detector (BE-F1-005 a BE-F1-014) | Exigiria a API de topo e a infraestrutura de exemplos antes de existirem, o que é dependência para frente. |
| Exemplos de I/O com banco real em contêiner | Traz binário externo e rede para o CI. O `httptest` e o driver em memória reproduzem o sinal que o pprof vê, que são goroutines paradas no ponto de espera. |

## Consequências

- **Positivas:**
  - cada problema do catálogo tem uma página de exemplo com causa, relatório e correção;
  - `healthy` prova a ausência de falso positivo num serviço comum.
- **Negativas / custos:**
  - são 23 módulos de exemplo até a F1, mais 7 de servidor na F2;
  - `make examples` fica mais lento, então a janela de coleta de cada cenário é de no máximo 2 s (RFC-0016 R4);
  - o código dos exemplos fica duplicado do dos programas-cobaia.
- **Neutras:** a API, os detectores e os exemplos de servidor da F2 não mudam.
- **Impacto em outros documentos:**
  - ADR-0020 ganha nota de revisão apontando para este ADR;
  - RFC-0016 §2, §3, §5 R1, R4, R5 e §9;
  - Plano: BE-F1-017 é reescrita, BE-F1-018 é nova e BE-F2-001 passa a depender da BE-F1-018; totais de `next_steps.md`, `roadmap.md`, `PRD.md` e `README.md`;
  - teste de arquitetura: a regra 6 não se aplica a `examples/` (item 5).

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta. Exemplos não são API pública.
- **Gatilhos:**
  - (a) `make examples` passa de 5 minutos no CI: dividir em jobs por área;
  - (b) um código novo entra em PRJ-04 §3: ganha exemplo na tarefa do detector, se a infraestrutura já existir;
  - (c) o exemplo de um problema dispara outro código de forma persistente: rever o defeito plantado ou o limiar do detector (ADR-0013).
