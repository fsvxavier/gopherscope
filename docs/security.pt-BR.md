# Segurança e autorização

[English](security.md) · [Português (Brasil)](security.pt-BR.md) · [Español](security.es-ES.md)

O endpoint do GopherScope expõe o perfil do processo, e o perfil é informação sensível: ele mostra funções, caminhos e volume de
trabalho. Por isso o GopherScope nasce fechado e exige que o serviço diga quem pode entrar (PRJ-07 §2, ADR-0011).

## Fechado por padrão

Sem autorizador, e sem `WithInsecureNoAuth`, toda rota responde `403` com o erro `unauthorized` e a mensagem fixa `not authorized`.
O motivo da recusa vai para o log, no registro `gopherscope.denied`, e nunca para a resposta. A checagem roda antes do roteamento e antes
de o corpo ser lido, então uma requisição recusada não chega a nenhuma rota.

```bash
curl -i http://127.0.0.1:8080/debug/gopherscope/    # 403 sem o autorizador configurado
```

## Escrever o autorizador

`Authorizer` é `func(*http.Request) error`. Devolver `nil` deixa a requisição passar; devolver erro recusa, e o erro vai só para o log.
O serviço usa o que já tem para decidir: sessão, token, mTLS ou rede interna. A biblioteca não implementa login (PRJ-07 §2.2).

Para registrar quem iniciou a sessão no log de auditoria, chame `gopherscope.WithActor(r.Context(), nome)` dentro do autorizador. O nome
chega ao log mesmo que o autorizador descarte o contexto devolvido (RFC-0012 §8).

O autorizador do exemplo `examples/nethttp` compara o token com tempo constante e, sem token configurado, deixa passar só a origem
`127.0.0.1`. Esse comportamento é do exemplo, não da biblioteca: a biblioteca não tem exceção para loopback.

```go
func authorizer(token string) gopherscope.Authorizer {
	return func(r *http.Request) error {
		if token != "" {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 { // constant time: the token is a secret
				return errors.New("missing or wrong bearer token")
			}
			return nil
		}
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || host != "127.0.0.1" {
			return errors.New("not from 127.0.0.1 and no token set")
		}
		return nil
	}
}
```

Recomendação: sirva o GopherScope numa porta ou num caminho administrativo separado, atrás de rede interna ou de proxy com
autenticação, e não junto do tráfego público da aplicação.

## Modo sem autorização

`WithInsecureNoAuth()` deixa toda requisição passar, sem ator. Ela existe para execução local e para testes. Ao criar o `Scope`, a
biblioteca registra um aviso `gopherscope.insecure`, e a opção não pode ser combinada com `WithAuthorizer` (`options.go`). Não use em
produção.

## Limites de uso

O padrão está em `DefaultLimits()` (PRJ-09 §3):

| Limite | Padrão | Campo de `Limits` |
|---|---|---|
| intervalo mínimo entre o fim de uma sessão e o início da próxima | 60 s | `MinInterval` |
| janela máxima de uma receita de CPU | 120 s | `MaxCPUWindow` |
| janela máxima de uma receita com trace | 30 s | `MaxTraceWindow` |
| sessões guardadas em memória | 5 | `MaxSessions` |
| memória total das sessões guardadas | 64 MiB | `MaxStoreBytes` |

Uma sessão roda por vez: a segunda devolve `409 busy`, e uma sessão iniciada antes do intervalo mínimo devolve `429 rate_limited` com
`Retry-After`. Configure com `WithLimits(Limits{...})`: um campo zero mantém o padrão, e um campo negativo é erro. O tamanho máximo de
um perfil lido pela análise é 64 MiB e muda com `WithMaxProfileBytes`; um perfil maior é pulado com aviso.

## Máscara de rótulos

Os rótulos de pprof (por exemplo, `user`, `tenant`) podem carregar dado pessoal ou de cliente. O relatório mostra a chave e o valor,
com o valor trocado por `***` quando a chave contém uma das palavras sensíveis, sem diferenciar maiúsculas. As palavras padrão são
`analysis.DefaultMaskedKeys`: `user`, `email`, `token`, `tenant` e `authorization`. Troque a lista com `WithMaskedLabels(...)`; uma palavra
vazia é erro.

## O que o relatório nunca traz

Conforme PRJ-07 §3 e §2.4:

- argumentos e variáveis de ambiente do processo;
- argumentos de função do dump de goroutines (o dump bruto só sai pelo download do perfil, que exige a mesma autorização);
- caminho absoluto da máquina de build: o prefixo do módulo fica, o diretório local é cortado (RFC-0003 §5 R5).

Versão do Go e dependências aparecem no relatório e podem ser desligadas.

## Cabeçalhos e página

A página e a API respondem com `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer` e uma `Content-Security-Policy` restritiva, com `default-src 'none'`
(ADR-0009). A página não carrega script, estilo, fonte ou imagem de fora do processo.

## Proxy reverso

`WithTrustProxy()` faz a API ler `X-Forwarded-Prefix` para montar os links. Ligue a opção só atrás de um proxy que defina o cabeçalho
(veja [`integration.pt-BR.md`](integration.pt-BR.md#prefixo-de-montagem-e-proxy-reverso)).

## Idioma

O texto humanizado sai em `pt-BR` por padrão; `WithLang` aceita `en-US` e `es-ES` (RFC-0015 §4.1).
