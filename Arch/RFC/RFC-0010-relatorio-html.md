# RFC-0010 — Relatório HTML

- **Status:** rascunho
- **Data:** 2026-11-22
- **Decisões que implementa:** ADR-0005, ADR-0009
- **Origem:** pedido do owner na thread do projeto
- **Referências:** PRJ-02, PRJ-03, PRJ-04, PRJ-07, DER-02, RFC-0003, RFC-0015

## 1. Problema

Apresentar o `Report` de forma que uma pessoa sem prática em profiling entenda em um minuto o que está errado e onde.

## 2. Escopo e fora de escopo

- **Escopo:** estrutura da página, flame graph em SVG, idiomas, impressão, comparação de sessões.
- **Fora de escopo:** rotas (RFC-0009); outros formatos (RFC-0011).

## 3. Modelo

Seções da página, na ordem:

| Nº | Seção | Conteúdo |
|---|---|---|
| 1 | Cabeçalho | serviço, instância, versão do Go, data, receita, duração, botões de exportação |
| 2 | Resumo | contagem por severidade; os três problemas mais graves; perfis coletados e pulados, com o motivo |
| 3 | Problemas | um cartão por problema, ordenado conforme RFC-0003 §5 R9 |
| 4 | Perfis | por perfil: tabela de topo (próprio e acumulado) e flame graph |
| 5 | Limites | o que este relatório não vê (PRJ-04 §5) e os avisos da sessão |
| 6 | Apêndice | limiares usados, problemas silenciados, dependências do binário |

Cartão de problema:

| Campo | Origem (DER-02 §3) |
|---|---|
| título e código | `Finding.Code`, texto do catálogo |
| severidade e confiança | `Severity`, `Confidence` |
| **onde** | `Location`: função, `arquivo:linha`; marca `nearest` quando for o caso |
| evidência | valor medido, limiar, unidade; pilha resumida da folha ao quadro do usuário |
| por que importa | texto do catálogo |
| como corrigir | sugestão do detector e link para o guia (`Arch/Runbooks/Backend/<slug>.md`) |

## 4. Contratos

### 4.1 Ports (assinaturas Go)

```go
package html

func Render(w io.Writer, r *report.Report, opts Options) error

type Options struct {
	Lang     string // "pt-BR" (padrão) ou "en-US"
	BasePath string
	Compare  *report.Report // opcional: sessão de referência
}
```

### 4.2 Rotas HTTP

Em RFC-0009 §4.2.

### 4.3 Eventos

Não se aplica.

## 5. Algoritmos e regras

- **R1.** Modelos em `html/template`, embutidos com `embed`. CSS e script dentro da página (ADR-0009).
- **R2.** A página é legível sem script: tudo visível por padrão, script só recolhe, filtra e ordena.
- **R3.** Acessibilidade: severidade nunca só por cor (ícone e texto); contraste mínimo AA; tabelas com cabeçalho; navegação por teclado.
- **R4 — Flame graph.** SVG gerado no servidor a partir do `ProfileView`: agrega pilhas em árvore, corta nós abaixo de 0,5% da largura, limita profundidade, e pinta os quadros por origem (`user` em destaque). Cada retângulo tem `<title>` com função, linha e valor. Sem script.
- **R5 — Tabela de topo.** Vinte primeiras funções por próprio e por acumulado, com coluna de origem. Equivale ao `top` e ao `top -cum` do pprof.
- **R6 — Idiomas.** Textos em catálogos `pt-BR` e `en-US`; os textos dos problemas e a formatação de números seguem RFC-0015. Códigos, nomes de função e chaves técnicas não são traduzidos. Um teste garante que toda chave existe nos dois idiomas.
- **R7 — Impressão.** Folha `@media print`: sem botões, cartões sem quebra no meio, flame graph em largura de página.
- **R8 — Comparação.** Com `Compare`, cada problema ganha marca `novo`, `piorou`, `melhorou` ou `resolvido`, pela chave código + local, e o resumo mostra a diferença.
- **R9 — Tamanho.** A página não passa de `max_html_bytes` (padrão 5 MiB): acima disso, flame graphs são reduzidos e a página avisa.

## 6. Estados e erros

Sessão `failed` gera página com o erro e os perfis que chegaram a ser coletados.

## 7. Segurança

Todo dado vindo do perfil (nome de função, rótulo, caminho) passa pelo escape contextual do `html/template`, inclusive dentro do SVG, que é gerado por modelo e nunca por concatenação.

## 8. Observabilidade

Tempo e tamanho da renderização no log da sessão.

## 9. Plano de teste

- **T1.** Arquivo dourado da página para um `Report` fixo, em cada idioma.
- **T2.** A página não contém `http://` nem `https://` em atributo que carrega recurso.
- **T3.** Nome de função malicioso (`<script>`) sai com escape, na página e no SVG.
- **T4.** Flame graph: árvore pequena conferida nó a nó; perfil grande respeita R9.
- **T5.** R6: chaves iguais nos dois catálogos.
- **T6.** R8: quatro marcas em relatório sintético.
- **T7.** Validação de HTML com parser (`golang.org/x/net/html` só em teste).

## 10. Abertos

- Identidade visual (cores, logotipo): owner.

### 10.1 Revisões registradas

- **2026-11-25 — Texto dos problemas passa a ter RFC próprio.** Estrutura do cartão (o quê, onde, quanto, por quê, o que fazer), formatação de números por idioma e regras de redação ficam em RFC-0015; R6 aponta para ele. Motivo: o texto aparece também nos exportadores, no CLI e no OTel, e precisava de uma fonte única.
- **2026-11-27 — BE-F2-004: formatos de número vêm de `report`, e a rota é consumidora.** (1) Os números da página (valores, limiares, parcelas, duração, bytes, contagens) saem das funções exportadas de `report` (`FormatValue`, `FormatBytes`, `FormatDuration`, `FormatPercent`, `FormatCount`), as mesmas que o catálogo usa; `render/html` não tem formatador próprio, para não haver duas fontes de R3. (2) A página é servida por `GET /sessions/{id}/report` (RFC-0009 §4.2) com o idioma do `Scope` e `BasePath`; o cabeçalho traz o nome da máquina em `instance`, previsto em DER-02 §2. (3) Lacunas registradas: a lista de exportadores é fixa (json, csv, docx, pdf), porque ainda não há registro de exportadores; o link do guia é o identificador, sem `href`; `Compare` é ignorado até a BE-F4; o teste T7 faz checagem por contagem de tags, porque `golang.org/x/net/html` não está no `go.mod`.
- **2026-11-27 — BE-F2-004, revisão do PR #40 (A1, M2, B3).** (1) Os links de exportação são relativos à página e não levam `BasePath`: a página é servida em `{BasePath}/sessions/{id}/report`, e `report.json` resolve para a rota `GET /sessions/{id}/{file}`. `Options.BasePath` fica para quem monta a página, e `TestReportLinksResolveUnderPrefix` prova a resolução com `url.ResolveReference`. (2) `Options` ganha `Formats []string`: o `httpapi` passa as chaves de `Config.Exporters`, e a página lista `json` (sempre) mais os formatos registrados. A lacuna de exportadores fixos de §10.1 (2026-11-27, BE-F2-004) deixa de existir. (3) Cada cartão mostra `Evidence.Note` quando houver; o selo de severidade perde o `aria-label` redundante, porque o texto visível já está no selo. O guia continua sem `href`, como registrado. (4) B1 (T7 sem parser, `golang.org/x/net/html` fora do `go.mod`) segue registrado, sem ação nesta tarefa.
