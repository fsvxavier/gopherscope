# ADR-0012 — Versão mínima do Go: 1.26

- **Status:** 🟡 Proposto (aguarda aceite do owner)
- **Data:** 2026-11-22
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** nenhuma versão anterior (pedido do owner na thread do projeto, 2026-11-22)
- **Referências:** ADR-0001, ADR-0007, ADR-0008, ADR-0016 · RFC de fundação do módulo (RFC-0001) · PRJ-08, PRJ-12
- **Nota de revisão (2026-11-23, formato):** reescrito no padrão dos ADRs de exemplo enviados pelo owner (decisão numerada, estrutura de pastas quando cabe, consequências neutras). A decisão não muda.
- **Nota de revisão (2026-11-23, OpenTelemetry):** o módulo `go.opentelemetry.io/otel` v1.47.0 declara `go 1.26.0` (PRJ-12 §2 V16), compatível com a mínima daqui. A decisão não muda.

## Contexto

O Go mantém suporte às duas versões mais recentes; em 2026-11 são 1.26 e 1.27 `[não verificado: política consultada de memória]`. Três recursos que o desenho usa têm versão mínima conhecida: `golang.org/x/exp/trace` exige Go 1.26 (PRJ-12 §2 V7); o gravador de voo existe desde o 1.25 (PRJ-12 §2 V6); o perfil `goroutineleak` existe sem experimento desde o 1.27 e com experimento no 1.26 (PRJ-12 §2 V4).

Nomes de funções do runtime mudam entre versões (por exemplo, `runtime.scanobject` não existe no 1.27), e os detectores casam por nome.

## Decisão

1. **Diretiva `go 1.26`** no módulo raiz, nos adaptadores, no exportador de PDF, na integração com OpenTelemetry e no CLI (RFC-0001 §5 R6).
2. **O CI testa todas as versões suportadas,** hoje 1.26 e 1.27, inclusive os programas-cobaia e a gravação de perfis por versão (`make record`, PRJ-08 §3).
3. **Recurso mais novo é detectado em tempo de execução,** não por build tag, salvo quando a API não compila na versão mínima. O caso atual é `goroutineleak`, testado com `pprof.Lookup` (ADR-0008).
4. **Símbolos por versão.** O catálogo de símbolos dos detectores declara variantes por versão do Go, e a suíte de perfis gravados roda em cada versão (RFC-0003 §5 R6).
5. **A mínima acompanha o suporte do Go.** A cada versão nova do Go, a mínima passa a ser a penúltima, numa versão menor do GopherScope, com nota de versão.
6. **Abaixo da mínima, o CLI.** Serviço em versão antiga não importa a biblioteca; coleta com o pprof padrão e analisa com `gopherscope analyze` (RFC-0013).

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Mínimo 1.27 | Exclui quem ainda está na 1.26, que é versão suportada, só para dispensar o teste em tempo de execução do `goroutineleak`. |
| Mínimo 1.24 ou 1.25 | Exigiria fixar versão antiga de `golang.org/x/exp/trace`; no 1.24 não há gravador de voo. |
| Build tags para suportar versões antigas | Código condicional e matriz de teste maiores, para versões sem suporte do próprio Go. |

## Consequências

- **Positivas:** acompanha as versões suportadas; sem código condicional para versões antigas; matriz de CI pequena.
- **Negativas / custos:** serviço em versão mais antiga não pode importar a biblioteca; subir a mínima a cada versão do Go exige disciplina de nota de versão.
- **Neutras:** o toolchain usado para desenvolver fica no `.tool-versions`, criado na primeira tarefa do Plano.
- **Impacto em outros documentos:** RFC-0001 §3 e §5 R6; PRJ-08 §2 e §3; ADR-0008 §5; tarefa de matriz de versões na F4 do Plano.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta — subir a versão mínima é rotina a cada versão do Go.
- **Gatilhos:** (a) lançamento de versão nova do Go: a mínima passa a ser a penúltima; (b) uma dependência do módulo raiz exigir versão acima da mínima.
