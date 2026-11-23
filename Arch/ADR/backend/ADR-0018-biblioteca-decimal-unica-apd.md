# ADR-0018 — Biblioteca decimal única: `cockroachdb/apd/v3`, só dentro de `pkg/decimal`; as demais são proibidas

- **Status:** 🟡 Proposto (aguarda aceite do owner)
- **Data:** 2026-11-23
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** determinação do owner em 2026-11-23 (regra de mesmo teor do projeto de origem)
- **Referências:** ADR-0003, ADR-0014, ADR-0017 · `AGENTS.md` §3 · DER de convenções (DER-01) · PRJ-05, PRJ-08, PRJ-12
- **Nota de revisão (2026-11-23, origem):** a primeira versão de `Arch/ADR/README.md` §3 listava "decimal de precisão arbitrária" entre as decisões do projeto de origem sem equivalente aqui. O owner determinou que a regra da biblioteca decimal vale neste projeto; a linha foi retirada de lá e a decisão está neste ADR.

## Contexto

O owner determinou que o projeto tenha definida a mesma regra do projeto de origem: a biblioteca decimal é uma só, e as alternativas são proibidas em todo pacote, teste e fixture, e nem como dependência direta do `go.mod`.

Hoje o GopherScope não tem aritmética decimal exata: contagens, bytes e durações são inteiros de 64 bits, e frações de perfil são estatística em `float64` com quatro casas na saída (DER-01 §1). A regra existe para o dia em que isso mudar (por exemplo, estimativa de custo em dinheiro a partir de CPU e memória) e para impedir que uma biblioteca decimal entre por conveniência num teste ou numa fixture.

Conferido em 2026-11-23 no proxy de módulos do Go: `github.com/cockroachdb/apd/v3` está na v3.2.3 (2026-03-23) e declara `go 1.17`, compatível com a versão mínima do projeto (ADR-0012).

## Decisão

1. **Uma biblioteca.** A única biblioteca decimal permitida é `github.com/cockroachdb/apd/v3`.
2. **Um ponto de entrada.** `apd` só é importado pelo pacote `pkg/decimal` do módulo raiz, que expõe o tipo e as operações de que o projeto precisar. Nenhum outro pacote, de nenhum módulo do repositório, importa `apd` direto.
3. **Proibidas.** `github.com/shopspring/decimal`, `github.com/ericlagergren/decimal`, `github.com/govalues/decimal`, `github.com/alpacahq/alpacadecimal`, `github.com/db47h/decimal`, `github.com/robaho/fixed` e `github.com/Rhymond/go-money` não entram em nenhum pacote, teste, fixture, exemplo ou ferramenta, nem como dependência direta de nenhum `go.mod` do repositório (raiz, adaptadores, exportador de PDF, integração com OpenTelemetry, CLI e exemplos).
4. **Sem dependência antes da hora.** `pkg/decimal` e o `require` de `apd` não são criados nesta linha de base, porque nenhum requisito pede aritmética decimal. Nascem na primeira tarefa que precisar, citando este ADR; a partir daí `apd` passa a ser a terceira dependência externa permitida no módulo raiz (ADR-0003; PRJ-05 §3 regra 1).
5. **Dinheiro nunca em ponto flutuante.** Se o projeto passar a representar valor monetário, ele é inteiro em menor unidade com a moeda ao lado, ou decimal de `pkg/decimal`; nunca `float64` nem `float32`. As frações estatísticas de perfil (`ratio`, `share`) continuam em `float64` (DER-01 §1) e não são alcançadas por esta regra.
6. **Imposição por máquina.** O teste de arquitetura reprova importação das bibliotecas proibidas em qualquer pacote, a presença delas como dependência direta em qualquer `go.mod` e a importação de `apd` fora de `pkg/decimal` (PRJ-05 §3 regra 5; BE-F0-002). O `depguard` do `golangci-lint` espelha a regra.

## Estrutura de pastas

Onde a biblioteca pode aparecer (§2, §4):

```
gopherscope/
├── go.mod                 # require de apd só depois da primeira tarefa que precisar (§4)
├── pkg/
│   └── decimal/           # único importador de github.com/cockroachdb/apd/v3 (§2); ainda não existe
└── internal/archtest/     # reprova as proibidas e apd fora de pkg/decimal (§6)
```

Nenhum outro diretório do repositório, em nenhum módulo, importa biblioteca decimal.

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Não registrar a regra, por não haver uso hoje | Contraria a determinação do owner, e a regra só protege se existir antes da primeira tentação de usar outra biblioteca num teste. |
| Criar `pkg/decimal` e adicionar `apd` ao `go.mod` desde já | Toda aplicação que importa o GopherScope passaria a carregar uma dependência sem uso (ADR-0003 limita o módulo raiz a duas). |
| `github.com/shopspring/decimal` ou outra da lista | Proibidas por determinação do owner; uma biblioteca só evita conversão entre tipos decimais e diferença de arredondamento. |
| `math/big` da biblioteca padrão (`big.Rat`, `big.Float`) | Não tem contexto de precisão e de arredondamento decimal; fica permitida para inteiro grande, não como substituta de decimal. |

## Consequências

- **Positivas:** regra igual à do projeto de origem; uma única semântica de arredondamento quando houver decimal; nenhuma biblioteca decimal entra por teste ou fixture.
- **Negativas / custos:** uma regra a mais no teste de arquitetura e no lint para um caso que ainda não ocorre; quem precisar de decimal tem de criar `pkg/decimal` antes de usar.
- **Neutras:** nenhum código nem dependência muda nesta linha de base; os tipos numéricos do relatório continuam os de DER-01.
- **Impacto em outros documentos:** `AGENTS.md` §3 ganha a proibição; PRJ-05 §3 ganha a regra 5; RFC-0001 §3.2 passa a citar cinco regras (§10.1); BE-F0-002 inclui as fixtures da regra 5; `Arch/ADR/README.md` §3 perde a linha de decimal.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta enquanto não houver uso; média depois (trocar a biblioteca exige mexer só em `pkg/decimal`).
- **Gatilhos:** (a) `apd/v3` ficar sem manutenção ou mudar de licença; (b) o Go ganhar decimal na biblioteca padrão; (c) primeiro requisito de valor monetário no produto.
