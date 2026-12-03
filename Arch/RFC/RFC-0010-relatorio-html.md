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

- Identidade visual (cores, logotipo): owner. Adiado para depois da v1.0.0 (decisão do owner, 2026-12-02; ver §10.1).

### 10.1 Revisões registradas

- **2026-11-29 — BE-F4-008: aviso de goroutines na página inicial cita a pausa medida.** (1) O aviso `index.goroutines` (acima de 100 mil goroutines vivas, `render/html/index.go`) passa a dizer que coletar o perfil goroutine pode parar o processo por cerca de 1 a 1,5 segundo, nos três catálogos. (2) Motivo: medição de 2026-11-29 em `docs/overhead/stw-goroutine.txt` (100 mil goroutines: 1,08 a 1,27 s de pausa total por sessão, 1,58 a 1,84 s por sessão; `docs/overhead.md` §7.2). A decisão é do owner. (3) Limiar de 100 mil e lógica do aviso não mudam. Nenhum golden contém o texto (o aviso só aparece acima do limiar). Sem mudança de exemplo.

- **2026-11-28 — BE-F3-004: flame graph em SVG (R4, R9, T3, T4).** (1) A árvore agregada não sai do `ProfileView` na página: `analysis.BuildFlame` a monta e a raiz a grava em `ProfileSummary.Flame` (`report`, DER-02 §4), e `render/html` desenha a partir do `Report`. Assim o HTML, o JSON e a página offline mostram o mesmo desenho; é a lacuna da tarefa, registrada aqui. (2) Limiar de profundidade: `html.flame_max_depth` = 64 quadros (ADR-0013). A árvore é montada com 64 quadros (`flameMaxDepth` em `profiles.go`), então o limiar só reduz a profundidade. Acima de 64, o excedente vira um nó `…` com o valor cortado. (3) Os nós abaixo de `html.flame_min_share` (0,005 da largura, 1200 px) não são desenhados; o pai mantém a largura inteira. Os limiares `html.flame_width` (1200 px) e `html.flame_min_share` são declarados em `render/html` e aparecem no apêndice. (4) Página reduzida (R9): profundidade 16 e largura mínima de 2 %, com o aviso `flame graph reduzido` nos três idiomas. Um orçamento de 1500 retângulos por perfil mantém o SVG abaixo de 512 KiB (`flameMaxRects`; atalho: o orçamento conta retângulos, não bytes). (5) Nome de função e de arquivo saem por ação de modelo de `flame.svg.tmpl` (escape de `html/template`); o SVG não tem script, `foreignObject`, atributo `on*` nem recurso externo (ADR-0009). (6) Origem por quadro: a classe CSS é `gs-f-user`, `gs-f-dependency`, `gs-f-stdlib` ou `gs-f-runtime`, e o `<title>` diz a origem por extenso (R3). (7) O campo `flame` é opcional e `omitempty` no JSON: `SchemaVersion` não sobe (DER-01 §1.7). (8) Revisão da rodada 1: orientação clássica (Gregg), com o quadro mais externo na linha de baixo e os chamados acima; R4 não fixa a orientação. O título "Flame graph das pilhas, por função" (`flame.title`) é um `<h4>` visível acima do SVG. (9) Os nós são agregados por função, arquivo e linha, como R4 pede ("função, linha"): a mesma função em duas linhas de um nível vira dois nós irmãos, e cada `<title>` diz a sua linha. Agrupar só por função perderia a linha do local do problema; fica registrado como possível evolução.

- **2026-11-27 — idioma es-ES (ADR-0025, BE-F2-013).** R6 passa a três idiomas: catálogos `pt-BR`, `en-US` e `es-ES` em `render/html/i18n/`; `Options.Lang` e `?lang=` aceitam `es-ES`; o teste de chaves exige os três; goldens em `es-ES`.

