# ADR-0007 — Execution trace coletado pela biblioteca padrão e lido com `golang.org/x/exp/trace`, isolado num pacote

- **Status:** 🟡 Proposto (aguarda aceite do owner)
- **Data:** 2026-11-22
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** nenhuma versão anterior (pedido do owner na thread do projeto, 2026-11-22)
- **Referências:** ADR-0003, ADR-0006, ADR-0012, ADR-0017 · RFC de execution trace (RFC-0008) · PRJ-04, PRJ-11, PRJ-12
- **Nota de revisão (2026-11-23, formato):** reescrito no padrão dos ADRs de exemplo enviados pelo owner (decisão numerada, estrutura de pastas quando cabe, consequências neutras). A decisão não muda.

## Contexto

Falta de paralelismo e latência de GC e de escalonador não aparecem em nenhum perfil pprof; só no execution trace (PRJ-04 §3.3 e §3.5). A biblioteca padrão coleta o trace com `runtime/trace` e, desde o Go 1.25, tem gravador de voo, `trace.FlightRecorder` (PRJ-12 §2 V6).

O leitor de trace da biblioteca padrão é interno. O leitor público é `golang.org/x/exp/trace`, experimental, com `NewReader` e `(*Reader).ReadEvent`, e exige Go 1.26 (PRJ-12 §2 V7). Uma dependência experimental no núcleo é risco de quebra a cada atualização (PRJ-11/R-DEP-01).

## Decisão

1. **Coleta pela biblioteca padrão.** Janela de trace com `runtime/trace.Start` e `Stop`, com duração padrão curta, de 5 s (PRJ-03/FR-055), porque o trace é o dado mais volumoso da sessão.
2. **Leitura com `golang.org/x/exp/trace`, num pacote só.** Somente `tracex` importa a biblioteca, com versão fixada no `go.mod`. O teste de arquitetura falha se outro pacote importar (PRJ-05 §3 regra 4).
3. **Leitura em fluxo, com resumo.** `tracex.Summarize(ctx, r)` lê evento a evento, nunca guarda os eventos e devolve um `Summary` com os agregados que os detectores usam (RFC-0008 §3 e §4.1). A leitura para em `max_trace_bytes` e devolve resumo parcial com aviso (RFC-0008 §5 R4).
4. **Falha de leitura não derruba a sessão.** Se a leitura falhar, os três detectores de trace viram "não avaliado" e o `trace.out` continua disponível para download (RFC-0008 §5 R5).
5. **Gravador de voo desligado por padrão.** Só liga com `WithFlightRecorder`. Com ele ligado, uma receita pode pedir o trace da janela recente com `WriteTo`, sem abrir janela nova (RFC-0008 §5 R6). É a única goroutine permanente que a ferramenta admite, e só por opção explícita.
6. **Três detectores sobre o resumo.** `rt.gc_latency`, `rt.sched_latency` e `conc.low_parallelism` (RFC-0008 §5 R1 a R3). Nenhum detector lê o trace diretamente.
7. **Nenhum subprocesso.** Fica proibido chamar `go tool trace`.

## Estrutura de pastas

O único importador do leitor de trace (§2):

```
gopherscope/
├── tracex/                        # único importador de golang.org/x/exp/trace
│   ├── summary.go                 # Summarize(ctx, r io.Reader) (*Summary, error); Summary: agregados, nunca eventos
│   └── testdata/*.trace           # traces gravados por versão do Go
├── collector/                     # runtime/trace.Start/Stop e trace.FlightRecorder (§1, §5)
└── detector/rt/                   # recebe *tracex.Summary (§6)
```

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Não analisar trace, só oferecer o download | Deixa três problemas do catálogo sem detector, entre eles falta de paralelismo, que o owner listou. |
| Subprocesso `go tool trace` | Exige o toolchain em produção e não tem saída feita para programa. |
| Copiar `internal/trace` para o repositório | Manutenção de cópia de código interno do Go a cada versão. |
| Espalhar o uso de `x/exp/trace` pelos detectores | Uma quebra da API experimental deixaria de ser local. |

## Consequências

- **Positivas:** cobre os problemas que nenhum perfil pprof mostra; degradação limpa quando a leitura falha; o risco da dependência experimental fica num pacote.
- **Negativas / custos:** dependência experimental no módulo raiz, que fixa o Go mínimo em 1.26 (ADR-0012); risco de quebra ao atualizar (PRJ-11/R-DEP-01); o trace é volumoso, por isso a janela curta e o limite de bytes.
- **Neutras:** os eventos exatos usados para cada agregado estão marcados como a conferir na tarefa de trace (RFC-0008 §10; PRJ-12 §4).
- **Impacto em outros documentos:** RFC-0008 inteiro; PRJ-05 §3 regras 1 e 4; ADR-0012 (versão mínima); tarefas de trace na F3 do Plano.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta — `tracex` é o único ponto de contato.
- **Gatilhos:** (a) o leitor de trace entrar na biblioteca padrão com API pública; (b) `golang.org/x/exp/trace` ser removido ou mudar de forma incompatível; (c) custo medido do gravador de voo acima do orçamento de PRJ-09.
