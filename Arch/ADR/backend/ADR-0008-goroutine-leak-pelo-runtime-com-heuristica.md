# ADR-0008 — Goroutine leak: perfil `goroutineleak` do runtime quando existe, heurística de crescimento quando não

- **Status:** 🟡 Proposto (aguarda aceite do owner)
- **Data:** 2026-11-22
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** nenhuma versão anterior (pedido do owner na thread do projeto, 2026-11-22)
- **Referências:** ADR-0004, ADR-0006, ADR-0012, ADR-0013 · RFC de detectores de concorrência (RFC-0006) · PRJ-04, PRJ-09, PRJ-12 · CMP-03
- **Nota de revisão (2026-11-23, formato):** reescrito no padrão dos ADRs de exemplo enviados pelo owner (decisão numerada, estrutura de pastas quando cabe, consequências neutras). A decisão não muda.

## Contexto

O Go 1.27 traz o perfil `goroutineleak`, que prova o vazamento pelo coletor de lixo: uma goroutine bloqueada num primitivo de concorrência que nenhuma goroutine viva alcança nunca vai acordar. O perfil quase não tem falso positivo, mas tem falsos negativos documentados: não vê bloqueio em I/O nem primitivo alcançável por variável global, e o custo no pior caso é quadrático (PRJ-12 §2 V4). No Go 1.26 o perfil só existe com `GOEXPERIMENT=goroutineleakprofile`.

A técnica clássica, usada em produção pelo LeakProf (CMP-03), agrupa goroutines bloqueadas pelo local e aplica um limiar. Ela vê vazamento por I/O sem timeout, o caso mais comum em API, mas admite falso positivo em pool de workers que cresce por desenho.

## Decisão

1. **Duas fontes para o mesmo código.** O detector `conc.goroutine_leak` combina o perfil do runtime e a heurística de crescimento (RFC-0006 §5 R1 e R2).
2. **Fonte 1, prova do runtime.** Se `pprof.Lookup("goroutineleak")` não é nulo, a sessão coleta o perfil; cada pilha presente vira um problema com a contagem como evidência e confiança `high` (RFC-0006 §5 R1).
3. **Fonte 2, crescimento entre retratos.** Sempre roda: dois retratos de `goroutine`, agrupamento por pilha idêntica, e problema com confiança `medium` para o grupo cuja contagem cresce acima de `leak_min_growth` (RFC-0006 §5 R2). Um retrato só nunca afirma vazamento (PRJ-04 §6).
4. **Fusão pelo local.** Resultados das duas fontes para o mesmo local são fundidos, somando as evidências e mantendo a maior confiança (RFC-0003 §5 R9).
5. **Presença testada em tempo de execução.** A existência do perfil é testada com `pprof.Lookup`, sem build tag, para o mesmo binário funcionar no Go 1.26 com e sem o experimento e no 1.27 (ADR-0012).
6. **`goroutineleak` é o último passo da coleta,** por ser o mais caro (RFC-0002 §5 R6).
7. **O limite é dito no relatório.** Quando só a heurística rodou, o problema informa que a prova do runtime não estava disponível; quando só o runtime rodou sem achado, o relatório lembra que bloqueio em I/O não é visto por ele.

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Só o perfil do runtime | Não funciona no Go 1.26 sem experimento; não vê vazamento por I/O sem timeout, o caso mais comum em API. |
| Só a heurística | Abre mão de uma prova de alta confiança que o runtime já dá. |
| `go.uber.org/goleak` | É para teste, não para processo em produção. |
| Build tag por versão do Go | Exige binário diferente por versão e não cobre o experimento do 1.26. |

## Consequências

- **Positivas:** melhor confiança disponível em cada versão do Go; cobre vazamento por channel e por I/O; a confiança do problema diz à pessoa quanto acreditar.
- **Negativas / custos:** dois caminhos para testar e manter; a heurística tem falso positivo em pool que cresce por desenho, mitigado por limiar e silenciamento (PRJ-03/FR-028); o perfil do runtime tem custo alto em processo com muitas goroutines.
- **Neutras:** o agrupamento por local com limiar é a mesma ideia validada em produção por terceiros (CMP-03); o filtro de espera com temporizador vem de lá.
- **Impacto em outros documentos:** RFC-0006 §5 R1 e R2; RFC-0002 §5 R3 e R6; PRJ-09 §2 (custo); guia `goroutine-leak` em `Arch/Runbooks/Backend/`; tarefa do detector na F1 do Plano.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta — as duas fontes ficam atrás do mesmo código de problema.
- **Gatilhos:** (a) mudança de comportamento ou de nome do perfil `goroutineleak` em versão futura do Go; (b) o perfil passar a cobrir bloqueio em I/O, o que tornaria a heurística redundante; (c) Go 1.26 sair do suporte.
