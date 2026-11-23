# ADR-0002 — Núcleo sem framework: um `http.Handler` único e um módulo Go por adaptador

- **Status:** 🟡 Proposto (aguarda aceite do owner)
- **Data:** 2026-11-22
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** nenhuma versão anterior (pedido do owner na thread do projeto, 2026-11-22)
- **Referências:** ADR-0001, ADR-0010, ADR-0011, ADR-0016, ADR-0017 · RFC do handler HTTP e adaptadores (RFC-0009) · PRJ-05, PRJ-06, PRJ-12
- **Nota de revisão (2026-11-23, formato):** reescrito no padrão dos ADRs de exemplo enviados pelo owner (decisão numerada, estrutura de pastas quando cabe, consequências neutras). A decisão não muda.
- **Nota de revisão (2026-11-23, OpenTelemetry):** o ADR-0016 acrescenta `integrations/otel` como mais um módulo Go separado, pela mesma regra do item 2. A decisão daqui não muda.

## Contexto

A ferramenta precisa funcionar em `net/http`, chi, gin, echo, fiber e fasthttp, e em outros frameworks que o owner venha a pedir. Se o módulo raiz importasse esses frameworks, todo serviço que usa gin traria fiber e fasthttp no seu grafo de dependências, com as vulnerabilidades e os conflitos de versão de todos.

Todos os frameworks avaliados ou são compatíveis com `net/http` ou trazem um conversor oficial de `http.Handler`, conferido com `go doc` na versão indicada (PRJ-12 §2 V10, PRJ-06 §2): `gin.WrapH`, `echo.WrapHandler`, `adaptor.HTTPHandler` do fiber e `fasthttpadaptor.NewFastHTTPHandler`.

## Decisão

1. **Um handler.** O módulo raiz expõe **um** `http.Handler` (`(*Scope).Handler()`), com a página, a API JSON e os downloads (RFC-0009 §4.2). O roteamento interno usa `http.ServeMux` da biblioteca padrão (RFC-0009 §5 R1).
2. **Um módulo Go por adaptador.** Cada adaptador vive em `adapters/<framework>`, com `go.mod` próprio, e depende do módulo raiz e do framework, nada mais. O módulo raiz não importa nenhum framework HTTP; o teste de arquitetura falha se importar (PRJ-05 §3 regra 2).
3. **Adaptador é fino.** Ele registra o prefixo e o curinga do framework para os métodos usados e delega ao conversor oficial (RFC-0009 §5 R5). Lógica de negócio, autorização própria ou rota extra em adaptador ficam proibidas.
4. **Versão maior diferente é adaptador diferente.** `adapters/fiber` atende a v3 e `adapters/fiberv2` atende a v2, porque são caminhos de importação diferentes. O mesmo vale para echo, se as duas versões forem mantidas (PRJ-06 §4).
5. **Mesma assinatura.** Todo adaptador expõe `Mount(<roteador do framework>, path string, s *gopherscope.Scope)`; no fasthttp, que não tem roteador, `Handler(path string, s *gopherscope.Scope) fasthttp.RequestHandler` (RFC-0009 §4.1).
6. **Frameworks compatíveis com `net/http` não ganham adaptador.** chi e gorilla/mux montam o handler direto; para eles o repositório traz só exemplo executável em `examples/`.
7. **Mesmo teste para todos.** Um teste ponta a ponta único roda contra cada adaptador e contra `net/http` puro, e exige as mesmas respostas (RFC-0009 §9).

## Estrutura de pastas

O handler no módulo raiz (§1) e um módulo por adaptador (§2, §4):

```
gopherscope/
├── go.mod                         # módulo raiz: nenhum framework HTTP (§2)
├── httpapi/                       # o http.Handler único (§1)
├── adapters/
│   ├── gin/                       # gin.WrapH
│   │   ├── go.mod
│   │   └── gin.go                 # Mount(r gin.IRouter, path string, s *gopherscope.Scope)
│   ├── echo/                      # echo.WrapHandler (v5)
│   ├── fiber/                     # adaptor.HTTPHandler (v3)
│   ├── fiberv2/                   # adaptor.HTTPHandler (v2), módulo separado (§4)
│   └── fasthttp/                  # fasthttpadaptor.NewFastHTTPHandler
├── integrations/otel/             # módulo separado pela mesma regra (ADR-0016)
├── exporters/pdf/                 # módulo separado pela mesma regra (ADR-0010)
└── examples/
    └── <framework>/main.go        # um exemplo executável por framework, inclusive chi (§6)
```

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Um pacote por framework dentro do módulo raiz | Contamina o `go.mod` de todo usuário com todos os frameworks; vulnerabilidade num framework que o serviço não usa vira alerta no serviço. |
| Handler nativo por framework, sem conversor | Multiplica código e testes por framework; o comportamento diverge com o tempo. |
| Só `net/http`, e o usuário converte | Empurra para cada usuário o mesmo código de poucas linhas e os mesmos erros de prefixo e de curinga. |
| Build tags por framework no módulo raiz | O `go.mod` continua listando todos; a seleção por tag é frágil e invisível para quem lê o código. |

## Consequências

- **Positivas:** dependência mínima para quem importa; comportamento idêntico em todos os frameworks; framework novo é um módulo pequeno, sem tocar o núcleo.
- **Negativas / custos:** repositório com vários módulos exige versionamento e CI por módulo; nos frameworks sobre fasthttp há conversão de requisição a cada chamada, e o conversor guarda a resposta em memória (PRJ-06 §3 item 4).
- **Neutras:** o custo da conversão não importa para o desenho: a sessão é assíncrona e nenhuma rota escreve por muito tempo (RFC-0009 §5 R4).
- **Impacto em outros documentos:** PRJ-05 §3 (regras de dependência); PRJ-06 (matriz de integração); RFC-0009 §4.1 e §5 R5; tarefas de adaptador na F2 do Plano.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta — adaptadores são finos e podem ser reescritos sem tocar o núcleo.
- **Gatilhos:** (a) um framework relevante deixar de oferecer conversor de `http.Handler`; (b) o conversor de um framework introduzir diferença de comportamento que o teste ponta a ponta comum não consiga absorver.
