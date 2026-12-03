# RFC-0015 — Texto humanizado dos problemas

- **Status:** rascunho
- **Data:** 2026-11-25
- **Decisões que implementa:** ADR-0004, ADR-0005, ADR-0013
- **Origem:** pedido do owner em 2026-11-25: o produto existe para traduzir os dados do pprof em texto que uma pessoa sem prática em profiling entende
- **Referências:** PRJ-02 §1, §3; PRJ-04 §2, §3; PRJ-10; DER-01; DER-02 §3; RFC-0010 §3, §5 R6; RFC-0011; RFC-0013; RFC-0014 §5 R7

## 1. Problema

O pprof entrega pilhas e números (`flat`, `cum`, `inuse_space`, `delay`) que só quem já sabe ler profiling entende. A persona principal (PRJ-02 §1, "Dev de serviço") quer saber onde está o gargalo **sem aprender a ler flame graph**. Os campos `title`, `why` e `fix` de DER-02 §3 existem para isso, mas até aqui nenhum documento dizia como esses textos são escritos, montados e testados. Sem regra, cada detector produz um texto num tom diferente, números saem crus ("1288490188 bytes") e a confiança `medium` soa como certeza.

Este RFC fixa: a estrutura do texto de um problema, como os números viram texto em cada idioma, o vocabulário permitido, como a confiança muda a frase e como tudo isso é testado.

## 2. Escopo e fora de escopo

- **Escopo:** catálogo de textos por código de problema (PRJ-04 §3), modelos com interpolação da evidência, formatação de números, durações e frações por idioma, glossário de tradução dos termos do pprof, regras de redação, testes.
- **Fora de escopo:** layout da página (RFC-0010); formato dos arquivos exportados (RFC-0011); conteúdo dos guias em `Arch/Runbooks/Backend/` (cada guia é escrito na tarefa do detector).
- **Explicitamente fora:** texto gerado por modelo de linguagem. "Traduzir de forma humanizada" aqui significa **modelos determinísticos preenchidos com a evidência medida**, nunca IA no caminho do relatório (ADR-0004 §6). Explicação assistida por IA continua em `Arch/Plano/extras.md` e exige ADR próprio.

## 3. Modelo

### 3.1 As cinco perguntas

Todo problema responde, nesta ordem, a cinco perguntas. Cada uma tem um campo de origem:

| Nº | Pergunta | Campo (DER-02 §3) | Exemplo (`cpu.hot_path`, pt-BR) |
|---|---|---|---|
| 1 | **O que acontece?** | `title` | "Função consome 42% da CPU" |
| 2 | **Onde?** | `location` (montado pela página, não pelo catálogo) | "`orders.(*Service).Total` em `orders/service.go:88`" |
| 3 | **Quanto custa?** | primeira frase de `why`, com a evidência interpolada | "Durante os 30 s de coleta, esta função ocupou em média 1,7 núcleo de CPU só com o próprio código." |
| 4 | **Por que importa?** | resto de `why` | "Cada requisição que passa por aqui espera esse cálculo; com mais tráfego, a latência sobe junto." |
| 5 | **O que fazer?** | `fix` + link para o guia (`runbook`) | "Procure laços aninhados ou buscas lineares nesta função; o guia mostra como confirmar com um benchmark." |

A página (RFC-0010 §3), os exportadores (RFC-0011) e o CLI (RFC-0013) mostram as cinco respostas, nessa ordem. O CSV leva `title` e `fix` (DER-02 §5); o log do OTel leva `title` em `en-US` (RFC-0014 §5 R7).

### 3.2 Glossário de tradução

Os termos do pprof não aparecem crus no texto. Cada um tem uma tradução em linguagem simples, derivada de PRJ-10:

