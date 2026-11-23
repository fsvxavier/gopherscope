# ADR-0003 — Perfis são lidos com `github.com/google/pprof/profile`, nunca por subprocesso

- **Status:** 🟡 Proposto (aguarda aceite do owner)
- **Data:** 2026-11-22
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** nenhuma versão anterior (pedido do owner na thread do projeto, 2026-11-22)
- **Referências:** ADR-0004, ADR-0005, ADR-0017 · RFC de análise e atribuição (RFC-0003) · PRJ-05, PRJ-12
- **Nota de revisão (2026-11-23, formato):** reescrito no padrão dos ADRs de exemplo enviados pelo owner (decisão numerada, estrutura de pastas quando cabe, consequências neutras). A decisão não muda.

## Contexto

Os detectores precisam das amostras, dos valores por tipo e das linhas de cada quadro, inclusive das funções inlinadas. O formato de perfil é protobuf comprimido. As formas de lê-lo estão em PRJ-12 §3.2: chamar `go tool pprof` como subprocesso, ler o protobuf à mão, usar o formato texto (`debug=1`) ou usar a biblioteca `github.com/google/pprof/profile`, que é o leitor de referência do formato.

A API da biblioteca foi conferida com `go doc` (PRJ-12 §2 V9): `Parse`, `ParseData`, `Merge`, `(*Profile).Normalize`, e os tipos `Sample`, `Location`, `Line` e `Function`. Os tipos de valor de cada perfil no Go 1.27.4 estão em PRJ-12 §2 V15.

## Decisão

1. **Leitor único.** Todo perfil pprof é lido com `github.com/google/pprof/profile` (`profile.ParseData`), e perfil que não passa em `CheckValid` é erro do passo, não da sessão (RFC-0003 §5 R1).
2. **Atrás de um tipo próprio.** Só o pacote `analysis` importa a biblioteca. O resto do código trabalha sobre `ProfileView` (`Total`, `TopFlat`, `TopCum`, `Match`, `ByUserFrame`; RFC-0003 §4.1). O teste de arquitetura falha se outro pacote importar (PRJ-05 §3 regra 4).
3. **Diferença entre retratos pela biblioteca.** O delta `b − a` nega os valores de `a` e mescla com `profile.Merge`, a mesma técnica do `net/http/pprof` (RFC-0002 §5 R5; PRJ-12 §2 V8).
4. **Nenhum binário externo.** Fica proibido chamar `go tool pprof`, Graphviz ou qualquer subprocesso no caminho de execução.
5. **Versão fixada.** A biblioteca não tem versão semântica (pseudo-versão); a versão fica fixada no `go.mod` e a atualização é mudança revisada, com os perfis gravados de PRJ-08 §3 como teste de regressão.
6. **Perfil bruto preservado.** A leitura não altera os bytes coletados: o perfil bruto de cada sessão continua disponível para download e para abrir no `go tool pprof` (PRJ-03/FR-008).

## Estrutura de pastas

O único ponto de contato com a biblioteca (§2):

```
gopherscope/
├── analysis/                      # único importador de github.com/google/pprof/profile
│   ├── input.go                   # Load: bytes do perfil -> Bundle
│   ├── view.go                    # ProfileView
│   ├── stats.go                   # Total, TopFlat, TopCum
│   └── testdata/*.pprof           # perfis gravados por versão do Go (PRJ-08 §3)
└── detector/                      # recebe ProfileView; nunca vê profile.Profile
```

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Subprocesso `go tool pprof` | Exige o toolchain do Go na máquina de produção; saída em texto, frágil de interpretar. |
| Ler o protobuf à mão | Reimplementa um leitor que já existe e é mantido pelos autores do formato. |
| Formato texto (`debug=1`) | Perde os valores por amostra e as linhas de inlining, que a atribuição ao quadro do usuário usa (ADR-0005). |
| Biblioteca sem tipo próprio na frente | Acopla todo detector à API de terceiros; uma mudança incompatível deixaria de ser local. |

## Consequências

- **Positivas:** leitor de referência do formato; diferença e mescla de perfis prontas; detectores testáveis com perfil gravado, sem runtime.
- **Negativas / custos:** uma dependência externa no núcleo, sem versão semântica; o tipo `ProfileView` é código próprio a manter.
- **Neutras:** o CLI e o modo embutido usam o mesmo leitor, então arquivo coletado por qualquer ferramenta compatível com pprof serve de entrada.
- **Impacto em outros documentos:** RFC-0003 §3, §4.1 e §5 R1; RFC-0002 §5 R5; PRJ-05 §3 regras 1 e 4; teste de arquitetura da BE-F0-002.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta — a biblioteca fica atrás de `ProfileView`.
- **Gatilhos:** (a) mudança incompatível na biblioteca; (b) abandono do repositório; (c) o Go passar a oferecer leitor de perfil na biblioteca padrão.
