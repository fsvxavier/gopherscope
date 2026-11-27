# Code Review — PR #56

**PR:** [fix: recusa por origem loga gopherscope.denied; healthy estável; fiber com cliente próprio](https://github.com/fsvxavier/gopherscope/pull/56)
**Merge:** `fix/origin-log-healthy` → `develop` _(branch requisitada → base)_
**Agente:** `reviewer` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 17:26:50

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 0 | —                             |

Total de achados confirmados: **2**.

---

## 🔵 Baixo (2)

### [B1] Sem teste de adaptador para o log de origem cruzada (lacuna declarada)  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** QA / cobertura
- **Área:** `httpapi/handler.go:101-110 · httpapi/handler_test.go:22-46`

**📋 Descrição**

O log de cross_origin é conferido em httpapi (nível Warn, reason, remote, sem err nem cabeçalho). Os adaptadores só repassam o http.Handler do núcleo; nenhum teste de adaptador confere o log.

**💥 Impacto**

Nenhum hoje: o logger é o do Config, igual ao do autorizador. Só regride se um adaptador passar a montar o próprio checkOrigin.

**🔁 Como reproduzir**

Não dispara.

**✅ Exemplo de correção**

```
Nenhuma. Não vale o custo: o teste de httpapi cobre o ponto único onde o registro é emitido.
```

**🧪 Testes de regressão**

O teste existente de httpapi basta.

**🔎 Validação**

Leitura de handler.go:83 (authorize envolve checkOrigin, autorizador primeiro) e de handler.go:104 (só reason e r.RemoteAddr). Conferido: nenhum token, cabeçalho ou query vai ao log. RFC-0012 §8/§10.1 e RFC-0009 §10.1 registram a decisão.

---

### [B2] healthy: 'uma requisição por milissegundo' passa a ser aproximado  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** revisão de exemplo
- **Área:** `examples/healthy/main.go:31-39 · examples/healthy/README.md:8`

**📋 Descrição**

Com time.Sleep(1ms) após cada request, o período é 1 ms mais a duração do request (e a granularidade do timer), não um ticker fixo. O texto diz 'one per millisecond'.

**💥 Impacto**

Só texto; a carga continua constante e ociosa. O RFC-0016 §10.1 registra a troca.

**🔁 Como reproduzir**

Ler main.go:35-38.

**✅ Exemplo de correção**

```
Opcional: trocar para 'about one request per millisecond' no comentário e no README.
```

**🧪 Testes de regressão**

Não se aplica.

**🔎 Validação**

Fonte do Go 1.27.4: grep de blockevent em runtime/time.go não acha nada; só chan.go (299, 679) e select.go (535) chamam blockevent. Logo time.Sleep não entra no perfil de block e o select com ticker entrava. 10 execuções seriais do binário de teste: 10/10 PASS; report.json do healthy tem findings vazio. O exemplo segue honesto: serviço ocioso, sem defeito.

---



## Verificações (rodada 1)

Veredito: **aprovado** (2 observações Baixas, sem bloqueio).

- Commit revisado: 0fb55cb (branch fix/origin-log-healthy, base develop). Tarefa: correção fora da fila, decisões do owner de 2026-11-27.
- `make build test lint archtest doc-check acervo-check coverage-check rbcheck tidy-check`: todos rc=0; cobertura 99.3% (limiar 98%); lint 0 issues; acervo 60/60.
- `GOFLAGS=-count=1 make examples`: rc=0, 33 exemplos ok (fiber 17.3s, fiberv2, healthy 12.6s).
- healthy: binário de teste (-race) rodado 10 vezes em série: 10/10 PASS; `output/report.json` com `findings: []`.
- `go test -race -timeout 30s -count=1` em adapters/{echo,echov4,fasthttp,fiber,fiberv2,gin}: todos ok.
- Ordem autorizador→origem mantida (handler.go:83). Log só com reason e remote.
- Documentação (AGENTS §7): comentários godoc do checkOrigin, serve e call conferidos. Registros em RFC-0009/0012/0016 §10.1 presentes.
- fiber: cliente `client.New`/`Custom`, `bytes.Clone` antes de `Close` (corpo volta ao pool); `net/http` só no Authorizer; `output/` coerente (teste do exemplo passa). O middleware `fiber/v3/middleware/pprof` existe no módulo.
