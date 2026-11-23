# PRJ-08 — Qualidade e testes

**Projeto GopherScope** · v0.1 (proposta) · 2026-11-22 · Origem: skill `engenheiro-senior-golang` indicada pelo owner

## 1. Princípio

Evidência antes de afirmação. Um detector só existe quando há um programa que tem o defeito e um teste que prova que o detector o encontra na linha certa.

## 2. Gates do CI

| Gate | Comando | Limiar |
|---|---|---|
| Testes unitários | `go test -race -timeout 30s -coverprofile=coverage.out ./...` | todos passam |
| Cobertura | `go tool cover -func=coverage.out` | 98% no módulo raiz |
| Integração | `go test -tags=integration -race -timeout 30s ./...` | todos passam |
| Lint | `go vet ./...`, `gofmt -l .`, `golangci-lint run ./...` | sem achado |
| Módulos | `go mod tidy && go mod verify` em cada módulo | sem diferença |
| Arquitetura | teste que confere as regras de PRJ-05 §3 | sem violação |
| Vulnerabilidade | `govulncheck ./...` | sem achado alcançável |
| Acervo | `python3 Arch/_tools/check_ids.py Arch`, `python3 Arch/Plano/check_order.py Arch/Plano/Backend` | exit 0 |

Regras de nome de arquivo: unitário `<arquivo>_test.go`, benchmark `<arquivo>_benchmark_test.go`, integração `<arquivo>_integration_test.go`. Todo `go test` roda com `-race` e `-timeout 30s`; a exceção é o benchmark de desempenho. O teste de integração que coleta perfil de CPU por janela usa janela curta (1 a 2 s) para caber no limite.

## 3. Como se testa um detector

Três camadas, da mais rápida para a mais fiel:

| Camada | O que é | Para quê |
|---|---|---|
| **Perfil sintético** | `ProfileView` montado à mão no teste | cada regra, cada limiar, cada caso de borda; determinístico |
| **Perfil gravado** | arquivo `.pprof` em `testdata/`, colhido de um programa-cobaia e versionado | regressão: o formato real do perfil, com os nomes de função reais da versão do Go |
| **Programa-cobaia ao vivo** | `internal/testprog/<defeito>`: programa mínimo com o defeito plantado numa linha marcada com `// gopherscope:expect <código>` | integração: coleta de verdade e confere que o problema aponta a linha marcada |

Para cada problema do catálogo (PRJ-04 §3) existem obrigatoriamente:

1. um caso que dispara (o defeito plantado);
2. um caso que **não** dispara (a versão corrigida do mesmo programa);
3. um caso no limiar exato.

Perfis gravados são refeitos a cada versão nova do Go suportada, porque os nomes de função do runtime mudam (PRJ-12 §2 V9).

## 4. Testes de exportação

| Formato | Verificação |
|---|---|
| CSV | relê com `encoding/csv` e compara com o `Report`; caso de injeção de fórmula |
| DOCX | abre como ZIP, valida que cada parte XML é bem formada e que os problemas estão no texto |
| PDF | confere cabeçalho `%PDF-`, número de páginas e extração de texto dos títulos |
| HTML | interpreta com um parser HTML, confere que não há URL externa e que todo problema tem âncora |

## 5. Benchmarks e custo

Depois da cobertura, benchmarks de análise (`ns/op` e `allocs/op` por megabyte de perfil) e um teste de custo que mede o processo com e sem sessão ativa (PRJ-09 §2).

## 6. Formato do critério de aceite

Todo critério de tarefa traz **comando** e **resultado observável**. Exemplo: "`go test -race -run TestGoroutineLeakLive ./detector/conc/...` passa e o problema aponta `internal/testprog/goleak/main.go:27`". "Funciona" não é critério.
