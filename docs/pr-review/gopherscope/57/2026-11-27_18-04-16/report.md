# Code Review — PR #57

**PR:** [fix: HandlerAt respeita X-Forwarded-Prefix com WithTrustProxy (M1 do PR #54)](https://github.com/fsvxavier/gopherscope/pull/57)
**Merge:** `fix/handlerat-forwarded-prefix` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 18:04:16

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 1       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **1**.

---

## 🔵 Baixo (1)

### [B1] 308 da barra final ignora X-Forwarded-Prefix e aponta para o caminho interno  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Segurança / sistema (ponto em aberto declarado)
- **Área:** `httpapi/basepath.go:104-110`

**📋 Descrição**

enter redireciona a montagem nua para mount+"/" sem consultar basePath. Com WithTrustProxy e proxy que reescreve /svc/gs para /internal/gs, GET /svc/gs chega como /internal/gs e recebe 308 com Location /internal/gs/, que o proxy não publica. O Location do POST /sessions já usa o prefixo público; o 308 não.

**💥 Impacto**

Quem digita o endereço público sem barra final cai em 404 no proxy e vê o caminho interno. Sem exposição de dados, sem open redirect (o alvo é o mount validado por cleanPrefix). Defeito herdado: não é regressão desta PR, que só deixou a inconsistência visível. Contorno: usar a barra final.

**🔁 Como reproduzir**

Montar HandlerAt("/internal/gs") com WithTrustProxy, enviar GET /internal/gs com X-Forwarded-Prefix: /svc/gs; Location = /internal/gs/ em vez de /svc/gs/.

**✅ Exemplo de correção**

```
Em enter, calcular o prefixo público antes do redirect: target := basePath(r, a.cfg, mount, r.URL.Path) + "/" (com fallback para mount). Exige teste novo e registro em RFC-0009 §10.1; fora do escopo desta correção.
```

**🧪 Testes de regressão**

TestMountBareRedirectUsesForwardedPrefix: com TrustProxy e cabeçalho, 308 para /svc/gs/; sem TrustProxy, 308 para a montagem; cabeçalho inválido ignorado.

**🔎 Validação**

Leitura de basepath.go:97-110: o redirect usa só mount. Não corrigido, conforme o pedido.

---


## ❌ Descartados (falsos-positivos)

### [D1] Cabeçalho forjado sem TrustProxy

- **Área:** `httpapi/basepath.go:50-57`

**Motivo:** Refutado: o cabeçalho só é lido com cfg.TrustProxy; TestMountIgnoresForgedHeader e TestForwardedPrefixNeedsTrust passam.

---

### [D2] Open redirect pelo cabeçalho sob HandlerAt

- **Área:** `httpapi/basepath.go:50-57`

**Motivo:** Refutado: o cabeçalho passa por cleanPrefix (A1 do PR #48); TestMountInvalidHeaderIgnored cobre //evil.example e tab embutido, com log httpapi.prefix.ignored.

---


## Veredito e verificações (AGENTS.md §5)

**Veredito: aprovado com ressalvas** (a ressalva é B1, defeito herdado, registrado e fora desta correção). Branch `fix/handlerat-forwarded-prefix`, commit `8a93b88`, correção fora da fila (achado M1 do PR #54, decisão do owner de 2026-11-27).

- Ordem em `httpapi/basepath.go`: `Config.BasePath` > `X-Forwarded-Prefix` (só com `TrustProxy`, validado por `cleanPrefix`, A1 do PR #48) > montagem de `HandlerAt` > diferença de caminho. Conferida na fonte. Nenhum `Location` absoluto ou de outro host: o prefixo sempre começa em `/` e não tem segmento vazio.
- Prova negativa: com `enter` voltando a copiar a montagem para `Config.BasePath`, falham `TestMountHeaderWins`, `TestExplicitBasePathBeatsMount`, `TestMountInvalidHeaderIgnored` e `TestMounts` (caso proxy-prefixed); `TestMountIgnoresForgedHeader` passa nos dois estados, como esperado (cobre a recusa sem confiança). Arquivo restaurado, árvore limpa.
- `make build test lint archtest doc-check acervo-check coverage-check rbcheck tidy-check`: todos com exit 0 (`check_tarefas`: 60/60; `rbcheck`: 22 códigos, 22 guias).
- `go test -race -timeout 30s -count=1` em adapters echo, echov4, fasthttp, fiber, fiberv2 e gin: ok.
- `GOFLAGS=-count=1 make examples`: exit 0. `output/` de `auth-prefix` sem `/home` nem `/mnt`; README e `main.go` coerentes (HandlerAt, sem `http.StripPrefix`).
- RFC-0009 §5 R3 alterado junto com entrada nova em §10.1; RFC-0016 §10.1 com entrada nova que corrige o item (1) da anterior, sem edição silenciosa.
- Documentação do código (§7): godoc de `basePath`, `Prefixed`, `enter` e `HandlerAt` atualizados; `doc-check` verde.
