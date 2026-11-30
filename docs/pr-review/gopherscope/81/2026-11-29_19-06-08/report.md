# Code Review — PR #81

**PR:** [BE-F4-008: v1.0.0 (sem tag)](https://github.com/fsvxavier/gopherscope/pull/81)
**Merge:** `feat/BE-F4-008` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-29 19:06:08

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 3       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **7**.

---

## 🟠 Alto (1)

### [A1] Gate de mutação continua em 80%; ADR-0019 item 4 e o Aceite da tarefa exigem 90% a partir da v1.0.0 (MS-04)  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** conferência do Aceite da BE-F4-008 contra o ADR-0019
- **Área:** `tools/mutation/run.sh:12 · .github/workflows/mutation.yml:3 · Arch/ADR/backend/ADR-0019-mutation-testing-nos-detectores.md (item 4)`

**📋 Descrição**

O ADR-0019 item 4 fixa eficácia mínima de 80% até MS-03 e 90% a partir de MS-04 (v1.0.0). O Aceite da BE-F4-008 repete: mutation testing >= 90% em detector/**. O PR muda o --timeout-coefficient para 10, mas MUTATION_PISO continua 0.80 (run.sh:12) e o comentário do workflow diz piso 0.80. Não há medição de eficácia por pacote registrada no PR. O gremlins v0.6.0 entra em pânico (error, this is temporary) na execução local do worktree, então a eficácia não pôde ser confirmada nesta revisão.

**💥 Impacto**

A tag v1.0.0 pode sair com o gate abaixo do que o ADR exige, e sem prova de que detector/** chega a 90%.

**🔁 Como reproduzir**

grep -n piso tools/mutation/run.sh .github/workflows/mutation.yml; comparar com o item 4 do ADR-0019.

**✅ Exemplo de correção**

```
piso=${MUTATION_PISO:-0.90}  # ADR-0019 item 4, a partir do MS-04; rodar o job diário antes da tag e anexar a eficácia por pacote à entrega. Se algum pacote ficar abaixo de 90%, o owner decide: triar sobreviventes ou registrar exceção por nota de revisão no ADR-0019.
```

**🧪 Testes de regressão**

tools/mutation/gate_test.sh com caso de pacote em 0.85: passa com piso 0.80 e reprova com piso 0.90.

**🔎 Validação**

Leitura do ADR-0019 item 4, do Aceite em BE-F4-008.md:64 e de run.sh:12. Execução local do gremlins falhou duas vezes com panic em executor.go:165 (ambiente do worktree). Mutação manual de 7 operadores de fronteira em detector/rt/gc.go e parallel.go: os 7 foram mortos pelos testes de boundary_test.go, o que indica asserções reais; --timeout-coefficient 10 é legítimo (flag existe no v0.6.0 e converte TIMED OUT em morto ou vivo, sem tirar mutante da conta).

---

## 🟡 Médio (3)

### [M1] Gate da F4 'nenhum a medir em PRJ-09 §2' não é atendido: as pendências foram reescritas como 'Not measured in v1.0.0' e saíram do alcance de TestNoTODOInPublicDocs  ·  🟡 Médio · P1

- **Estado:** Confirmado
- **Origem:** roadmap.md §4 (gate F4) contra docs/overhead e NEXT_STEPS §3
- **Área:** `docs/overhead.md:143,149,151 · NEXT_STEPS.md:§3 · Arch/Projeto/PRJ-09*.md:21,32 · internal/archtest/release_test.go:110`

**📋 Descrição**

O gate da F4 pede nenhum 'a medir' em PRJ-09 §2. Três medições seguem sem ser feitas (meta de custo, perfil grande, pausa stop-the-world de goroutine). O PR as registra de forma honesta em NEXT_STEPS §3 e nos três idiomas de docs/overhead, mas troca o texto para 'Not measured in v1.0.0; see NEXT_STEPS.md §3', que não casa com openMarkers, e PRJ-09 §2 ainda traz '[não verificado]' (linha 21) e 'não medido' (linha 32). O teste passa porque a frase foi mudada, não porque a pendência fechou.

**💥 Impacto**

O critério de saída da F4 não está cumprido à letra; o verde de TestNoTODOInPublicDocs não prova o gate.

**🔁 Como reproduzir**

grep -n 'Not measured' docs/overhead.md; grep -n 'não verificado\|não medido' Arch/Projeto/PRJ-09*.md

**✅ Exemplo de correção**

```
Opção 1: medir os três itens (go-performance-evidence) e fechar. Opção 2 (recomendada se o owner aceita): registrar a exceção ao gate F4 no roadmap.md §4 / PLANO_STATUS.md com decisão datada do owner, e incluir 'Not measured|Não medido|No medido' em openMarkers com allowlist explícita do link para NEXT_STEPS §3.
```

**🧪 Testes de regressão**

Em release_test.go, teste que conta as ocorrências de 'NEXT_STEPS' ligadas a 'Not measured' e falha se divergirem da lista de NEXT_STEPS §3.

**🔎 Validação**

Leitura de roadmap.md:66, docs/overhead.md:143-151, NEXT_STEPS.md §3 e release_test.go:110. Passo 7 item (2) do Passo 7 fica 'não atendido, registrado'.

---

### [M2] O dourado do esquema v1 não congela os campos opcionais (omitempty): actor, error, flame/children, note, subtype, suppress_reason, suppress_rule  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** foco: report/schema_test.go congela o JSON de DER-02
- **Área:** `report/testdata/schema_v1.golden.json · report/report_test.go:67 (goldenReport) · report/finding.go:154,171,172,187 · report/report.go:87,100,139,152`

**📋 Descrição**

Os campos com omitempty só aparecem no JSON quando preenchidos. goldenReport não os preenche, então o dourado não tem nenhuma das chaves actor, error, flame, children, note, subtype, suppress_reason, suppress_rule (grep com contagem 0 em todas). Renomear ou mudar o tipo de qualquer delas não faz TestSchemaV1Golden falhar, embora o api-stability.md §2 item 3 prometa que nenhum campo é renomeado.

**💥 Impacto**

A promessa de JSON estável fica sem prova para 8 campos do contrato; uma quebra passaria no CI.

**🔁 Como reproduzir**

for k in actor children error flame note subtype suppress_reason suppress_rule; do grep -c "\"$k\"" report/testdata/schema_v1.golden.json; done  (tudo 0). Renomear a tag json de Subtype e rodar go test ./report/: passa.

**✅ Exemplo de correção**

```
Acrescentar a TestSchemaV1Golden um segundo relatório (goldenReportFull) com Actor, Error, Flame com Children, Evidence.Note, Subtype e Suppressed com SuppressReason/SuppressRule, e um segundo dourado schema_v1_full.golden.json.
```

**🧪 Testes de regressão**

TestSchemaV1GoldenOptional: serializa o relatório completo e compara com o segundo dourado; falha ao renomear qualquer tag json dos 8 campos.

**🔎 Validação**

Contagem 0 no dourado para os 8 campos; as tags existem em finding.go e report.go nas linhas citadas.

---

### [M3] Passo 7: os itens de '§10 Abertos' dos RFCs têm dono, mas vários não têm decisão e alguns estão desatualizados; a revisão de en-US pedida 'antes da v1.0.0' está pendente  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Passo 7 item (7) da BE-F4-008
- **Área:** `Arch/RFC/RFC-0015-texto-humanizado-dos-problemas.md:170-175 · RFC-0010:100 · RFC-0013:86 · RFC-0014:194-200 · RFC-0016:186-190 · RFC-0004:94 · RFC-0005:95 · RFC-0006:105 · RFC-0007:84 · RFC-0011:92-95`

**📋 Descrição**

Todo item aberto cita um dono (owner ou dono construtor), então 'sem dono' não ocorre. Mas ficam sem decisão registrada: identidade visual (RFC-0010), distribuição do binário (RFC-0013), nomes dos atributos gopherscope.*, sinal de profiles do OTel e chaves de rótulo (RFC-0014), formato de output/ e exemplos de trace e gorilla/mux (RFC-0016), cores/contagem de núcleos e a revisão de en-US por nativo 'antes da v1.0.0' (RFC-0015; NEXT_STEPS §4 a lista como débito). Parecem já resolvidos no código e sem baixa no RFC: lista de bibliotecas (RFC-0004), estados do dump (RFC-0006), drivers do catálogo sql (RFC-0007), biblioteca de PDF (RFC-0011, exporters/pdf existe). map_growth no Go 1.27.4 (RFC-0005) segue aberto.

**💥 Impacto**

O critério (7) não pode ser marcado como cumprido sem o owner decidir ou diferir cada item.

**🔁 Como reproduzir**

for f in Arch/RFC/RFC-*.md; do sed -n '/^## 10. Abertos/,/^### 10.1/p' $f; done

**✅ Exemplo de correção**

```
Para cada item: decisão do owner em §10.1 do RFC (o RFC aceito muda por revisão registrada), ou 'adiado para v1.x' com link para NEXT_STEPS. Riscar os itens já resolvidos no código.
```

**🧪 Testes de regressão**

python3 Arch/_tools/check_ids.py Arch continua verde após as revisões; opcional: validador que falha em item de §10 sem marca de resolvido ou adiado.

**🔎 Validação**

Leitura da seção '10. Abertos' dos 16 RFCs. ADRs: os 25 estão '✅ Aceito' (grep em Arch/ADR/backend/ADR-*.md linha 3), item (4) verificado. O índice do README de ADR cita só ADR-0001..0023 no texto de estado, mas os 24 e 25 também estão aceitos.

---

## 🔵 Baixo (3)

### [B1] CHANGELOG não lista as mudanças incompatíveis desde a v0.3.0  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Passo 6 da BE-F4-008
- **Área:** `CHANGELOG.md:30-33`

**📋 Descrição**

O Passo 6 pede 'mudanças incompatíveis desde a v0.3.0'. A seção diz que a comparação não foi feita porque a v0.3.0 não tem tag. É honesto, mas a lista fica vazia e transfere a conferência ao owner.

**💥 Impacto**

Leitor do CHANGELOG não sabe o que mudou de incompatível entre as linhas v0.x e v1.0.0.

**🔁 Como reproduzir**

Ler CHANGELOG.md, seção 1.0.0, 'Mudanças incompatíveis'.

**✅ Exemplo de correção**

```
Comparar api/*.txt com a superfície do commit da BE-F3-011 (git show <commit>:... + go run ./tools/apicheck -root <worktree>) e listar as diferenças.
```

**🧪 Testes de regressão**

Não se aplica (documentação).

**🔎 Validação**

Leitura do CHANGELOG; git tag --list não mostra v0.3.0.

---

### [B2] apicheck reprova qualquer diferença (inclusive acréscimo) e a superfície é sintática; a mensagem '11 módulos' conta codes.txt  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** foco: tools/apicheck
- **Área:** `tools/apicheck/main.go:430-470 · tools/apicheck/main.go:1-9`

**📋 Descrição**

make apicheck compara texto: um acréscimo exportado também falha até rodar apicheck-update. Isso é coerente com o item 4 da promessa (cada acréscimo aparece em api/*.txt no mesmo PR), mas a ferramenta não separa acréscimo de mudança incompatível; a distinção fica na revisão do diff de api/*.txt. A tarefa previa go/packages + go/types; a implementação usa go/parser (só biblioteca padrão), sem resolver tipos entre pacotes. A saída 'apicheck: 11 módulos conferem' conta 10 módulos mais codes.txt.

**💥 Impacto**

Baixo: determinismo e idempotência confirmados; a diferença de rigor fica documentada no cabeçalho do arquivo.

**🔁 Como reproduzir**

Acrescentar func Zzz() em event.go e rodar go run ./tools/apicheck: exit 1. Remover ActorFrom: exit 1. go run ./tools/apicheck -update duas vezes: git status limpo.

**✅ Exemplo de correção**

```
Texto final: '%d arquivos conferem' ; opcional: no modo de comparação, imprimir linhas removidas separadas das acrescentadas.
```

**🧪 Testes de regressão**

main_test.go já tem TestAPISurfaceUnchanged, TestNoInternalLeak e TestEveryExportedHasDoc (verdes).

**🔎 Validação**

Execução local das três sondagens acima, com o tree restaurado depois.

---

### [B3] Tabela de verificação de docs/api-stability.md (inglês) sem a nota de GOPHERSCOPE_RELEASE=1 que as versões pt-BR e es-ES têm; indentação do comentário em run.sh  ·  🔵 Baixo · P3

- **Estado:** Corrigido
- **Origem:** foco: fatos iguais nos 3 idiomas
- **Área:** `docs/api-stability.md:§4 · tools/mutation/run.sh:47-53`

**📋 Descrição**

A linha 'Satellites published without replace' da §4 em inglês não citava GOPHERSCOPE_RELEASE=1, ao contrário das outras duas. O comentário e o if do gremlins em run.sh estavam com indentação inconsistente.

**💥 Impacto**

Divergência mínima entre idiomas; leitura do script.

**🔁 Como reproduzir**

diff dos conjuntos de trechos entre api-stability.md e api-stability.pt-BR.md.

**✅ Exemplo de correção**

```
Corrigido no commit desta revisão (nota adicionada em inglês; indentação ajustada).
```

**🧪 Testes de regressão**

TestNoTODOInPublicDocs e TestModulesRequireSameRoot verdes após a correção.

**🔎 Validação**

go test ./internal/archtest/ ok; bash -n tools/mutation/run.sh ok.

---


## ❌ Descartados (falsos-positivos)

### [D1] TestNoReplaceInPublishedModules com skip pode mascarar replace

- **Área:** `internal/archtest/release_test.go:66-69`

**Motivo:** Decisão do owner (GOPHERSCOPE_RELEASE=1); a mensagem de skip nomeia o passo e a variável; NEXT_STEPS §1 e api-stability §5 documentam o passo; TestModulesRequireSameRoot roda sempre.

---

### [D2] Links dos docs i18n apontam para outro idioma

- **Área:** `docs/api-stability.*.md · NEXT_STEPS.*.md · docs/go-versions.*.md · docs/overhead.*.md · README.*.md`

**Motivo:** Conferido por script: só o seletor de idiomas da linha 3 aponta para outros idiomas; os demais links são do mesmo idioma.

---

### [D3] Símbolos suspeitos (Event.Parent, ActorFrom/WithActor, trigger helpers) incoerentes com api/*.txt

- **Área:** `api/gopherscope.txt · NEXT_STEPS.md:33-35`

**Motivo:** Estão em api/gopherscope.txt (linhas 10, 17, 49-50, 86) e NEXT_STEPS §2 os declara dentro da promessa até decisão do owner, sem constar da tabela 'fora da promessa' de §6: coerente com a pendência.

---

### [D4] Ordem do release incorreta

- **Área:** `docs/api-stability.md §5 · NEXT_STEPS.md §1`

**Motivo:** Ordem tag raiz, tirar replace e require v1.0.0 nos satélites, tag dos satélites, igual nos três idiomas e coerente com o teste.

---


## Complemento da rodada (AGENTS.md §5)

- **Revisado:** PR #81, branch `feat/BE-F4-008`, tarefa BE-F4-008, HEAD revisado `c0d9c77`; correções pequenas da revisão no commit seguinte (`78a229e`). Sem tag `v1.0.0` local nem no remoto.
- **Veredito: aprovado com ressalvas.** Ressalvas para o owner antes de criar a tag: A1 (piso de mutação 80% contra 90% do ADR-0019), M1 (gate F4 "a medir" não cumprido à letra), M2 (dourado sem os campos opcionais), M3 (§10 Abertos dos RFCs).
- **Comandos (todos exit 0):** `make build test lint archtest doc-check acervo-check coverage-check rbcheck tidy-check apicheck record-check` (cobertura 98,7%, limiar 98%; rbcheck 22 códigos e 22 guias; apicheck 11 arquivos conferem; record-check 166 entradas; acervo 60/60 tarefas). `go test -tags=integration -run TestReferenceHealthy ./internal/testprog/reference/` ok (serviço de referência sem problema high). `make examples` não rodado, por pedido.
- **apicheck:** `-update` idempotente (git status limpo); acréscimo e remoção de símbolo exportado reprovam com exit 1.
- **Mutação:** `gremlins unleash` local falhou com panic `error, this is temporary` (executor.go:165) no worktree; eficácia não medida. Mutação manual de 7 operadores em `detector/rt/gc.go` e `parallel.go`: 7 mortos pelos testes de `boundary_test.go`.
- **Documentação do código (§7):** `apicheck` inclui `TestEveryExportedHasDoc` (verde); `make doc-check` verde.
- **Não conferido:** testes manuais de DOCX e PDF (registro do owner em RFC-0011 §10.1, não relido nesta rodada); `go vet`/`govulncheck` por módulo satélite além do que `make` cobre; `make e2e`.