| Termo do pprof | pt-BR no texto | en-US no texto |
|---|---|---|
| `flat` | "tempo gasto no próprio código da função" | "time spent in the function's own code" |
| `cum` | "tempo da função somado ao das funções que ela chama" | "time in the function plus everything it calls" |
| `inuse_space` | "memória ainda ocupada" | "memory still held" |
| `alloc_space` | "memória alocada desde o início do processo" | "memory allocated since the process started" |
| `alloc_objects` | "objetos criados" | "objects created" |
| `contentions` | "vezes em que alguém esperou pelo lock" | "times a goroutine waited for the lock" |
| `delay` | "tempo total de espera" | "total waiting time" |
| goroutine `chan receive` | "parada esperando um valor no channel" | "blocked waiting to receive from a channel" |
| `GC` | "coletor de lixo (GC)" na primeira ocorrência, "GC" depois | "garbage collector (GC)" first, "GC" after |

O nome técnico só aparece entre parênteses, depois da tradução, quando ajuda a pessoa a achar o mesmo dado no `go tool pprof`: "tempo gasto no próprio código da função (`flat`)".

## 4. Contratos

### 4.1 Ports (assinaturas Go)

No pacote `report` (arquivos `report/catalog.go` e `report/format.go`, criados em BE-F0-009):

```go
package report

// Text is the human-readable text of a finding in one language.
type Text struct{ Title, Why, Fix, Runbook string }

// Lookup returns the raw catalog templates for code in lang (unknown lang falls back to pt-BR).
func Lookup(lang, code string) (Text, bool)

// Codes returns every code in the catalog, sorted.
func Codes() []string

// RenderText fills the catalog templates for f.Code in lang with the finding's
// evidence. It is deterministic: same Finding and lang always give the same Text.
func RenderText(f Finding, lang string) (Text, error)

// Localize fills title, why, fix and runbook of every finding that lacks them,
// using RenderText; a render error becomes a warning in r.Warnings (§6).
func (r *Report) Localize(lang string)
```

`Lookup`, `Codes` e `Localize` são os nomes que o Plano já usava; este RFC acrescenta `RenderText` e diz que `Lookup` devolve o **modelo**, não o texto final. `Scope.Run` chama `Report.Localize` com o idioma de `WithLang` (padrão `pt-BR`), gravando `Finding.Title`, `Why` e `Fix` (DER-02 §3). Quem precisa de outro idioma (o OTel, que usa sempre `en-US`, RFC-0014 §5 R7) chama `RenderText` sobre o mesmo `Finding`. Os valores crus continuam em `Finding.Evidence`, com a unidade (DER-01 §1.3); o texto nunca é a única fonte de um número.

### 4.2 Formato do catálogo

Um arquivo por idioma, `report/catalog/pt-BR.json` e `report/catalog/en-US.json`, embutido com `embed`. Uma entrada por código de PRJ-04 §3 e por subtipo, quando o subtipo muda o texto:

<!-- check-ids:off -->
```json
{
  "cpu.hot_path": {
    "title": "Função consome {{pct .Primary.Value}} da CPU",
    "why": "Durante os {{dur .Window}} de coleta, esta função gastou {{value .Primary}} do tempo de CPU só com o próprio código. Cada requisição que passa por aqui espera esse cálculo; com mais tráfego, a latência sobe junto.",
    "fix": "Procure laços aninhados, buscas lineares e conversões repetidas nesta função; o guia mostra como confirmar com um benchmark."
  }
}
```
<!-- check-ids:on -->

O exemplo usa só `.Primary` e `.Window`, como manda a regra de independência abaixo.

Dados disponíveis no modelo (de propósito, **sem** `Location`: nome de função, arquivo e linha nunca passam pelo modelo, R2 e §7):