- **2026-11-25 — Texto dos problemas passa a ter RFC próprio.** Estrutura do cartão (o quê, onde, quanto, por quê, o que fazer), formatação de números por idioma e regras de redação ficam em RFC-0015; R6 aponta para ele. Motivo: o texto aparece também nos exportadores, no CLI e no OTel, e precisava de uma fonte única.
- **2026-11-27 — BE-F2-004: formatos de número vêm de `report`, e a rota é consumidora.** (1) Os números da página (valores, limiares, parcelas, duração, bytes, contagens) saem das funções exportadas de `report` (`FormatValue`, `FormatBytes`, `FormatDuration`, `FormatPercent`, `FormatCount`), as mesmas que o catálogo usa; `render/html` não tem formatador próprio, para não haver duas fontes de R3. (2) A página é servida por `GET /sessions/{id}/report` (RFC-0009 §4.2) com o idioma do `Scope` e `BasePath`; o cabeçalho traz o nome da máquina em `instance`, previsto em DER-02 §2. (3) Lacunas registradas: a lista de exportadores é fixa (json, csv, docx, pdf), porque ainda não há registro de exportadores; o link do guia é o identificador, sem `href`; `Compare` é ignorado até a BE-F4; o teste T7 faz checagem por contagem de tags, porque `golang.org/x/net/html` não está no `go.mod`.
- **2026-11-27 — BE-F2-004, revisão do PR #40 (A1, M2, B3).** (1) Os links de exportação são relativos à página e não levam `BasePath`: a página é servida em `{BasePath}/sessions/{id}/report`, e `report.json` resolve para a rota `GET /sessions/{id}/{file}`. `Options.BasePath` fica para quem monta a página, e `TestReportLinksResolveUnderPrefix` prova a resolução com `url.ResolveReference`. (2) `Options` ganha `Formats []string`: o `httpapi` passa as chaves de `Config.Exporters`, e a página lista `json` (sempre) mais os formatos registrados. A lacuna de exportadores fixos de §10.1 (2026-11-27, BE-F2-004) deixa de existir. (3) Cada cartão mostra `Evidence.Note` quando houver; o selo de severidade perde o `aria-label` redundante, porque o texto visível já está no selo. O guia continua sem `href`, como registrado. (4) B1 (T7 sem parser, `golang.org/x/net/html` fora do `go.mod`) segue registrado, sem ação nesta tarefa.
- **2026-11-27 — BE-F2-005: tabelas de topo, limites, apêndice, página inicial e impressão.** (1) `report.FuncStat` ganha `Origin` (json `origin,omitempty`), preenchida por `analysis` pela origem do quadro (RFC-0003 §5 R2). A coluna de origem de R5 precisa dela: `render/html` não tem `UserPackages` nem `MainPackage` para reclassificar o quadro, e replicar `originOf` daria duas fontes da regra R2. O campo é opcional, por isso `SchemaVersion` não sobe; DER-02 §4 registra a linha. (2) As tabelas de R5 têm vinte linhas cada, na ordem do perfil, com função, valor medido, parcela do total e origem; a seção do perfil mostra tipo, unidade, total e a marca `delta` quando `is_delta`. `topRows` recebe o idioma, porque o valor e a parcela seguem RFC-0015 §5 R3. Lacuna: o perfil de referência de R5, `testdata/recorded/<go>/cpu_hot.pprof` (BE-F0-008), não existe no repositório; o teste usa `detector/cpu/testdata/regexloop.cpu.go1.27.pprof` com os valores de `go tool pprof -top -unit=ns` (cinco funções com próprio distinto, para que a ordem por nome falhe o teste). (3) R9: a página é montada na memória. Acima de `html.max_html_bytes` (declarado em `render/html`, padrão 5 MiB, unidade `bytes`), é montada de novo com as tabelas cortadas em cinco linhas e o aviso de relatório reduzido. Lacuna: como R5 limita a tabela a vinte linhas, o teste de R9 usa nomes longos, não vinte mil linhas. (4) Seções 5 e 6: os quatro limites de PRJ-04 §5, os avisos e a marca de aquecimento; o apêndice lista os limiares de `detector.Declared` com valor, padrão, unidade e domínio, os problemas silenciados (nenhum até a F4) e as dependências do binário lidas de `debug.ReadBuildInfo`, por variável que o teste fixa. (5) A página inicial e a de espera não têm script. O aviso de mais de 100 mil goroutines vem de `runtime.NumGoroutine` na hora de renderizar (PRJ-09 §2). (6) Furo do acervo: `ProfileSummary.Totals` é gravado pelo nome do valor (`analysis/profiles.go`), mas o doc de `SampleType` e DER-02 dizem `Name/Unit`. A página lê as duas chaves; a decisão de formato da chave fica com o owner. (7) Erros de renderização de `Render` e `RenderIndex` são retornados sem página parcial; o ponto de injeção `executeLayout` existe só para o teste.
- **2026-11-27 — BE-F2-008: `?lang=` relocaliza os textos dos achados.** Em `GET /sessions/{id}/report`, `?lang=` (valor de `html.Langs()`) troca o idioma dos rótulos da página e também o dos textos dos achados (`title`, `why`, `fix`, `runbook`): a rota relocaliza uma cópia do `Report` com `Report.Localize`, depois de limpar os textos que o Scope gravou (`Localize` só preenche campo vazio), e a sessão guardada não muda. Valor desconhecido cai no idioma do Scope (RFC-0015 §6), sem erro; sem `?lang=` a página sai como o Scope a gravou. Antes, `?lang=` só afetava os rótulos. O corpo de `report.json` e as exportações não mudam (idioma do Scope).

