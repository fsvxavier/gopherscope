# ADR-0020 — Todo exemplo de uso vive em `examples/<nome>/`, como módulo próprio, com código, comandos e relatórios gerados

- **Status:** ✅ Aceito (owner, 2026-11-26)
- **Data:** 2026-11-26
- **Decisores:** Owner (Fabricio) · Tech Lead (agente de análise)
- **Origem:** pedido do owner em 2026-11-26: "pasta de exemplos de uso […] exemplos de uso, relatórios, comandos no formato `examples/{nome-do-exemplo}/`", com três exemplos novos até a F2 (programas com defeito, análise offline, autorização e prefixo)
- **Nota de revisão (2026-11-26, ADR-0021 e PR #7):** as linhas `defect-*` do item 8 foram substituídas por ADR-0021: um exemplo `healthy` e um `problem-*` por código de PRJ-04 §3.1–§3.4, nas BE-F1-017 e BE-F1-018. Os módulos de exemplo usam o caminho `example.com/gopherscope-examples/<nome>` (RFC-0016 I4). A contagem "14 `go.mod` de exemplo" das Consequências estava errada (eram 13) e passa a 30 até a F2. Os demais itens não mudam.
- **Nota de revisão (2026-11-29, ADR-0026, vigente desde o aceite do ADR-0026 em 2026-11-29):** `examples/dashboards` fica fora dos itens 2, 3 e 4. É um exemplo de configuração, com JSON, YAML e três README, sem `go.mod`, `main.go`, `example_test.go` nem `output/`. Os itens 1 e 5 valem para ele, e os demais exemplos não mudam.
- **Referências:** ADR-0001 · ADR-0002 · ADR-0004 · ADR-0009 · ADR-0011 · ADR-0017 · RFC de exemplos de uso (RFC-0016) · RFC-0009 · RFC-0010 · RFC-0011 · PRJ-01 · PRJ-05 §3 · PRJ-06 · PRJ-08 §2

## Contexto

O acervo já prevê exemplos, mas cada um nasceu solto na tarefa que precisou dele:

- ADR-0002 item 6 e ADR-0017 desenham `examples/<framework>/`: um exemplo executável por framework.
- A BE-F1-015 cria `examples/library/main.go` no módulo raiz.
- A BE-F2-006 cria `examples/nethttp/main.go` no módulo raiz e `examples/chi/` como módulo próprio.
- As BE-F2-007 e BE-F2-009 criam `examples/gin/`, `examples/echo/`, `examples/fiber/` e `examples/fasthttp/`, cada um com `go.mod`.
- A BE-F2-010 descobre tarde que os exemplos precisam da flag `-token` e da linha `listening on` para o teste ponta a ponta, e registra isso como lacuna.

O resultado é que não há forma comum, nem lugar para os comandos de uso, nem relatório de exemplo que mostre ao leitor o que a ferramenta entrega. PRJ-01 mede o custo de adoção pelos exemplos de `examples/`, e o owner pediu que eles tragam código, comandos e relatórios num formato único.

Duas restrições pesam:

- O módulo raiz só depende da biblioteca padrão, de `github.com/google/pprof/profile` e de `golang.org/x/exp/trace` (PRJ-05 §3). Um exemplo que importe chi, gin ou fiber não pode ficar no módulo raiz.
- Um relatório de perfil real muda a cada execução: as amostras de CPU e os bytes alocados variam. Um relatório gravado não pode ser comparado byte a byte.

## Decisão

1. **Um exemplo, uma pasta.** Todo exemplo de uso fica em `examples/<nome>/`. `<nome>` é minúsculo, em inglês e com hífen (`defect-cpu`, `auth-prefix`), e diz o que o exemplo mostra (RFC-0016 §5 R1). Exemplo fora de `examples/` só existe como exemplo godoc (`example_test.go`, PRJ-08 §7).
2. **Módulo próprio, sempre.** Cada `examples/<nome>/` tem `go.mod` próprio, com `replace` para a raiz (e para o satélite que usa, como `adapters/gin`). Isso vale também para os exemplos que só usam a biblioteca padrão. O módulo raiz nunca ganha dependência por causa de um exemplo (PRJ-05 §3, ADR-0017). Os exemplos `library` (BE-F1-015) e `nethttp` (BE-F2-006), previstos no módulo raiz, passam a módulo próprio.
3. **Conteúdo obrigatório.** Cada pasta traz (RFC-0016 §3):
   - `main.go`: programa executável e curto, que mostra uma coisa só;
   - `README.md`: o que o exemplo mostra, para quem, os comandos para rodar e o que esperar de cada um, e como regravar os relatórios;
   - `output/`: os relatórios de exemplo nos formatos que a versão entrega (JSON desde a F1; HTML a partir da BE-F2-004; CSV, DOCX e PDF quando os exportadores da F3 existirem), e a saída dos comandos do README;
   - `example_test.go`: o teste que prova que o exemplo funciona.
4. **Relatórios gerados, nunca escritos à mão.** `output/` é regravado por `make examples-record`, nunca editado à mão, como os perfis gravados (`AGENTS.md` §6). O teste não compara bytes, porque os números variam. Ele confere invariantes: o relatório passa em `report.Validate`, traz os códigos de problema esperados na função e no arquivo esperados (ADR-0005), e o HTML não tem recurso externo (ADR-0009) (RFC-0016 §5 R4, R5).
5. **Comandos no README são executados.** Todo bloco de comando do README marcado como verificável é rodado pelo teste do exemplo ou pelo teste ponta a ponta, que confere a saída. Comando que não roda reprova (RFC-0016 §5 R6).
6. **Interface comum dos exemplos de servidor.** Todo exemplo que sobe um servidor aceita `-addr` (padrão `127.0.0.1:0`) e `-token`, e imprime `listening on <endereço>` na primeira linha. Sem `-token`, o autorizador aceita só `127.0.0.1`. Com `-token`, exige `Authorization: Bearer <token>`. Nenhum exemplo abre o endpoint sem autorizador (ADR-0011). Isso absorve a lacuna da BE-F2-010 (RFC-0016 §5 R3).
7. **Gate no CI.** `make examples` compila, roda `go vet` e testa (`go test -race -timeout 30s`) todo módulo de `examples/*/`, descobertos pela pasta, sem lista fixa. O CI roda `make examples` em cada PR (PRJ-08 §2). `make examples-record` não roda no CI.
8. **Exemplos até a F2.**

   | Exemplo | O que mostra | Tarefa |
   |---|---|---|
   | `library` | API de topo (`New`, `Run`) e o JSON | BE-F1-015 |
   | `analyze-offline` | `Analyze` sobre `.pprof` já coletados | BE-F1-017 |
   | `defect-cpu`, `defect-mem`, `defect-conc`, `defect-io` | programa com defeito plantado e o relatório que aponta a linha | BE-F1-017 |
   | `nethttp`, `chi` | montagem em `net/http` e chi | BE-F2-006 |
   | `gin`, `echo` | adaptadores | BE-F2-007 |
   | `fiber`, `fasthttp` | adaptadores | BE-F2-009 |
   | `auth-prefix` | autorização por token e montagem com prefixo atrás de proxy | BE-F2-011 |

   Os exemplos `otel` (F3) e `custom-detector` (F4) já previstos seguem este ADR quando nascerem.

## Estrutura de pastas

A árvore mostra os itens 1 a 3.

```
gopherscope/
└── examples/
    └── <nome>/                     # um exemplo (item 1)
        ├── go.mod                  # módulo próprio, replace para a raiz (item 2)
        ├── go.sum
        ├── main.go                 # o programa (item 3)
        ├── example_test.go         # invariantes e comandos do README (itens 4 e 5)
        ├── README.md               # o que mostra, comandos, saída esperada, como regravar
        └── output/                 # gerado por make examples-record (item 4)
            ├── report.json
            ├── report.html         # a partir da BE-F2-004
            └── commands.txt        # saída real dos comandos do README
```

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Um único módulo `examples/` com todos os exemplos | Junta as dependências de todos os frameworks num `go.mod`. Um exemplo de fiber passa a puxar gin, e uma atualização quebra todos. |
| Exemplos sem dependência externa no módulo raiz | Cria duas formas de exemplo. O `go.mod` do raiz entra no caminho de quem copia o exemplo, e a regra "nenhum exemplo no módulo raiz" fica mais simples de testar. |
| Relatório de exemplo comparado byte a byte | O perfil real varia a cada execução. O teste ficaria instável ou exigiria perfil fixo, e aí deixaria de mostrar o uso real. |
| Sem relatório gravado, só trechos no README | O owner pediu relatórios. O trecho escrito à mão envelhece sem que nada perceba. |
| Exemplos só na documentação (`docs/`) | Código que não compila no CI envelhece. PRJ-01 mede a adoção pelo exemplo executável. |

## Consequências

- **Positivas:**
  - o leitor encontra, por exemplo, o código, o comando e o relatório real que o comando produz;
  - o CI impede que exemplo ou comando envelheçam;
  - a interface comum (`-addr`, `-token`, `listening on`) deixa o teste ponta a ponta da BE-F2-010 sem lacuna.
- **Negativas / custos:**
  - o número de módulos cresce: até a F2 são 14 `go.mod` de exemplo, mais os satélites;
  - `make examples` fica mais lento à medida que entram exemplos;
  - `output/` aumenta o diff quando é regravado.
- **Neutras:** os adaptadores e o núcleo não mudam. A decisão é só sobre onde e como os exemplos vivem.
- **Impacto em outros documentos:** RFC-0016 (desenho). PRJ-05 §3 (comentário da árvore). Plano: BE-F1-015 (o exemplo `library` passa a módulo próprio); BE-F1-017 e BE-F2-011 (novas); BE-F2-006, BE-F2-007 e BE-F2-009 (exemplos no formato de RFC-0016); BE-F2-010 (a lacuna do `-token` deixa de existir); BE-F2-001 e BE-F2-010 (dependências). ADR-0002 item 6 e ADR-0017 continuam valendo. Este ADR detalha a forma de `examples/` sem mudar aquelas decisões.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta. Exemplos não são API pública, e mudar a forma de `examples/` não afeta quem usa a biblioteca.
- **Gatilhos:**
  - (a) `make examples` passa de 5 minutos no CI: avaliar cache de módulos ou divisão em jobs;
  - (b) um relatório de exemplo precisa de comparação exata, por exemplo para documentação gerada: avaliar perfil fixo só para aquele exemplo;
  - (c) o número de exemplos passa de 25: avaliar subpastas por tema.
