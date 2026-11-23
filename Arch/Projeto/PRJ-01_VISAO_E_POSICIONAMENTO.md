# PRJ-01 — Visão e posicionamento

**Projeto GopherScope** · v0.1 (proposta) · 2026-11-22 · Origem: pedido do owner na thread do projeto

## 1. Problema

O `pprof` entrega **dados**: amostras de pilha por tipo de perfil. Transformar esses dados em um **diagnóstico** ("a função X, na linha Y, está vazando memória") exige que a pessoa saiba qual perfil coletar, com que parâmetros, como ler `flat` e `cum`, quais funções do runtime são sintoma de quê e como comparar dois perfis. Esse conhecimento é raro no time e some na hora do incidente.

As ferramentas que existem ficam em um de dois extremos (`Arch/Concorrentes/00_MATRIZ.md`):

- **visualizadores** (`go tool pprof`, flame graphs): mostram tudo e não concluem nada;
- **plataformas de profiling contínuo** (Pyroscope, Parca, Datadog): exigem infraestrutura ou contrato, e o diagnóstico automático, quando existe, é fechado.

## 2. Tese

> **GopherScope lê os perfis do próprio processo e devolve uma lista de problemas, cada um com a função e a linha do seu código, a evidência e a correção sugerida.**

Três propriedades sustentam a tese:

1. **Embutível.** Uma linha de código monta o GopherScope no servidor HTTP que o serviço já tem, em qualquer framework (PRJ-06). Não há agente, coletor nem banco.
2. **Determinístico e explicável.** Cada problema sai de uma regra documentada, com a evidência numérica que a disparou (ADR-0004). Não há IA no caminho de decisão.
3. **Relatório que circula.** O resultado é uma página HTML autocontida, exportável em CSV, DOCX e PDF, para anexar a um incidente ou a um PR (ADR-0009, ADR-0010).

## 3. Público

Times que mantêm serviços HTTP em Go e não têm profiling contínuo, ou têm e ainda dependem de um especialista para interpretar. Personas em PRJ-02.

## 4. O que o GopherScope cobre

Todos os perfis do runtime do Go: CPU, heap nas quatro visões (`inuse_space`, `inuse_objects`, `alloc_space`, `alloc_objects`), `allocs`, `goroutine`, `goroutineleak`, `block`, `mutex`, `threadcreate` e o execution trace. Os problemas que ele procura estão em PRJ-04.

## 5. O que o GopherScope não é

- **Não é profiling contínuo.** Ele não armazena histórico nem tem série temporal; cada sessão é um retrato com janela curta. Quem precisa de histórico usa Pyroscope ou Parca; o GopherScope pode analisar arquivos exportados por eles (PRJ-03/FR-060).
- **Não é tracing distribuído.** Latência de uma requisição individual entre serviços é assunto de OpenTelemetry (PRJ-04 §5).
- **Não corrige código.** Ele aponta e sugere; a mudança é de quem mantém o serviço.
- **Não substitui `go tool pprof`.** O relatório traz o perfil bruto para download, para quem quiser investigar além do diagnóstico.
- **Não enxerga fora do processo.** Rede lenta, banco lento e disco lento aparecem só como goroutines esperando (PRJ-04 §5).

## 6. Métrica de sucesso

| Métrica | Meta inicial | Como medir |
|---|---|---|
| Precisão dos detectores | todo problema plantado nos programas-cobaia é encontrado, com a linha certa | suíte de PRJ-08 §3 |
| Falso positivo | nenhum problema de severidade alta num serviço saudável de referência | suíte de PRJ-08 §3 |
| Tempo até o diagnóstico | menos de 2 minutos entre abrir a página e ler o relatório, com janela padrão de 30 s | jornada J1 de PRJ-02 |
| Custo de adoção | uma importação e uma linha de montagem por framework | exemplos de `examples/` |

As metas são hipóteses de trabalho, a confirmar na fase F1.