- **2026-11-29 — BE-F4-001: comparação entre sessões (R8), decisões de implementação.** (1) O enum da marca é `report.Mark` (`new`, `worse`, `better`, `resolved`), com a tag JSON `compare` de DER-02 §3 mantida. O tipo se chamava `Compare`, e o nome é necessário para a função `Compare(base, head, tol)`; a renomeação foi a primeira alteração da tarefa. (2) A chave do problema é código, função e arquivo (`report.Key`), sem a linha. (3) Piorou ou melhorou: variação relativa da primeira evidência de mesma `metric` acima de `report.compare_tolerance` (0,10, unidade `ratio`). A direção vem do sinal de (valor − limiar) na base: valor igual ou acima do limiar piora ao subir; abaixo, piora ao cair. Mudança de severidade decide antes do valor. Base com valor zero: a variação é infinita, com o sinal da mudança. (4) O limiar é declarado em `render/html`, e não em `report`, porque `detector` importa `report` (ciclo de importação, conferido com `go list -deps`). `html.Compare(base, head)` lê a tolerância do relatório da cabeça e cai no padrão. (5) `report.Diff` traz `MissingProfiles []Kind` em vez de uma nota em texto: um problema cujo perfil a sessão comparada não coletou não vira `resolved`, e a página traduz o nome do perfil. O bloco pedia uma nota de texto; a página é quem traduz. (6) A cópia de `Compare` é profunda e feita por função própria (`cloneReport`), sem passar por JSON. (7) A página mostra o selo com texto e ícone em cada cartão marcado (com o valor anterior), o bloco de diferença no resumo (id, data e receita das duas sessões) e a seção Resolvidos. Texto nos três catálogos. A página inicial oferece "comparar com a anterior" para cada sessão terminada com relatório. (8) O teste T6 se chama `TestCompareDeterministic`: `TestDeterministic` já existe em `report/catalog_test.go`.
- **2026-12-02 — BE-F5-011: itens abertos ficam para depois da v1.0.0 (decisão do owner).** Na conferência de publicação da v1.0.0 (BE-F5-011, Passo 4, item 7), o owner decidiu manter abertos, com ele como dono, os itens de §10 que ainda não tinham decisão: identidade visual (cores, logotipo). Nenhum deles muda a API congelada na BE-F4-008 nem o esquema do relatório; cada um vira tarefa só por decisão do owner.
