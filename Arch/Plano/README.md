# Plano — como a trilha funciona

O Plano transforma o acervo (ADR, RFC, DER, Projeto) numa **fila ordenada de tarefas executáveis
por agente**. Ele não decide nada: cada tarefa aponta para o documento que decide. Na regra de
autoridade o Plano é o último (`ADR > RFC > DER > Projeto > Plano`); se uma tarefa contradiz um
RFC, vale o RFC e a tarefa é corrigida.

## 1. Estrutura

<!-- check-ids:off -->
```
Arch/Plano/
├── README.md                 # este arquivo
├── check_order.py            # validador de linearidade (§7)
├── check_tarefas.py          # arquivo de tarefa por item da fila, consistente (§7, §9)
├── extras.md                 # ideias fora da trilha
└── Backend/
    ├── roadmap.md            # fases, épicos, gates, MARCOS MS-NN, caminho crítico, riscos
    ├── next_steps.md         # índice + esqueleto ordenado de todas as tarefas BE-Fx-NNN
    ├── next_steps/F0.md … F5.md   # blocos completos das tarefas, por fase
    └── Tarefas/F0 … F5/BE-Fx-NNN.md # roteiro passo a passo por tarefa (§9); um arquivo por tarefa desde a linha de base
```
<!-- check-ids:on -->

Links: [roadmap](Backend/roadmap.md) · [fila](Backend/next_steps.md) · [extras](extras.md).

## 2. Trilha, fases e marcos

- **Uma trilha**, `Backend` (`BE-Fx-NNN`): a biblioteca Go inteira, inclusive a página HTML, que é gerada no servidor (ADR-0009, ADR-0014). O nome da pasta e o prefixo seguem o modelo de origem para os validadores funcionarem sem mudança.
- **Seis fases:** F0 Fundação · F1 Coleta e detectores · F2 HTTP e relatório · F3 Exportação, trace, CLI e OpenTelemetry · F4 Maturidade · F5 Dashboards e v1.0.
- **Marcos `MS-NN`** são versões publicadas, declaradas **somente** na tabela de `Backend/roadmap.md` §5.
- **Fora da trilha:** `extras.md`. Nenhuma tarefa depende deles.

## 3. Modelo de tarefa

Todas as tarefas seguem o modelo de `AGENTS.md` §4, com exatamente estes rótulos, nesta ordem:
`Depende de`, `Marco`, `Referências`, `Objetivo`, `Arquivos`, `Especificação`,
`Critérios de aceite`, `Testes`, `Fora de escopo`, `Estimativa`.

- **Cabeçalho** `### BE-Fx-NNN — <verbo no infinitivo + resultado>`; numeração contínua por fase, a partir de `001`.
- **Depende de:** IDs anteriores da trilha. `—` quando não há.
- **Marco:** só na tarefa que fecha o marco.
- **Referências:** ID e seção (`RFC-0004 §5 R3`). Nunca o documento inteiro quando uma seção basta.
- **Arquivos:** caminhos exatos a criar ou alterar, relativos à raiz do repositório.
- **Critérios de aceite:** verificáveis por comando e resultado (PRJ-08 §6).
- **Estimativa:** pessoa-dia (`pd`), entre 0,5 e 3. Tarefa maior é dividida.

## 4. Regra de linearidade

`Depende de` só cita tarefa anterior. `check_order.py` falha se alguma dependência aponta para frente, para tarefa inexistente ou para marco não declarado.

## 5. Como uma tarefa é executada

`AGENTS.md` §1 (pegar a tarefa), §2 (Definition of Done) e §3 (proibições). Ao concluir, acrescente a linha em `PLANO_STATUS.md` na raiz.

## 6. Autoridade dentro do Plano

`roadmap.md` (marcos) > `next_steps.md` (esqueleto) > `next_steps/F<n>.md` (bloco) > `Tarefas/…` (roteiro). Divergência é bug do acervo e se corrige no de maior autoridade primeiro.

## 7. Validador

```bash
python3 Arch/Plano/check_order.py Arch/Plano/Backend     # nenhuma dependência para frente
python3 Arch/Plano/check_tarefas.py Arch/Plano/Backend   # cada tarefa da fila tem o seu arquivo em Tarefas/, consistente
```

<!-- check-ids:off -->
Saídas de falha: `BE-F1-014 depende de BE-F1-020 (posterior)`, `… (inexistente)`, `… (marco não declarado)`, `… (formato inválido)`.
<!-- check-ids:on -->

## 8. Mudança no Plano

Tarefa nova entra no fim da fase, com o próximo número; não se renumera tarefa existente. Exceção (decisão do owner de 2026-11-30): se a fase termina numa tarefa de publicação ou de fechamento de marco, a tarefa nova entra logo antes dela, ainda com o próximo número, e a tarefa de publicação passa a depender da nova (precedentes: BE-F2-011 a BE-F2-013 antes da BE-F2-010; BE-F5-012 a BE-F5-014 antes da BE-F5-011). Mudança de escopo de tarefa já concluída vira tarefa nova. Toda mudança mantém `next_steps.md` e o arquivo de fase iguais.

## 9. Roteiros por tarefa (`Tarefas/`)

`next_steps/F<n>.md` diz **o que** a tarefa entrega e em que ordem. `Backend/Tarefas/F<n>/<ID>.md` diz **como** executá-la, em passos marcáveis, para um agente que lê só aquele arquivo e os documentos citados em "Lê antes". Há um arquivo por tarefa da fila. Os dois descrevem a mesma tarefa: ID, título, dependências e marco são os da fila; se divergirem, vale a fila (§6) e o arquivo de `Tarefas/` é corrigido. Nenhum passo pode exigir algo fora do que a fila e as referências definem: lacuna vira linha `> **Lacuna:**` no arquivo, nunca invenção.

Cada componente passa por um ciclo TDD: teste que falha, rodar e ver falhar, implementar a assinatura, rodar e ver passar, commit. Passo de teste traz o nome do teste e as asserções, com os valores do RFC; passo de código traz a assinatura exata, o arquivo e os valores que o RFC fixa; passo de verificação traz o comando e a saída esperada. **Todo comando `go test` leva `-race -timeout 30s`**; a única exceção é a medição de desempenho por benchmark.

Campos obrigatórios de cada arquivo: cabeçalho `### <ID> — <título igual ao da fila>`; `> **Status:**`; `**Para agentes executores:**`; `- **Depende de:**`; `- **Marco:**`; `- **Requisitos:**`; `- **Lê antes:**`; `- **Motivo:**`; `- **Arquivos:**`; `- **Interfaces:**` (Consome e Produz, com os mesmos nomes entre tarefas); `- **Foco de revisão:**`; os passos `- [ ] Passo N`; `**Verificação:**`; `**Aceite:**`; `**Fora de escopo:**`; `**Estimativa:**`.

Ao concluir, o executor marca `[x]` nos passos e troca a linha de status, sem apagar o texto. Como os ADRs desta linha de base ainda estão propostos, um ADR recusado ou alterado obriga a corrigir os arquivos de tarefa afetados antes de executá-los.

Validador: `python3 Arch/Plano/check_tarefas.py Arch/Plano/Backend` confere que cada tarefa da fila tem o seu arquivo, com o mesmo cabeçalho, as mesmas dependências, os campos obrigatórios e ao menos um ciclo TDD.