| Nome | Conteúdo |
|---|---|
| `.Primary` | a primeira `Evidence` do problema, a que disparou a regra (`.Value`, `.Unit`, `.Threshold`, `.Window`, `.Note`) |
| `.Ev.<metric>` | a `Evidence` de mesmo `metric` (`.Value`, `.Unit`, `.Threshold`, `.Note`) |
| `.Window` | janela da evidência principal, em nanossegundos |
| `.Confidence`, `.Severity` | como em DER-02 §3 |
| `.Nearest` | `true` quando a atribuição é `nearest` (ADR-0005) |

Funções disponíveis no modelo (R3): `value`, `bytes`, `dur`, `pct`, `count`, `cores`, `rate`.

**Regra de independência do detector.** A entrada de catálogo de um código usa só `.Primary`, `.Window`, `.Confidence`, `.Severity` e `.Nearest`, que existem para todo problema desde BE-F0-003. Assim o catálogo inteiro (os códigos de PRJ-04 §3) nasce em BE-F0-009, antes dos detectores, e todo problema já sai com texto. Um detector de F1 ou F3 que queira citar uma evidência a mais (`.Ev.<metric>`) acrescenta o trecho ao catálogo na própria tarefa, declara o `metric` na lista de evidências permitidas do código (`report/catalog/evidence.json`, um objeto `código → [metric]`) e atualiza o dourado de T1 nos dois idiomas. Um teste falha se um modelo citar `.Ev.<metric>` fora dessa lista. Na F0 a lista nasce vazia para todos os códigos. Na F0 o limiar também é formatado por `value`, porque a unidade de cada sinal só é confirmada quando o detector nasce.

## 5. Algoritmos e regras

- **R1 — Determinístico.** Texto vem só do catálogo e da evidência. Modelos em `text/template`, executados com `Option("missingkey=error")`: placeholder sem dado é erro, nunca "<no value>" no relatório. O escape é feito pelo formato de saída (HTML, XML, CSV), não pelo catálogo (RFC-0010 §7, RFC-0011).
- **R2 — Estrutura.** `title` responde à pergunta 1 de §3.1 em uma frase sem ponto final, com o número principal quando houver. `why` abre com a frase de custo (pergunta 3) e segue com a consequência (pergunta 4). `fix` começa por verbo no imperativo e cita uma ação verificável. O local (pergunta 2) não é escrito no catálogo: `report.Localize` o acrescenta ao `fix` depois do template, a partir de `Location` (frase fixa por idioma, valor saneado; ver §10.1, 2026-11-27), para o nome da função nunca passar pelo modelo.
- **R3 — Números por idioma.** Formatação feita só pelas funções do modelo, com a biblioteca padrão:

  | Função | Entrada | pt-BR | en-US | Regra |
  |---|---|---|---|---|
  | `value` | `Evidence` | conforme `Unit` | conforme `Unit` | escolhe a função pela unidade de DER-01 §1.3: `bytes` → `bytes`, `nanoseconds` → `dur`, `ratio` → `pct`, `count` → `count` |
  | `bytes` | `1288490188` | "1,2 GiB" | "1.2 GiB" | unidades IEC (KiB, MiB, GiB); uma casa decimal abaixo de 10, nenhuma acima |
  | `dur` | `350000000` | "350 ms" | "350 ms" | maior unidade em que o valor é ≥ 1 (ns, µs, ms, s, min); mesma regra de casas |
  | `pct` | `0.4213` | "42%" | "42%" | fração de 0 a 1; inteiro a partir de 10%, uma casa abaixo ("3,5%"), "< 0,1%" abaixo disso |
  | `count` | `12345` | "12.345" | "12,345" | separador de milhar do idioma |
  | `cores` | `1.73` | "1,7 núcleo" / "2 núcleos" | "1.7 cores" / "2 cores" | núcleos de CPU por segundo de janela; plural a partir de 2 |
  | `rate` | `840.0` | "840 por segundo" | "840 per second" | eventos por segundo de janela |

  O valor exato continua na evidência (página: tabela de evidência; JSON: `value`). Arredondamento é só de apresentação.
