# ADR-0006 — Coleta in-process pelo `runtime/pprof`, uma sessão por vez, com `block` e `mutex` ligados só na janela

- **Status:** 🟡 Proposto (aguarda aceite do owner)
- **Data:** 2026-11-22
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** nenhuma versão anterior (pedido do owner na thread do projeto, 2026-11-22)
- **Referências:** ADR-0001, ADR-0007, ADR-0008, ADR-0011 · RFC do coletor de perfis (RFC-0002) · RFC de segurança e operação (RFC-0012) · PRJ-09, PRJ-12
- **Nota de revisão (2026-11-23, formato):** reescrito no padrão dos ADRs de exemplo enviados pelo owner (decisão numerada, estrutura de pastas quando cabe, consequências neutras). A decisão não muda.

## Contexto

O runtime aceita um único perfil de CPU ativo; a segunda chamada de `StartCPUProfile` devolve erro (PRJ-12 §2 V1). `block` e `mutex` vêm desligados e têm custo enquanto ligados (PRJ-12 §2 V5). `heap` e `allocs` são o mesmo dado com visão padrão diferente, controlado por `runtime.MemProfileRate` (PRJ-12 §2 V2). A recomendação oficial é coletar um perfil por vez em produção (PRJ-12 §2 V11).

Depender do `/debug/pprof` do framework exigiria que ele estivesse montado e alcançável por HTTP a partir do próprio processo, e tiraria da ferramenta o controle das taxas de amostragem.

## Decisão

1. **Direto no runtime.** A coleta chama `runtime/pprof` no processo: `StartCPUProfile` e `StopCPUProfile` para CPU, `pprof.Lookup(nome).WriteTo(buf, 0)` para os demais (RFC-0002 §5 R1 a R3). Não usa HTTP nem o `/debug/pprof` do framework.
2. **Uma sessão por vez.** Só uma sessão de coleta roda no processo; a segunda recebe erro de ocupado, que o HTTP traduz para `409` (RFC-0012 §5 R4).
3. **`block` e `mutex` só na janela.** Antes da janela a sessão lê a taxa atual de `mutex` com `runtime.SetMutexProfileFraction(-1)`, liga a taxa da receita só se a atual for zero e, ao terminar ou ser cancelada, restaura o que encontrou (RFC-0002 §5 R4). Taxa já ligada pela aplicação é respeitada, nunca reduzida.
4. **`runtime.MemProfileRate` nunca é alterado.** O perfil de heap usa a taxa que o processo já tem (PRJ-12 §2 V2).
5. **CPU ocupada não derruba a sessão.** Se já houver perfil de CPU ativo iniciado por outro código, o passo de CPU vira `Skipped` com o motivo, e a sessão segue com os demais perfis (RFC-0002 §5 R1).
6. **Receitas por sintoma.** A coleta é descrita por uma `Recipe` (quais perfis, janela, par de retratos); `collector.Named` devolve as receitas de PRJ-04 §4, com janela padrão de 30 s e intervalo de par de 60 s (RFC-0002 §5 R7).
7. **Delta por par de retratos.** Vazamento e crescimento exigem dois retratos do mesmo perfil; a diferença é `b − a` (RFC-0002 §5 R5). Vazamento nunca é afirmado com um retrato só (PRJ-04 §6).
8. **Cancelamento restaura tudo.** Contexto cancelado encerra a janela, restaura as taxas e devolve o que já foi coletado com `ctx.Err()` (RFC-0002 §5 R8). Pânico em detector também restaura (RFC-0012 §5 R7).
9. **Limites de uso.** Intervalo mínimo entre sessões e janela máxima são configuráveis e recusam o pedido fora do limite, em vez de truncar (RFC-0012 §5 R2 e R3).

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Chamar o `/debug/pprof` local por HTTP | Depende de o endpoint existir e estar alcançável; perde o controle das taxas de `block` e `mutex`. |
| Deixar `block` e `mutex` sempre ligados | Custo permanente em produção para um dado que só é lido durante o diagnóstico. |
| Permitir sessões simultâneas | O perfil de CPU falha na segunda e os retratos se contaminam com o trabalho da outra sessão. |
| Coleta contínua em segundo plano | É profiling contínuo, não-objetivo (PRJ-01 §5), e cria goroutine permanente. |

## Consequências

- **Positivas:** funciona sem nenhum endpoint de pprof; custo limitado à janela; estado do processo restaurado em todos os caminhos; receitas tiram da pessoa a decisão de qual perfil coletar.
- **Negativas / custos:** perfis de bloqueio só cobrem a janela, e problema intermitente pode escapar (PRJ-11/R-OPE-03); a taxa de `block` não pode ser lida pela API, só escrita (RFC-0002 §5 R4); uma sessão por vez limita o uso por várias pessoas ao mesmo tempo.
- **Neutras:** o gravador de voo (ADR-0007) e o disparo automático (RFC-0012 §5 R8) são as duas saídas para problema intermitente, ambas opcionais.
- **Impacto em outros documentos:** RFC-0002 inteiro; RFC-0012 §5 R2 a R4 e R7; PRJ-09 §2 e §3; PRJ-04 §4 (receitas); tarefas do coletor na F1 do Plano.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta — o coletor fica atrás da interface `Collector` (RFC-0002 §4.1).
- **Gatilhos:** (a) o runtime passar a aceitar mais de um perfil de CPU ativo; (b) a API ganhar leitura da taxa de `block`; (c) necessidade de coletar de processo que não importa a biblioteca além do que o CLI cobre (RFC-0013).
