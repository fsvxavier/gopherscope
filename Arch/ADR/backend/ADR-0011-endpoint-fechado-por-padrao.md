# ADR-0011 — Endpoint fechado por padrão: sem função de autorização, o handler recusa tudo

- **Status:** 🟡 Proposto (aguarda aceite do owner)
- **Data:** 2026-11-22
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** nenhuma versão anterior (pedido do owner na thread do projeto, 2026-11-22)
- **Referências:** ADR-0002, ADR-0006, ADR-0009 · RFC de segurança e operação (RFC-0012) · RFC do handler HTTP (RFC-0009) · PRJ-06, PRJ-07, PRJ-09, PRJ-11
- **Nota de revisão (2026-11-23, formato):** reescrito no padrão dos ADRs de exemplo enviados pelo owner (decisão numerada, estrutura de pastas quando cabe, consequências neutras). A decisão não muda.

## Contexto

Um endpoint de profiling exposto permite negação de serviço (cada sessão custa CPU e memória) e vaza estrutura interna: nomes de função, caminhos, rótulos de pprof e, no dump de goroutines, argumentos de função (PRJ-07 §1).

O padrão do `net/http/pprof` é registrar as rotas no `DefaultServeMux`, abertas, e esse padrão é causa recorrente de exposição acidental. Restringir a `localhost` não resolve: atrás de proxy ou em contêiner, toda requisição parece local.

## Decisão

1. **Fechado sem autorizador.** O `Scope` recebe `WithAuthorizer(func(*http.Request) error)`. Sem essa opção, toda rota responde `403`, inclusive `GET /` (RFC-0012 §5 R1).
2. **Abrir sem autorização é um ato explícito.** Existe `WithInsecureNoAuth()`, que registra `slog.Warn` em `New` (RFC-0012 §5 R1 e §8).
3. **A biblioteca não autentica.** Não implementa login, sessão nem token. O serviço passa a sua própria verificação; a identidade chega ao log de auditoria por `gopherscope.WithActor` (RFC-0012 §4.1).
4. **Autorização antes de qualquer trabalho.** O autorizador é chamado antes de coletar, ler sessão ou renderizar.
5. **Limites de uso além da autorização.** Intervalo mínimo entre sessões (`429` com `Retry-After`), janela máxima (`400`, sem truncar) e uma sessão por vez (`409`) (RFC-0012 §5 R2 a R4).
6. **Mudança de estado só por `POST` e `DELETE`,** com verificação de origem contra requisição forjada entre sites (RFC-0009 §5 R7).
7. **Dados sensíveis mascarados.** Valores de rótulos de pprof com chave sensível são trocados por `***`; argumentos de função do dump, linha de comando e variáveis de ambiente nunca entram no relatório (RFC-0012 §5 R5; PRJ-07 §3).
8. **Auditoria em log estruturado.** Início e fim de sessão e toda recusa são registrados por `log/slog`, com quem pediu (RFC-0012 §8).
9. **Adaptador não cria atalho.** Nenhum adaptador de framework contorna o autorizador (PRJ-06 §3 item 5).

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Aberto por padrão, como `net/http/pprof` | Repete a causa conhecida de exposição acidental. |
| Aberto só para `localhost` | Atrás de proxy ou em contêiner, toda requisição parece local. |
| Autenticação própria (usuário e senha) | Duplica o que o serviço já tem e cria mais um segredo para gerir. |
| Token fixo por variável de ambiente | Segredo de longa duração, sem identidade de quem pediu; fica como exemplo de autorizador na documentação, não como padrão. |

## Consequências

- **Positivas:** exposição acidental exige um ato explícito e registrado; integra com a autenticação que o serviço já tem; a auditoria sabe quem iniciou cada sessão.
- **Negativas / custos:** um passo a mais na primeira integração; a primeira experiência de quem só montou a rota é um `403`, por isso a mensagem de erro explica o que falta.
- **Neutras:** middleware de autenticação do framework pode ser aplicado antes da rota; os dois convivem.
- **Impacto em outros documentos:** RFC-0012 inteiro; RFC-0009 §5 R6 e R7 e §7; PRJ-06 §3; PRJ-07; tarefa de segurança na F2 do Plano.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** baixa — afrouxar o padrão depois seria quebra de expectativa de segurança de quem já integrou.
- **Gatilhos:** nenhum para abrir o padrão; mudança na forma do autorizador (por exemplo, receber contexto em vez de requisição) abre novo ADR.
