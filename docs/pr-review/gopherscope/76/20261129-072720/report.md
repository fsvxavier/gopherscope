# Code Review — PR #76

**PR:** [BE-F4-004: CLI gopherscope collect](https://github.com/fsvxavier/gopherscope/pull/76)
**Merge:** `feat/BE-F4-004` → `develop` · **Tarefa:** BE-F4-004 · **Modelo:** `claude-sonnet-5-5` · **Foco:** segurança do cliente HTTP, relatório, plano de coleta (RFC-0013 §5 R3/R4, §7)

**Veredito: aprovado com ressalvas.** Os achados A1 a A5 foram corrigidos nos commits `32faa95` e `89b4def` desta rodada; M1 fica registrado para tarefa própria.

## Resumo

| Severidade | Qtde |
| --- | --- |
| Alto | 2 (corrigidos) |
| Médio | 2 (1 corrigido, 1 aberto) |
| Baixo | 3 (2 corrigidos, 1 registrado) |

## Achados

### A1 — Alto, corrigido: nome de usuário da URL aparecia em stderr
`cmd/gopherscope/pkg/httpclient/httpclient.go` (Get). `u.Redacted()` mascara só a senha; `https://TOKEN@host` imprimia `TOKEN`. O `*url.Error` do `net/http` repetia a URL com o usuário. Correção: `noUserinfo(u)` e `errors.As` para usar só a causa. Teste: `TestErrorsHaveNoUserinfo` (falhava antes), `TestStderrHasNoCredentials`.

### A2 — Alto, corrigido: redirect https para http no mesmo host mantinha os cabeçalhos
`checkRedirect` só comparava `Host`. Com portas padrão (443 para 80) o `Authorization` seguia em claro. Correção: também remove quando o primeiro pedido é https e o destino não é. Teste: `TestRedirectDowngradeDropsHeader` (falhava antes).

### A3 — Médio, corrigido: `--out-dir` criado com 0755
`collect.go` (collectDir). Perfis e dumps de goroutine ficavam legíveis por outros usuários (arquivos já eram 0600). Agora `MkdirAll(dir, 0o700)`; diretório que já existe não é alterado. Teste: `TestOutDirPermissions`.

### A4 — Baixo, corrigido: cabeçalho com nome não canônico não era removido no redirect
Só na API do pacote (o CLI usa `Header.Add`, que canoniza). `New` agora canoniza os nomes. Teste: `TestRedirectDropsNonCanonicalHeader` (falhava antes).

### A5 — Baixo, corrigido: `Content-Length` acima do limite só era detectado depois de ler 256 MiB
`Get` recusa antes de ler o corpo. Teste: `TestContentLengthOverLimit` (falhava antes). O limite continua valendo para corpo sem tamanho declarado e para corpo descomprimido (`LimitReader`).

### M1 — Médio, aberto (fora de `Arquivos:`): `analysis/bundle.go:113` e o dump do goroutine
(a) Com `TakenAt` zero (o CLI nunca o passa), `x.TakenAt.After(b.dumpAt)` é falso: vale o PRIMEIRO dump, não o mais recente, ao contrário do que RFC-0013 §10.1 (2026-11-29) afirma. Em `goroutine-growth` o dump usado é o do primeiro retrato. (b) Cada `Input` só com `Text` também passa por `parse(x)` e gera o aviso `perfil goroutine goroutine.txt ignorado: ... empty input file` em toda coleta com goroutine. Proposta: `!x.TakenAt.Before(b.dumpAt)` e pular o `parse` quando `len(x.Data)==0 && len(x.Text)>0`; cuidado com `analyze_test.go:471` (dump sozinho espera código 2). Tarefa própria ou correção do texto do RFC.

### B1 — Baixo, registrado: Referer
O `net/http` envia `Referer` com a URL do pedido anterior (sem senha) no redirect; o host do segundo salto vê o caminho `/debug/pprof/...`. Sem credencial; aceito.

### B2 — Baixo, registrado: `--user-pkg` com valor iniciado por `-`
`collect` repassa os valores a `analyzeWith` como argumentos; um valor `-x` seria lido como flag. Sem escalonamento (entrada do próprio usuário).

## Conferência dos pontos pedidos

1. Cliente HTTP: redirect para outro host remove todos os cabeçalhos do usuário (`TestRedirectDropsHeader`); https para http, A2; limite de bytes, A5 e `TestGetLimit`; prazo cobre corpo lento (`TestSlowBodyTimesOut`, novo; `http.Client.Timeout` inclui o corpo); só http e https (`TestOnlyHTTP`, `file:`, `gopher:`, `ftp:`); erros sem token, A1; nenhum cabeçalho em stderr nem relatório (`TestHeaderNeverLogged`, `TestReportHasNoTargetData`).
2. Relatório: `TestReportHasNoTargetData` confere que não há usuário, senha, token, cookie, host:porta, caminho `/debug/pprof`, diretório de saída nem hostname da máquina; `session.instance` vazio (`analyze.go:149`, BE-F3-008).
3. Plano: ordem, par de retratos, janela paralela só de cpu/block/mutex e `PairGap` conferem com RFC-0013 R3/R4 (`TestPlanPerRecipe`, `TestOneAtATime`). Proto e `debug=2` juntos não mudam nem duplicam `conc.*` (`TestGoroutineProtoAndDumpDoNotDuplicate`, par gravado goleak-chan). Ver M1 para o dump usado e o aviso espúrio.
4. Ctrl+C: cancela no próximo grupo e analisa o que já tem; arquivo só é gravado depois de ler o corpo inteiro, então não sobra parcial (`TestCtrlCLeavesNoPartialFile`). Arquivos 0600, diretório novo 0700 (A3).
5. AGENTS §3: o único `http.Client` fora de `examples/` está em `cmd/gopherscope/pkg/httpclient`; `make archtest` (regra r6, caso `r6_httpclient`) verde.
6. Flake `httpapi.TestGoroutineEnds`: a espera era 100 `Gosched()`, que sob carga não basta para a goroutine sair. Agora espera com prazo de 5 s e `Sleep(5ms)`; `-count=20 -race` verde. Commit separado `32faa95`.
7. Cobertura: raiz 98,7% (`coverage-check`); módulo `cmd/gopherscope` 98,9% (`httpclient` 97,4% isolado).

## Verificação

`make build lint archtest doc-check acervo-check test coverage-check tidy-check rbcheck`: todos com saída 0 (lint: 0 issues; acervo: 63 IDs, 60/60 tarefas). `(cd cmd/gopherscope && go test -race -timeout 30s -cover ./...)`: ok.

Skills: `.claude/skills/anti-hallucination/SKILL.md`, `.claude/skills/pr-review/SKILL.md`, `.claude/skills/golang-pprof-collect/SKILL.md` (a skill de coleta não foi lida a fundo; o plano foi julgado contra o RFC-0013 e o código).
