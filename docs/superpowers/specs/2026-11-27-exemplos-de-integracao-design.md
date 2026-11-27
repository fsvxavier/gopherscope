# Exemplos de integração amigáveis para júnior — design curto

**Intenção (owner, 2026-11-27):** exemplos de coleta pela API em cada framework HTTP e no `net/http`; integração com API, worker e gRPC simples de ligar, e relatório fácil de ler e de explicar por desenvolvedor júnior.

**Abordagem escolhida (A):** só exemplos e documentação, sem API nova.
Alternativa descartada (B): funções de conveniência na biblioteca (porta de diagnóstico, relatório para arquivo ou `slog`) — API pública nova e risco com ADR-0006; pode voltar depois, se a repetição incomodar.

**Decidido com o owner:**
- O júnior vê o resultado de dois jeitos: página no navegador (handler HTTP) ou relatório em arquivo ou no log.
- Worker e gRPC reaproveitam o handler HTTP numa porta de diagnóstico ao lado do serviço; nada de gRPC no módulo raiz.

**Minhas decisões (para conferir):**
1. ADR-0024 registra os modos de integração e o critério "júnior consegue implementar, entender e explicar".
2. Exemplos novos: `fiberv2` (entra na BE-F2-009), `worker` e `grpc` (tarefa nova BE-F2-012, antes da BE-F2-010). O módulo gRPC só existe no `go.mod` do exemplo `grpc`.
3. `worker` mostra os dois jeitos: porta de diagnóstico e `gopherscope.Run` gravando `report.json` e uma linha de log por problema (`log/slog`, biblioteca padrão).
4. RFC-0016 R2 ganha duas seções de README: `## Integrate in 3 steps` (exemplos de integração: frameworks, `library`, `worker`, `grpc`) e `## Read the report` (todos os exemplos, explica título, local, evidência e correção de um problema real da saída). Os READMEs existentes são atualizados na BE-F2-012.
5. Os exemplos de framework já planejados (`nethttp`, `chi`, `gin`, `echo`, `fiber`, `fasthttp`) mostram a coleta completa pela API no README: `POST /sessions`, acompanhar a sessão e abrir o relatório, com comando verificado.

**Fora de escopo:** API nova na biblioteca; adaptador de gRPC; outros frameworks além de PRJ-06.

**Para o construtor:** texto dos READMEs, porta padrão de diagnóstico (`:6061` sugerida), forma exata da linha de log.