- **R4 — Confiança muda o verbo.** A frase de custo segue a confiança (PRJ-04 §2):

  | Confiança | pt-BR | en-US |
  |---|---|---|
  | `high` | afirma: "esta função ocupa…" | states: "this function uses…" |
  | `medium` | "provavelmente", e uma frase com a explicação legítima possível (exigido por RFC-0004 §5 R6) | "likely", plus the legitimate explanation |
  | `low` | "há indício de…; confira no código antes de mudar" | "there are signs of…; check the code before changing it" |

  Palavras de certeza ("certamente", "sempre", "com certeza", "definitely", "always") só em `high`. Um teste varre o catálogo (T4).
- **R5 — Número relativo antes do absoluto.** Toda frase de custo traz uma grandeza que a pessoa compara sem saber o total: fração da CPU ou da memória, núcleos, vezes por segundo, crescimento por minuto. O absoluto vem depois, se couber ("42% da CPU, cerca de 1,7 núcleo").
- **R6 — Atribuição `nearest`.** Quando `.Nearest` é `true`, o `why` diz que o problema está em código que não é do serviço e que o local mostrado é o ponto mais próximo do código do serviço na pilha (ADR-0005).
- **R7 — Vocabulário.** Termo do pprof só aparece depois da tradução de §3.2, entre parênteses. Nome de função, arquivo, código de problema e chave técnica nunca são traduzidos (RFC-0010 §5 R6). Sem gíria, sem ironia, sem culpar a pessoa ("você errou"); o sujeito da frase é o código.
- **R8 — Tamanho.** `title` até 80 caracteres depois de preenchido com valores de pior caso; `why` até 3 frases; `fix` até 2 frases. Detalhe além disso vai para o guia.
- **R9 — Paridade entre idiomas.** As duas entradas de um código usam os mesmos placeholders. Uma tradução nunca omite o número nem a ressalva de confiança da outra.
- **R10 — Texto de aviso e de sessão.** As mensagens de `Report.warnings`, `not_evaluated` e dos estados de sessão seguem R3, R7 e R9, num bloco `messages` do mesmo catálogo. As chaves de aviso nascem em BE-F0-009 (as que a análise já emite); as de estado de sessão, na tarefa que cria o estado; T3 cobre `messages` também.

## 6. Estados e erros

Idioma não suportado cai em `pt-BR` em `Lookup`, `RenderText`, `Localize` e no `?lang=` da rota (entrada de quem lê a página). Já `WithLang` com idioma não suportado é **erro de opção** (RFC-0001 §5 R1), porque é configuração do integrador e deve falhar cedo. A diferença é proposital. `RenderText` devolve erro quando o código não está no catálogo ou falta dado para um placeholder. `Localize` não descarta o problema: grava `title` igual ao código, `why` e `fix` vazios, e acrescenta um aviso em `Report.warnings`. O teste T1 impede que isso chegue a uma versão publicada.

## 7. Segurança

Nome de função, arquivo e rótulo vêm do perfil e são dado não confiável (PRJ-07). Por isso não entram no modelo (R2): o local é montado depois do template, com saneamento (controle, formatação e bidi removidos; só o nome-base do arquivo; no máximo 200 runas por valor), e a saída o escapa no seu formato (HTML pelo `html/template`; CSV, DOCX e PDF pelo próprio formato, quando existirem). Os números entram já formatados pelas funções de R3, que só produzem dígitos, separadores e unidades.

## 8. Observabilidade

Falha de `RenderText` vira aviso em `Report.warnings` e linha no log da sessão, com código e idioma.

## 9. Plano de teste

