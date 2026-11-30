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
| Ao vivo com Docker (ADR-0022) | `make live`, módulo `tests/live` com `-tags=live` | todos passam; sem Docker, pulo com motivo; com `LIVE_REQUIRED=1`, reprova |
| Lint | `go vet ./...`, `gofmt -l .`, `golangci-lint run ./...` | sem achado |
| Módulos | `go mod tidy && go mod verify` em cada módulo | sem diferença |
| Arquitetura | teste que confere as regras de PRJ-05 §3 | sem violação |
| Vulnerabilidade | `govulncheck ./...` | sem achado alcançável |
| Acervo | `python3 Arch/_tools/check_ids.py Arch`, `python3 Arch/Plano/check_order.py Arch/Plano/Backend`, `python3 Arch/Plano/check_tarefas.py Arch/Plano/Backend` | exit 0 |
| Mutação (job diário, não por PR) | go-gremlins sobre `analysis/**` e `detector/**` (ADR-0019) | eficácia ≥ 80% em `detector/**` até MS-03, ≥ 90% a partir de MS-04; `analysis/**` informativo |
| Documentação | lint de comentários do `golangci-lint` e verificação de cabeçalho de arquivo (§7) | sem achado |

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

## 7. Documentação do código

Numa biblioteca, o godoc é a documentação do produto: é o que a pessoa lê em pkg.go.dev antes de embutir o GopherScope. Código sem documentação não está pronto (`AGENTS.md` §2).

**Padrão.** O de https://go.dev/doc/comment (sucessor de https://go.dev/blog/godoc; em diferença entre os dois, vale o mais recente).

1. **Todo identificador exportado** tem comentário imediatamente acima da declaração, sem linha em branco, começando pelo nome (`Run collects…`). Função não exportada também tem, quando contém regra de detector ou lógica que não é óbvia.
2. **Todo pacote** tem comentário `Package <nome> …` num único arquivo, `doc.go`, dizendo a etapa do pipeline (PRJ-05 §2) e o ADR que o rege (já exigido em BE-F0-001).
3. **Todo arquivo `.go`** começa com um comentário de cabeçalho que diz o que ele contém, separado da cláusula `package` por uma linha em branco, para não virar comentário de pacote.
4. **Regra de detector** é documentada no tipo ou na função que a implementa: o que dispara, de onde vem (`RFC-0004 §5 R1`) e o nome do limiar (ADR-0013), com um exemplo numérico. Regra sem RFC de origem é furo do acervo, registrado na entrega.
5. **Depreciação** em parágrafo iniciado por `Deprecated:`, com o substituto. A partir de MS-04 (v1.0.0), nada exportado é removido sem passar por `Deprecated:`.
6. **Exemplos** executáveis (`Example…` em `_test.go`) para `New`, `Run`, `Analyze` e `Handler`, que aparecem no pkg.go.dev e rodam como teste.

**API HTTP.** As rotas e o JSON de `httpapi` são contrato de RFC-0009 §4.2 e DER-02; não há gerador de OpenAPI no módulo raiz, porque traria dependência proibida (PRJ-05 §3). Mudança de rota ou de campo entra por revisão registrada em RFC-0009 §10.1 ou DER-02.

**Idioma.** O idioma dos comentários godoc, dos cabeçalhos de arquivo e dos `README.md` de pacote é **perguntado ao owner** pelo agente antes de BE-F0-001 (`AGENTS.md` §0), registrado no `README.md` da raiz, e não muda no meio do projeto. Na pergunta, o agente lembra que a biblioteca é pública e lida no pkg.go.dev, o que pesa a favor do inglês; documentos do acervo e interação continuam em pt-BR.

**Verificação.** Lint de comentários do `golangci-lint` ligado em BE-F0-002 (o nome exato dos linters é conferido na tarefa `[não verificado: linters de documentação disponíveis na versão fixada]`); um script do CI confere que todo `.go` começa por comentário; a revisão confere o item 4.
