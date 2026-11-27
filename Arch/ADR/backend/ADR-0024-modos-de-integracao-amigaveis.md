# ADR-0024 — A integração com API, worker e gRPC usa o mesmo handler HTTP ou a API Go, mostrada em exemplos que um desenvolvedor júnior implementa, entende e explica

- **Status:** ✅ Aceito (owner, 2026-11-27)
- **Data:** 2026-11-27
- **Decisores:** Owner (Fabricio) · Tech Lead (agente de análise)
- **Origem:** pedido do owner em 2026-11-27: exemplos de coleta pela API em cada framework HTTP e no `net/http`, e integração com sistemas de vários formatos (API, worker, gRPC) simples e amigável, de integração e de relatório, para que desenvolvedores júnior consigam implementar, entender e explicar. Abordagem A escolhida pelo owner; design em `docs/superpowers/specs/2026-11-27-exemplos-de-integracao-design.md`
- **Referências:** ADR-0002 · ADR-0006 · ADR-0011 · ADR-0020 · ADR-0021 · RFC de exemplos de uso (RFC-0016) · RFC-0001 · RFC-0009 · PRJ-06

## Contexto

A biblioteca já oferece duas portas de entrada: o `http.Handler` do `Scope` (página, API de sessões e downloads, RFC-0009), com adaptadores por framework (ADR-0002), e a API Go `gopherscope.Run` (RFC-0001), que devolve o `Report` sem HTTP. Os exemplos de servidor do plano cobrem `net/http`, chi, gin, echo, fiber v3 e fasthttp (ADR-0020 item 8). Faltam: o exemplo de fiber v2, um exemplo de serviço sem HTTP (worker) e um de serviço gRPC. Os READMEs atuais mostram o que cada exemplo faz, mas não guiam a integração passo a passo nem explicam como ler um problema do relatório.

## Decisão

1. **Sem API nova.** Os modos de integração usam só o que a biblioteca já tem: o handler HTTP do `Scope` (com os adaptadores de ADR-0002) ou `gopherscope.Run`. Nenhuma função de conveniência entra na biblioteca por este ADR.
2. **Dois jeitos de ver o resultado.** O serviço escolhe: abrir a página no navegador (handler HTTP) ou receber o relatório num arquivo (`report.json`) e no log, uma linha por problema com `log/slog` da biblioteca padrão.
3. **Worker e gRPC reaproveitam o handler HTTP.** Serviço sem rota HTTP própria abre uma porta de diagnóstico separada (sugestão `:6061`) com `http.Server` da biblioteca padrão e monta nela o handler, fechado por padrão (ADR-0011). Nenhuma dependência de gRPC entra no módulo raiz nem em adaptador; o módulo gRPC existe só no `go.mod` do exemplo `grpc`.
4. **Exemplos.** Além dos de ADR-0020 item 8: `examples/fiberv2/` (BE-F2-009), `examples/worker/` e `examples/grpc/` (BE-F2-012). O `worker` mostra os dois jeitos do item 2.
5. **README amigável para júnior.** Todo README de exemplo ganha duas seções (RFC-0016 §10.1, revisão de R2):
   - `## Integrate in 3 steps`, nos exemplos de integração (frameworks, `library`, `worker`, `grpc`): criar o `Scope`, montar o handler ou chamar `Run`, abrir a página ou ler o arquivo;
   - `## Read the report`, em todos os exemplos: explica, sobre um problema real da saída gravada, o título, o local (função, arquivo e linha), a evidência e a correção.
   Exemplo de servidor mostra a coleta completa pela API em comandos verificados: `POST /sessions`, acompanhar a sessão e abrir o relatório.
6. **Critério de aceite dos exemplos de integração.** Código do `main.go` sem abstração além do necessário, com comentário de uma linha em cada passo de integração; nenhum helper do repositório escondendo a integração (o `exampletest` fica só no teste).

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Funções de conveniência na biblioteca (abrir porta de diagnóstico; escrever relatório em arquivo ou `slog`) | API pública nova, com RFC e testes, e cuidado com a goroutine permanente (ADR-0006); a função esconde os passos que o júnior precisa ver. Pode voltar num ADR próprio se a repetição nos exemplos incomodar |
| Adaptador de gRPC (interceptor ou serviço de diagnóstico gRPC) | Dependência de gRPC num módulo satélite e um contrato novo além de RFC-0009, sem ganho sobre a porta HTTP de diagnóstico |
| Só documentação, sem exemplos de worker e gRPC | O júnior copia código que roda; texto sem exemplo verificado envelhece sem aviso |

## Consequências

- **Positivas:** a integração fica visível em poucas linhas em cada exemplo; o mesmo relatório serve a todos os modos; o módulo raiz não ganha dependência.
- **Negativas / custos:** o código de abrir a porta de diagnóstico se repete nos exemplos `worker` e `grpc`; os READMEs já gravados (BE-F1-017, BE-F1-018 e F2) precisam das duas seções novas.
- **Impacto em outros documentos:** RFC-0016 §10.1 (revisão de R2 e lista de exemplos); plano: `examples/fiberv2/` na BE-F2-009, tarefa nova BE-F2-012 antes da BE-F2-010, totais em `next_steps.md`, `roadmap.md`, `README.md` e `PRD.md`.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta — são exemplos e documentação; nenhuma API pública muda.
- **Gatilhos:** (a) três ou mais exemplos repetindo o mesmo bloco de integração com mais de 15 linhas; (b) pedido de integração sem HTTP algum no processo (nem porta de diagnóstico), que exigiria outra forma de disparar a coleta.