- **T1.** Arquivo dourado por código e por idioma: um `Finding` sintético de cada código de PRJ-04 §3, renderizado, comparado com `testdata/text/<código>.<idioma>.golden`.
- **T2.** Tabela de casos para cada função de R3, nos dois idiomas, incluindo zero, limite de unidade (1023 B, 1024 B), valores negativos de diferença e "< 0,1%".
- **T3.** Todo código de PRJ-04 §3 tem entrada nos dois idiomas, com os mesmos placeholders (R9); executa todo modelo com dados de pior caso e confere R8.
- **T4.** Varredura de palavras de certeza em entradas cuja confiança típica (PRJ-04 §3) não é `high` (R4).
- **T5.** Placeholder inexistente gera erro de `RenderText` (R1, `missingkey=error`).
- **T6.** Mesma entrada, mesma saída, em execuções repetidas (R1).

## 10. Abertos

- Revisão de linguagem dos textos `en-US` por pessoa nativa antes da v1.0.0: owner. Adiado para depois da v1.0.0 (decisão do owner, 2026-12-02; ver §10.1).
- Se a contagem de núcleos (`cores`) é mais clara que a fração para a persona SRE, a validar com o primeiro uso real: owner. Adiado para depois da v1.0.0 (decisão do owner, 2026-12-02; ver §10.1).

### 10.1 Revisões registradas

