# Code Review — PR #81 (rodada 2)

**PR:** [BE-F4-008: v1.0.0 (sem tag)](https://github.com/fsvxavier/gopherscope/pull/81) · `feat/BE-F4-008` → `develop`
**Escopo:** commits depois de `4ce7495` e `e99957f..4ce7495` (rodada anterior: `2026-11-29_19-06-08`). Tarefa BE-F4-008, sem tag.
**Agente:** Claude Code · `claude-sonnet-5-5` · **Data:** 2026-11-29

## Veredito: aprovado com ressalvas

A1 (piso 0,90) e M2 (dourado completo) da rodada 1 estão resolvidos. Restam ressalvas de evidência (eficácia de mutação sem medição, p99 do trace não cumprido por decisão do owner). Três erros pequenos foram corrigidos no commit `b91e220`.

## Verificação (worktree `gopherscope-wt/BE-F4-008`)

| Comando | Resultado |
|---|---|
| `make build lint archtest doc-check acervo-check rbcheck tidy-check apicheck` | verdes (0 issues; apicheck: 11 módulos conferem) |
| `make test` | verde |
| `make coverage-check` | cobertura 98,7% (limiar 98%) |
| `go test -race -count=1` em detector, report, render/html, tools/overhead, tracex, analysis, archtest | verdes |

Não rodados por ordem do orquestrador: `make examples`, regravações, medição de custo. O gremlins não foi rodado.

## Achados

### Corrigidos nesta rodada (commit b91e220)
- **[R2-1] 🔵 Baixo** `docs/overhead{,.pt-BR,.es-ES}.md:199`, `PRJ-09:32`: o perfil sintético de 1 MB dizia "364 a 380 ms (mediana 371)"; o bruto (`docs/overhead/large-analysis.txt`) dá mínimo 361,07 e mediana 369,6. Corrigido para "361 a 380 (mediana 370)". Medianas dos traces (124,9 e 75,9) arredondadas para 125 e 76 nos 3 idiomas e no PRJ-09. Os números continuam iguais nos 3 idiomas.
- **[R2-2] 🔵 Baixo** `NEXT_STEPS.md:43`: bullet novo estava em português dentro do arquivo em inglês. Traduzido.
- **[R2-3] 🔵 Baixo** `detector/detector_test.go` (comentário de equivalentes): citava `options.go` como se fosse de `detector/`; `WithDetectors` recusa código repetido em `options.go:151` da raiz. Texto ajustado.

### Abertos
- **[R2-4] 🟡 Médio, P1 antes da tag** Eficácia de mutação >= 90% não foi medida: o piso foi para 0,90 (`tools/mutation/run.sh`, `mutation.yml`), mas não há eficácia por pacote registrada. Antes da tag, rodar o job diário e anexar a eficácia por pacote; pacote abaixo de 90% pede triagem ou exceção em nota de revisão do ADR-0019. Os equivalentes registrados em `detector/detector_test.go:649-660` conferem com o código lido: merge.go 34/37 foram corretamente retirados da lista (o teste `TestMergeUnknownRankKeepsFirst` mata `>` para `>=`, pois postos fora da escala valem 0); 50/53/56/59/62 ficam sob `ra != rb`/`a.Code != b.Code`; detector.go 47/96 e thresholds.go 99 dependem de códigos/nomes únicos (`Register` entra em pânico com repetição, `WithDetectors` recusa); symbols.go:139 só difere com nome começando em ponto. Linhas e colunas citadas conferem. Não rodei o gremlins, então "equivalente" é por leitura, não por mutação.
- **[R2-5] 🟡 Médio** p99 de 10% não cumprido no `uso-trace` (+32,3% na r3, deriva −5%; +20,9% na r2 dentro da deriva; `uso-cpu` +57,7% na r2 dentro da deriva de +67%). Decisão do owner: investigar em tarefa F5 antes da v1. Registrado de forma honesta em §7.1, PRJ-09 §2 e NEXT_STEPS §3 (3 idiomas). Ressalva: a tarefa F5 ainda não existe no Plano (fases vão até F4); a v1.0.0 não deve ser taggeada sem ela criada e resolvida, ou sem exceção datada no gate F4 do roadmap.
- **[R2-6] 🔵 Baixo** Método: o veredito "CPU cumprido (< 5 pontos)" tem Δ máximo de +4,53 com deriva da rodada de +4,7 (r1); o texto admite que não se separa do ruído, o que está correto, mas o título "cumprido" é mais forte que a evidência. Cada fase tem só 2 sessões, e o CPU por sessão do `uso-trace` é 2719 ms na r1 contra 262 e 269 ms nas r2 e r3 (outlier de 10x não explicado no texto lido). O Δ de +4,53 da r1 vem desse outlier; a mediana (+0,45) é a leitura representativa. Sugestão: dizer isso em §7.1.
- **[R2-7] 🔵 Baixo** `docs/overhead*.md` §5 (último bullet, "o owner não escolheu limiares") e §6 (leitura A/B apresentada como em aberto) estão desatualizados diante da decisão do owner registrada no fim da §6. Não corrigido; texto menor.

### Conferido sem achado
- STW: 12 números da tabela §7.2 batem com `stw-goroutine.txt` (limites inferior e superior, tempo por sessão, pausas por sessão, controle < 0,04 ms). Aviso de 100 mil goroutines: texto "cerca de 1 a 1,5 s" nos três `render/html/i18n/*.json` e RFC-0010 §10.1; faixa medida 1,08 a 1,52 s.
- Uso real: Δ, p99 e deriva por rodada batem com `uso-r1/2/3.md`; medianas das faixas conferem (+0,47 e +0,45).
- Dourado `report/testdata/schema_v1_full.golden.json`: o teste passa por igualdade de bytes e exige as 8 chaves opcionais; `Decode` lê de volta. Não pude confirmar que foi gerado por `-update` (o classificador negou regravar o arquivo); a igualdade byte a byte com a serialização atual vale como evidência.
- Status do Plano: `Tarefas/F4/BE-F4-008.md` segue "pendente"; nenhuma tag; MS-04 não fechado. `make apicheck` sem regressão de API.
