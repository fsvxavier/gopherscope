# Próximos passos

[English](NEXT_STEPS.md) · [Português (Brasil)](NEXT_STEPS.pt-BR.md) · [Español](NEXT_STEPS.es-ES.md)

Este arquivo lista o que vem depois da linha v1.0.0: os passos de release que faltam, as medições que não foram feitas, a dívida
técnica conhecida, o que ficou fora da v1 e as melhorias planejadas. O escopo do produto e os riscos estão em
`Arch/Projeto/PRJ-01_VISAO_E_POSICIONAMENTO.md` e `Arch/Projeto/PRJ-11_RISCOS.md`.

**Estado (2026-11-29):** F0 a F4 estão concluídas. A release não está publicada: a tag `v1.0.0` é criada pelo owner, depois dos
passos da §1.

## 1. Passos de release (owner)

Confirmados pelo owner em 2026-11-29: a promessa de compatibilidade (`docs/api-stability.pt-BR.md` §2), a licença (Apache-2.0) e o
caminho do módulo (`github.com/fsvxavier/gopherscope`).

As tags são criadas nesta ordem:

1. Criar a tag `v1.0.0` do módulo raiz.
2. Em cada satélite (`adapters/*`, `exporters/pdf`, `integrations/otel`, `cmd/gopherscope`), trocar o `go.mod` para exigir
   `github.com/fsvxavier/gopherscope v1.0.0` e remover a diretiva `replace`. `TestNoReplaceInPublishedModules` roda nesse passo com
   `GOPHERSCOPE_RELEASE=1`; sem a variável ele é pulado, porque antes da tag os satélites ainda precisam do `replace`.
3. Criar a tag `<módulo>/v1.0.0` de cada satélite.

Antes da primeira tag, conferir que os gates de release passam (`make test lint archtest doc-check acervo-check coverage-check rbcheck
tidy-check apicheck record-check`) e que o gate da F4 de `Arch/Plano/Backend/roadmap.md` §4 vale.

## 2. Superfície pública

Os identificadores exportados que não fazem parte da promessa de compatibilidade estão listados em `docs/api-stability.pt-BR.md`
§6. Eles são mantidos na v1.0.0, porque remover um identificador exportado é mudança incompatível, e não têm garantia.

Decidido pelo owner em 2026-11-29: `Event.Parent` do pacote raiz (um contexto guardado em struct), `ActorFrom` e `WithActor`, e os
auxiliares de disparo `Trigger.Condition`, `GoroutinesAbove`, `GrowingFor`, `HeapAbove` e `AnyOf` ficam dentro da promessa de
compatibilidade da v1.0.0. Os campos de `report.Text` também estão na promessa.

O módulo de OpenTelemetry exporta `ScopeVersion` como `1.0.0` nesta release.

## 3. Medições não feitas (PRJ-09 §2)

Estes itens estavam abertos em `docs/overhead.pt-BR.md` e foram movidos para cá na v1.0.0. Cada um será medido em versão posterior,
com o comando que gerou o número registrado ao lado, como exige `go-performance-evidence`.

- **Meta de custo.** O PRJ-09 deixa os valores de custo para medir e não fixa limite. O owner ainda não decidiu os limiares; as
  candidatas estão em `docs/overhead.pt-BR.md` §6. Risco: `Arch/Projeto/PRJ-11_RISCOS.md`.
- **Perfis grandes.** O custo de analisar um perfil de 1 MB ou mais não foi medido. O candidato é
  `detector/rt/testdata/recorded/go1.27/serial.trace` (1,1 MB) para `analysis.Load`, e um perfil `cpu` gravado de um programa de
  teste maior.
- **Pausa do mundo do `goroutine`.** O custo de parar o mundo, marcado como não verificado no PRJ-09 §2, não foi medido separadamente.
  O que se mede em `docs/overhead.pt-BR.md` é a CPU e o p99 com a sessão ativa.

## 4. Dívida técnica conhecida

- Os textos do catálogo são gerados por um modelo por código de problema. A redação varia por idioma e ainda pode precisar de revisão
  por falante nativo de cada idioma (RFC-0015).
- O pacote `tracex` depende de `golang.org/x/exp/trace`, que é experimental (ADR-0007). A promessa de `docs/api-stability.pt-BR.md`
  o exclui enquanto isso valer.
- O leitor do JSON recusa toda versão de esquema diferente de 1, sem caminho de migração. Um caminho de migração só é necessário quando
  existir o esquema 2.
- Os gates de release dependem de marcadores de texto em `docs/` (`internal/archtest.TestNoTODOInPublicDocs`). Eles pegam itens
  abertos nos documentos, mas não checam a qualidade do texto.
- O gate de mutação de `detector/rt` depende do `--timeout-coefficient` de `tools/mutation/run.sh`. Com o padrão do gremlins, mutantes
  que alongavam um laço eram contados como timeout e saíam da eficácia (BE-F4-008).

## 5. Planejado, fora da v1

Vêm de `Arch/Projeto/PRJ-06_INTEGRACOES_COM_FRAMEWORKS.md` §4, e não fazem parte da v1.0.0:

- Adaptadores para hertz, beego, go-zero, kratos e GoFrame. Eles existem e estão ativos (PRJ-12 §3.4), mas cada um é um módulo novo
  em `adapters/` e entra por pedido.
- Suporte ao sinal de profiles do OpenTelemetry. Hoje a integração usa só traces, métricas e logs (ADR-0016).
- Persistência de sessões e relatórios em disco. Hoje o armazenamento oferecido pela API pública é em memória (`httpapi.NewMemStore`).

Já decidido ou mantido na v1, por isso fora desta lista: adaptadores para echo v4 e echo v5 (decisão do owner de 2026-11-27, PRJ-06
§4), e o adaptador de fiber v2, mantido junto ao de fiber v3 (proposta em PRJ-06 §4).

## 6. Melhorias a considerar depois da v1

- Rodar o gate de mutação também em `analysis/**`, e não só em `detector/**` (ADR-0019 fixa o gate em `detector/**`).
- Medir o custo da página e da exportação em um serviço de referência real, e publicar os números em `docs/overhead.pt-BR.md` com o
  comando que os gerou.
- Montar uma conferência de compatibilidade do JSON do relatório contra a versão menor anterior, para que a promessa de
  `docs/api-stability.pt-BR.md` §2 seja conferida por ferramenta, e não só pelo arquivo dourado congelado.