- **2026-11-27 — idioma es-ES (ADR-0025, BE-F2-013).** Terceiro catálogo `report/catalog/es-ES.json`, com toda entrada e subtipo dos outros dois; `resolveLang` aceita `es-ES`; números em `es-ES` com vírgula decimal e ponto de milhar, como `pt-BR` (R3); o log do OTel segue em `en-US`. A lista de idiomas é uma só: `report.Langs()` (novo exportado, o padrão primeiro); `resolveLang`, `html.Langs()` e `WithLang` a leem, e acrescentar um idioma é acrescentá-lo ali (rodada 1 de revisão do PR #55).

- **2026-11-25 — Catálogo antecipado para F0.** A pedido do owner, todo problema sai com texto desde o primeiro detector: o catálogo, as funções de formatação, `RenderText` e `Localize` nascem em BE-F0-009 (antes em BE-F2-008, que agora só liga os guias e o `?lang=`). Para isso as entradas usam só `.Primary` e os demais campos comuns (regra de independência em §4.2) e entra a função `value`. `Scope.Run` chama `Localize` desde BE-F1-015.
- **2026-11-26 — Ressalva de confiança com atribuição `nearest` (review M1 de BE-F0-009).** R8 limita `why` a 3 frases, e o caso `medium` com `nearest` pede quatro: explicação, frase R6, consequência e, em `low`, a ressalva. Decidido pelo conteúdo, sem perder nenhum: (a) em `low`, a ressalva "confira no código antes de mudar" vai na frase de custo, depois de `;`, como R4 escreve ("há indício de…; confira no código antes de mudar"); (b) em `medium` com `nearest`, a explicação legítima e a frase R6 dividem a segunda frase, unidas por "e" (pt-BR) ou "and" (en-US). Assim `why` fica em 3 frases em toda combinação de confiança e atribuição, e R4, R6 e R9 são atendidos. Teste: `TestConfidenceWithNearest`; goldens de variante em `testdata/text/variants/`.
- **2026-11-26 — Número relativo antes do absoluto (review M2 de BE-F0-009).** Implementado onde a evidência tem base: `conc.channel_block` e `conc.mutex_contention` (unidade `nanoseconds` com `WindowNS`) dizem a fração da janela, `delay / W` (RFC-0006 §5 R4 e R5), pela função `windowPct`. Os códigos com `ratio` já são fração. `cores` não é usado: os nanosegundos desses dois códigos são tempo de espera, não tempo de CPU, e `cores` seria lido como núcleos ocupados. Ficam só com o absoluto, por falta de base relativa na evidência: `conc.goroutine_leak` (crescimento entre retratos, sem o intervalo entre eles), `conc.thread_creation` (`GOMAXPROCS` não está na evidência), `io.conn_pool_starvation` e `io.slow_external_call` (goroutines em espera num retrato, sem total), `mem.alloc_churn`, `mem.heap_escape` e `mem.string_concat` (`alloc_*` é acumulado desde o início, RFC-0005 §5 R2: sem par de retratos, a evidência não diz se é delta), `mem.leak` (crescimento entre retratos, sem o intervalo), `mem.read_all` (volume em bytes sem total do processo) e `rt.sched_latency` (latência por evento, sem base). A lista está em `absoluteOnly` no teste `TestRelativeFirst`.
- **2026-11-26 — Fronteira de unidade (review B1 de BE-F0-009).** R3 pede "maior unidade em que o valor é ≥ 1", lido como o valor já arredondado para a casa de apresentação: a unidade sobe quando o valor arredondado chega ao tamanho da unidade seguinte. Assim `bytes(1048575)` é "1 MiB", `dur(999999999)` é "1 s" e `dur(59999999999)` é "1 min". Teste: linhas de fronteira em `TestFormat`.

- **2026-11-26 — texto por subtipo (revisão do PR #13, achado M1 e A1).** O catálogo procura primeiro a entrada `<código>/<subtipo>` e, se ela não existir, cai na entrada do código (`report.RenderText`; a entrada do código continua sendo a de `Codes()`, e as entradas por subtipo não entram em `Codes()`). Primeira entrada por subtipo: `cpu.hot_path/data_structure`, para o subtipo `data_structure` de R1 de RFC-0004 (fração de CPU em operações de mapa, hash, comparação e cópia de memória, medida por `cum_share`). O texto usa só `.Primary`, e as palavras de certeza seguem a confiança: "Este ponto do código" (alta), "Provavelmente" (média), "Há indício de" (baixa, com "confira no código antes de mudar"). Goldens em `testdata/text/subtypes/`, nos dois idiomas e nas três confianças (`TestSubtypeGolden`). O subtipo `idle` não tem entrada: deixou de ser achado (RFC-0004 §10.1, 2026-11-26).
- **2026-11-26 — texto de retrato único por subtipo (revisão do PR #14, achado A1).** `mem.leak/retainers` é a entrada por subtipo do achado de um só retrato (RFC-0005 §10.1, bullet de 2026-11-26 de mem.leak, item 4): o título diz o maior retentor de memória em uso (`.Primary`), e o porquê diz que com um só retrato não se afirma vazamento e que confirmar exige dois retratos. O texto não usa verbo de crescimento (PRJ-04 §6 regra 2), e as palavras de certeza seguem a confiança, como em `cpu.hot_path/data_structure`. Goldens em `testdata/text/subtypes/mem.leak.retainers.*`, nos dois idiomas e nas três confianças (`TestRetainersGolden`); `TestRetainersTitles` e `TestSingleSnapshotText` (em `detector/mem`) afirmam a ausência de "cresc", "grow", "a mais" e "more between".
- **2026-11-26 — texto de mem.alloc_churn por janela e por subtipo (BE-F1-009).** O `porquê` do código base dizia "em memória alocada desde o início do processo" também com o delta de um par, que não é fiel à evidência (RFC-0005 §5 R2 lê a janela do par). Duas correções: (a) o código base diz "na janela da medição" quando o `WindowNS` da evidência primária passa de zero, e "desde o início do processo" quando não passa (`TestChurnWindowText`); (b) entradas por subtipo `mem.alloc_churn/growslice`, `/bytes_string_conv` e `/pool`, com título, porquê e conserto próprios (R2: pré-alocar com `make`, evitar a conversão entre `string` e `[]byte`, `sync.Pool`), nos dois idiomas, com goldens em `testdata/text/subtypes/mem.alloc_churn.*` (`TestChurnSubtypeGolden`). O subtipo vem do perfil de CPU da mesma coleta, porque o perfil de heap não traz os quadros do runtime (RFC-0005 §10.1, 2026-11-26); sem ele todo achado sai como `pool`.

- **2026-11-26 — subtipo `warmup` de `cpu.regex_compile` (BE-F1-006).** A entrada `cpu.regex_compile` diz "a cada requisição", e a evidência de um perfil colhido em aquecimento (RFC-0004 §5 R3, R11) não sustenta essa frase, porque compilar na inicialização é o uso esperado (PRJ-04 §6 regra 4). O detector emite `Subtype: "warmup"` com confiança `low` nesse caso, e a busca é `cpu.regex_compile/warmup` (com queda para `cpu.regex_compile`). Entradas em `report/catalog/pt-BR.json` e `en-US.json`; goldens em `testdata/text/subtypes/cpu.regex_compile.warmup.*.low.golden`, revisados à mão e gerados por `TestWarmupGolden -update`. A entrada `cpu.regex_compile` continua valendo para o regime.

- **2026-11-26 (BE-F1-011, rodada 2): entradas por subtipo de `conc.goroutine_leak`.** Dois subtipos ganham texto próprio em pt-BR e en-US, para que os caminhos de uma fonte não usem o texto de crescimento: `conc.goroutine_leak/runtime` (perfil goroutineleak do runtime: N goroutines presas que nenhum código alcança) e `conc.goroutine_leak/single` (um só retrato: N goroutines paradas no mesmo ponto; confirmar exige dois retratos). Os textos seguem o padrão de `mem.leak/retainers`, com a certeza ligada à confiança, e não usam verbo de crescimento (PRJ-04 §6 regra 2). Goldens em `report/testdata/text/subtypes/conc.goroutine_leak.*` (`TestGoroutineLeakSubtypeGolden`); a ausência das palavras de crescimento nos dois caminhos é testada em `detector/conc` (`TestNoGrowthWordsInSubtypes`). O texto genérico do código segue para os caminhos de crescimento e de fusão.
- **2026-11-26 (BE-F1-013, revisão do PR #25, M2 e B4): textos por subtipo de `conc.mutex_contention` e `conc.channel_block`.** O furo que RFC-0006 §10.1 item 8 registrava foi fechado com entradas próprias no catálogo, nas duas línguas: `conc.mutex_contention/runtime_lock` (lock interno do runtime, info, sem conselho sobre o lock do código), `conc.channel_block/send`, `/recv` (diz que o envio bloqueado da sessão existe, sem afirmar qual lado é o gargalo) e `/select`. A entrada base `conc.mutex_contention` passou a dizer que a linha mostrada é a do Unlock, onde a seção crítica termina (RFC-0006 §5 R4, ADR-0005 §8), porque nenhum renderizador lia `Evidence.Note`. A razão de espera passa a ser dita como janela (`dur .Window`), e não como fração (`windowPct`), porque a soma é entre goroutines e pode passar de 100%. Os textos seguem R8 (até 3 frases) e não usam palavra de crescimento: a regra de crescimento não se aplica a um retrato. Goldens em `report/testdata/text/subtypes` revisados à mão (`TestContentionSubtypeGolden`, `TestContentionNoGrowthWords` fora do texto base, que fala de núcleos).
- **2026-11-27 (BE-F1-015): mensagem `goroutineleak_empty`.** Chave nova de `messages` em `report/catalog/pt-BR.json` e `en-US.json`, para o aviso de `Report.Warnings` quando o perfil `goroutineleak` existe e está vazio (ADR-0008 §7: um bloqueio em I/O não aparece no perfil do runtime). Textos: pt-BR «O perfil de goroutineleak está vazio: uma goroutine bloqueada em I/O não aparece no perfil do runtime, então isso não prova que não há vazamento (ADR-0008 §7).»; en-US «The goroutineleak profile is empty: a goroutine blocked on I/O does not appear in the runtime profile, so this does not prove there is no leak (ADR-0008 §7).». Nova função exportada `report.Message(lang, key)` para lê-la fora do pacote. Motivo: o aviso não pode ser constante em inglês (decisão do orquestrador de BE-F1-015).
- **2026-11-27 (fix/process-findings-hint), texto de `cpu.gc_pressure` com a pista.** O `fix` ganha um ramo: com `alloc_space_top_share` na evidência, começa por "Comece pelo maior alocador listado na evidência, que responde por {{value …}} do alocado" (pt-BR) e "Start with the biggest allocator listed in the evidence, which accounts for {{value …}} of the allocated memory" (en-US); sem ela, o texto anterior. A métrica opcional é lida com `index .Ev "alloc_space_top_share"` e guardada por `.Metric`, porque `.Ev.<metric>` com chave ausente falha com `missingkey=error` (`text/template/funcs.go`, `index` devolve o zero). `TestEvidenceDeclared` passou a ver também a forma `index .Ev "…"`. `TestGCHintBranch` cobre os dois ramos nos dois idiomas e confere que nome de função e arquivo não chegam ao texto. **Conflito em aberto para o owner:** o exemplo pedido ("Comece por main.defect (main.go:31), 62% do alocado") põe a função no texto, o que R2 e §7 proíbem (nome de função não passa pelo modelo; PRJ-07 trata o nome vindo do perfil como dado não confiável). O texto não cita a função. Mudar isso exige revisão de R2 e uma decisão de PRJ-07; não foi feito. **Resolvido em 2026-11-27 (fix/finding-location), ver a revisão seguinte.**
- **2026-11-27 (fix/finding-location): local do achado no texto e na página (decisão do owner).** O local (função, arquivo:linha) deve aparecer no texto humanizado e na página, junto da nota da evidência. R2 e §7 foram revistos para isso, sem levar o nome ao modelo: (a) o template do catálogo continua sem `Location`; (b) `report.Localize` acrescenta ao `fix`, depois de executar o template, uma frase de local por idioma (`location_label` do bloco `messages`: "Local:", "Location:", "Ubicación:", seguida de `{função} ({arquivo}:{linha}).`); (c) o valor é saneado (caracteres de controle, de formatação, bidi e separadores de linha removidos; no máximo 200 runas, com "…") e só o nome-base do arquivo entra, sem caminho absoluto; sem função e sem arquivo, nada é acrescentado; (d) a frase não se repete: uma segunda chamada de `Localize` que já encontra a frase no fim do `fix` não a acrescenta outra vez. Na página, a linha de local (`Função` e `Arquivo:linha`) passou da posição antes da evidência para logo depois da evidência e da nota, e o texto do `fix` também a traz. Consequência conhecida: o local aparece duas vezes no cartão (na linha própria e no `fix`). Os exportadores CSV, DOCX e PDF ainda não existem no repositório (`render/csv`, `render/docx` têm só `doc.go`), então a conferência deles fica para quando forem escritos (ADR-0010). A nota em aberto de `cpu.gc_pressure` (2026-11-27, acima) está resolvida por esta revisão: o texto do `fix` não cita a função, e o local vem pela montagem acima, como no exemplo do owner ("Local: main.defect (main.go:31)").
- **2026-12-02 — BE-F5-011: itens abertos ficam para depois da v1.0.0 (decisão do owner).** Na conferência de publicação da v1.0.0 (BE-F5-011, Passo 4, item 7), o owner decidiu manter abertos, com ele como dono, os itens de §10 que ainda não tinham decisão: revisão de linguagem dos textos `en-US` por pessoa nativa, que §10 pedia antes da v1.0.0 e passa a ser feita depois dela (a v1.0.0 sai com o catálogo `en-US` sem essa revisão, registrada também como dívida técnica em `Arch/Plano/Backend/next_steps.md`); contagem de núcleos (`cores`) contra a fração para a persona SRE, a validar com o primeiro uso real. Nenhum deles muda a API congelada na BE-F4-008 nem o esquema do relatório; cada um vira tarefa só por decisão do owner.
