# ADR-0001 — GopherScope é uma biblioteca Go embutível, com um CLI do mesmo código para análise offline

- **Status:** 🟡 Proposto (aguarda aceite do owner)
- **Data:** 2026-11-22
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** nenhuma versão anterior (pedido do owner na thread do projeto, 2026-11-22)
- **Referências:** ADR-0002, ADR-0006, ADR-0012, ADR-0017 · RFC de fundação do módulo (RFC-0001) · RFC do CLI (RFC-0013) · PRJ-01, PRJ-05, PRJ-12
- **Nota de revisão (2026-11-23, formato):** reescrito no padrão dos ADRs de exemplo enviados pelo owner (decisão numerada, estrutura de pastas quando cabe, consequências neutras). A decisão não muda.

## Contexto

O owner quer encontrar problemas com os perfis do pprof (CPU, heap nas quatro visões, goroutine, block, mutex, allocs, threadcreate e trace), receber o problema com a função e a linha, integrar a ferramenta aos frameworks HTTP de Go e ver o resultado numa página HTML exportável. Há quatro formas possíveis para um produto assim (PRJ-12 §3.1): biblioteca dentro do processo, serviço externo que coleta pelo `/debug/pprof`, só linha de comando, ou extensão de uma plataforma de profiling contínuo.

Um serviço externo exige implantação, rede até o endpoint de cada serviço analisado e armazenamento, e empurra o projeto para profiling contínuo, que é não-objetivo declarado (PRJ-01 §5). Só linha de comando mantém a pessoa responsável por saber qual perfil coletar e como, que é exatamente a dificuldade que o produto quer tirar. Dentro do processo, a ferramenta lê os perfis direto do runtime, sem depender de endpoint nem de rede, e consegue ligar e desligar `block` e `mutex` só durante a janela (ADR-0006).

## Decisão

1. **Biblioteca embutível.** O GopherScope é um módulo Go (`github.com/fsvxavier/gopherscope`) que roda dentro do processo analisado. A integração mínima é `gopherscope.New(...)` e a montagem do `Handler()` numa rota (RFC-0001 §4.1).
2. **Três entradas, um pipeline.** `(*Scope).Run` coleta e analisa; `(*Scope).Analyze` analisa perfis já coletados; `(*Scope).Handler` expõe os dois por HTTP. As três passam pelo mesmo pipeline de PRJ-05 §2 e devolvem o mesmo `report.Report` (DER-02).
3. **CLI do mesmo código.** `cmd/gopherscope` é uma casca sobre `Scope.Analyze`: lê arquivos `.pprof`, `trace.out` e dump de goroutines e gera o mesmo relatório (RFC-0013). O CLI é o caminho para serviço que não pode importar a biblioteca.
4. **Nenhum componente auxiliar.** Fica proibido exigir agente, coletor, banco de dados, fila ou serviço externo para o uso básico. Sessões ficam em memória, com limite de quantidade e de bytes (RFC-0012 §5 R6).
5. **Sem custo parado.** `New` não inicia goroutine nem altera taxa de amostragem (RFC-0001 §5 R2). Todo custo acontece dentro de uma sessão pedida por alguém, salvo o gravador de voo e o disparo automático, que são opções explícitas (ADR-0007, RFC-0012 §5 R8).
6. **Uma instância por processo analisado.** Cada réplica do serviço tem o seu `Scope` e a sua página. Visão agregada de várias réplicas é não-objetivo; a saída para isso é a integração com OpenTelemetry (ADR-0016) ou uma plataforma de profiling contínuo (CMP-02, CMP-06).

## Estrutura de pastas

O módulo raiz, as três entradas (§2) e o CLI (§3):

```
gopherscope/                       # módulo raiz: github.com/fsvxavier/gopherscope
├── go.mod
├── gopherscope.go                 # New, (*Scope).Run, (*Scope).Analyze, (*Scope).Handler (§1, §2)
├── options.go                     # opções funcionais (RFC-0001 §4.1)
├── errors.go                      # erros sentinela
├── doc.go
├── collector/  analysis/  detector/  tracex/  report/  render/  httpapi/   # pipeline (ADR-0017)
└── cmd/
    └── gopherscope/               # CLI: casca sobre Scope.Analyze (§3), módulo próprio (RFC-0013 §5 R5)
        ├── go.mod
        ├── main.go
        └── analyze.go
```

A árvore completa do repositório está em ADR-0017 e em PRJ-05 §3.

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Serviço externo que coleta por `/debug/pprof` | Exige implantação, rede até cada serviço e armazenamento; vira profiling contínuo, que é não-objetivo (PRJ-01 §5); não controla as taxas de `block` e `mutex` do alvo. |
| Só CLI | A pessoa continua tendo de saber o que coletar e como; não há página dentro do serviço nem integração com os frameworks, que o owner pediu. |
| Extensão de Pyroscope ou de Parca | Só serve a quem já opera a plataforma (CMP-02, CMP-06); o diagnóstico ficaria preso ao modelo de dados de terceiros. |
| Agente lateral (sidecar) por serviço | Mesma dependência de endpoint e de rede do serviço externo, com um componente a mais por implantação. |

## Consequências

- **Positivas:** adoção com uma importação e uma rota; mesmo comportamento em qualquer framework; nada a implantar nem a operar; funciona em ambiente sem saída para a internet; o CLI cobre análise posterior a incidente e pipeline de CI.
- **Negativas / custos:** a ferramenta consome CPU e memória do processo que analisa (PRJ-09); não há histórico entre reinícios; cada réplica tem a sua instância (PRJ-11/R-OPE-02); serviço em versão do Go abaixo da mínima só usa o CLI (ADR-0012).
- **Neutras:** quem já usa profiling contínuo mantém a plataforma: o GopherScope analisa os mesmos perfis e não disputa o papel de armazenar histórico.
- **Impacto em outros documentos:** RFC-0001 fixa a API pública; RFC-0013 fixa o CLI; PRJ-05 §1 e §4 descrevem a forma do produto; PRJ-09 registra o custo dentro do processo.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** média — a API pública e o modelo `Report` continuam válidos se um coletor externo for criado depois; remover o modo embutido seria quebra para todo usuário.
- **Gatilhos:** (a) pedido recorrente de histórico entre sessões ou de visão de vários serviços numa só página; (b) custo medido da análise dentro do processo acima do orçamento de PRJ-09 §3 em serviço real. Qualquer um abre novo ADR.
