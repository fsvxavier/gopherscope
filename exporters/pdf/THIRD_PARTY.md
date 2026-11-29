# Terceiros do módulo exporters/pdf

Este arquivo lista o que o módulo `github.com/fsvxavier/gopherscope/exporters/pdf` traz de fora: a biblioteca de PDF, as dependências
que ela linka e a fonte embutida (RFC-0011 §5 R5, PRJ-12 §3.5, ADR-0010). O acervo é o da raiz; este arquivo vale só para o módulo do
exportador.

## Biblioteca de PDF

| Item | Valor |
|---|---|
| Módulo | `github.com/signintech/gopdf` |
| Versão fixada | v0.38.6 (2026-11-21) |
| Licença | MIT (`LICENSE` no módulo: "The MIT License (MIT), Copyright (c) 2015 signintech") |
| Motivo | Go puro (compila com `CGO_ENABLED=0`), três módulos linkados, fonte TrueType embutida com ToUnicode; escolha e critério em RFC-0011 §10.1 |

Dependências linkadas pela biblioteca, que entram no binário de quem importa o exportador:

| Módulo | Versão | Licença |
|---|---|---|
| `github.com/phpdave11/gofpdi` | v1.0.14-0.20211212211723-1f10f9844311 | MIT (Copyright (c) 2019-2020 David Barnes) |
| `github.com/pkg/errors` | v0.8.1 | BSD-2-Clause (Copyright (c) 2015, Dave Cheney) |

Esses dois módulos estão parados (pseudo-versão de 2021 e v0.8.1). Ficam sob o gatilho R-DEP-02 de ADR-0010, e a revisão deles é
do owner (RFC-0011 §10.1).

## Fonte embutida

| Arquivo | Bytes | SHA-256 |
|---|---|---|
| `fonts/Go-Regular.ttf` | 148672 | `197d9f3703b4c00af609178876a8d73e396f64fe438b2c871778566632374be3` |
| `fonts/Go-Bold.ttf` | 151748 | `c18494baa7ea35b8dbfac3861787d360b9c0ab91232562371a09e6fbf09aaa40` |
| `fonts/Go-Mono.ttf` | 173248 | `8bc66a0154bbf69cd24e5bde41a12ec9495c8a242c5def2255e4a164900f1ed7` |

- **Nome e versão:** Go fonts 2.010 (tabela `name`), regular, negrito e monoespaçada.
- **Origem:** copiadas sem alteração de `golang.org/x/image@v0.48.0/font/gofont/ttfs/`. O módulo `golang.org/x/image` não é importado.
- **Autor:** Bigelow & Holmes, para o projeto Go.
- **Licença:** BSD-3-Clause, o texto completo em `fonts/Go-LICENSE.txt` (cópia do `README` de `font/gofont/ttfs/`), com o aviso de direitos
  reproduzido. A redistribuição, em fonte e em binário, é permitida com o aviso.
- **Cobertura:** nenhum glifo ausente de U+00A0 a U+00FF (Latin-1) nem de U+0100 a U+017F (Latin Extended-A) nas três fontes (RFC-0011
  §10.1). Ela é embutida por `go:embed`, então o binário do exportador leva as três fontes.
