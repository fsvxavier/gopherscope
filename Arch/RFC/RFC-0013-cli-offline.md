# RFC-0013 — CLI: análise offline e coleta remota

- **Status:** rascunho
- **Data:** 2026-11-22
- **Decisões que implementa:** ADR-0001, ADR-0003, ADR-0010, ADR-0017
- **Origem:** pedido do owner na thread do projeto
- **Referências:** PRJ-02, PRJ-03, PRJ-06, PRJ-12, RFC-0003, RFC-0011, RFC-0015

## 1. Problema

Nem todo serviço pode importar a biblioteca (versão antiga do Go, código de terceiro, política de mudança). Para esses, e para análise posterior a um incidente, é preciso gerar o mesmo relatório a partir de arquivos.

## 2. Escopo e fora de escopo

- **Escopo:** `gopherscope analyze`, `gopherscope collect`, `gopherscope version`.
- **Fora de escopo:** servidor permanente; armazenamento de histórico.

## 3. Modelo

O CLI é uma casca sobre `Scope.Analyze` (RFC-0001 §4.1). O tipo de cada arquivo é inferido do `SampleType` do perfil (PRJ-12 §2 V15) ou declarado por opção. Dois arquivos do mesmo tipo formam o par de retratos, na ordem de `TimeNanos`.

Diferença em relação ao modo embutido: sem acesso ao processo, o módulo principal não vem de `debug.ReadBuildInfo`. O quadro do usuário depende de `--user-pkg`; sem ele, o CLI infere o prefixo mais frequente entre os quadros que não são da biblioteca padrão e avisa que inferiu.

## 4. Contratos

### 4.1 Ports (assinaturas Go)

Não acrescenta API pública; `cmd/gopherscope` usa só `flag` da biblioteca padrão.

### 4.2 Rotas HTTP

Não se aplica.

### 4.3 Eventos

Não se aplica.

Linha de comando:

```
gopherscope analyze [opções] <arquivo>...
  --user-pkg <prefixo>     pode repetir; define o código do usuário
  --format html|json|csv|docx|pdf   padrão: html
  --out <arquivo>          padrão: saída padrão para json e csv; gopherscope-report.<ext> nos demais
  --lang pt-BR|en-US
  --thresholds <arquivo.json>
  --fail-on <severidade>   sai com código 3 se houver problema nessa severidade ou acima

gopherscope collect [opções] <url-base>
  --recipe <nome>          receita de PRJ-04 §4
  --window <duração>
  --header "Nome: valor"   para autenticação
  --out-dir <diretório>    onde gravar os perfis coletados
  (depois de coletar, roda analyze sobre os arquivos)
```

## 5. Algoritmos e regras

- **R1.** `analyze` aceita arquivos pprof (comprimidos ou não), `trace.out` e dump de goroutines em texto (`debug=2`).
- **R2.** Códigos de saída: `0` sem problema na severidade de `--fail-on`; `1` erro de uso; `2` erro de leitura; `3` problema encontrado. Permite usar em pipeline de CI sobre perfis de teste de carga.
- **R3 — Coleta remota.** `collect` busca no `/debug/pprof` padrão do alvo: `profile?seconds=N`, `heap`, `allocs`, `goroutine`, `goroutine?debug=2`, `goroutineleak` (ignora 404), `threadcreate`, `trace?seconds=N`, e `block` e `mutex` com `seconds=N` para obter o delta (PRJ-12 §2 V8). Não consegue ligar `block` e `mutex` no alvo: se vierem vazios, o relatório diz que o alvo não os habilitou.
- **R4.** `collect` busca os perfis um por vez (PRJ-12 §2 V11), com exceção de CPU, `block` e `mutex` na mesma janela.
- **R5.** O PDF só existe no binário do CLI, que importa `exporters/pdf`; o módulo raiz continua sem a dependência.

## 6. Estados e erros

Mensagens de erro dizem o arquivo e o motivo; arquivo ilegível não impede a análise dos demais.

## 7. Segurança

`collect` não registra o valor de `--header` em log. Aceita só `http` e `https`.

## 8. Observabilidade

`--verbose` lista cada passo e duração em `stderr`.

## 9. Plano de teste

- **T1.** `analyze` sobre os perfis gravados de cada programa-cobaia produz o mesmo problema que o modo embutido.
- **T2.** Inferência de tipo para cada perfil; par de retratos pela ordem de tempo.
- **T3.** Inferência de `--user-pkg` e o aviso.
- **T4.** Códigos de saída de R2.
- **T5.** `collect` contra `httptest.Server` com `net/http/pprof`; 404 em `goroutineleak` tratado.
- **T6.** Arquivo corrompido entre arquivos válidos.

## 10. Abertos

- Distribuição do binário (`go install`, releases com binários): owner. Adiado para depois da v1.0.0 (decisão do owner, 2026-12-02; ver §10.1).

### 10.1 Revisões registradas

- **2026-11-30 — CLI: campos de máquina do relatório (BE-F3-008 B1, auditoria F0–F4).** Numa análise offline o relatório do CLI descreve o processo do CLI, não o perfilado. Medido com `gopherscope analyze -format json` sobre `analysis/testdata/hotpath.cpu.go1.27.pprof` (go1.27.4): `go_version` = versão do binário do CLI; `gomaxprocs` e `num_cpu` = do processo e da máquina do CLI; `uptime_ns` = tempo desde o início do pacote no processo do CLI (7 a 15 ms em várias medições); `main_module` vazio; `instance` vazio; `trigger` = `cli`; `steps` = `null`; `rates` = objeto com os três campos em zero (`block_rate_ns`, `mutex_fraction`, `mem_profile_rate_bytes`). Esses campos são documentados em `docs/cli.md` §Machine fields (e nas traduções). `main_module` só é preenchido na sessão viva de `Run` (BE-F1-015), porque no CLI seria o módulo do próprio CLI.

- **2026-11-27 — idioma es-ES (ADR-0025, BE-F2-013).** `--lang` aceita `pt-BR`, `en-US` e `es-ES`.

- **2026-11-25 — Texto dos problemas.** Títulos, explicações e sugestões exportados são os de RFC-0015 (texto humanizado, números formatados por idioma); os valores crus continuam nas colunas e campos de evidência.

- **2026-11-28 — CLI `gopherscope analyze`: trigger do relatório (BE-F3-008, decisão do orquestrador).** `Scope.Analyze` fixa o trigger em `manual`, e a análise offline do CLI tem o trigger `cli` (T1 de §9). O CLI atribui `rep.Session.Trigger = report.TriggerCLI` depois de `Analyze` e antes de renderizar. Sem API pública nova: o relatório é valor do chamador, e o CLI não tem observador. Motivo: sem isso, `session.trigger` sairia `manual` numa análise que o usuário pediu pela linha de comando.
- **2026-11-28 — CLI `gopherscope analyze`: ordem do par por TimeNanos (BE-F3-008).** `analysis` ordena os retratos de um `Kind` pelo `TimeNanos` do perfil quando `Input.TakenAt` é zero (RFC-0003 §10.1, 2026-11-28). O CLI não passa `TakenAt`, e o par de heaps (T2) sai igual na ordem dos argumentos.
- **2026-11-28 — CLI: nome padrão de `--out` (lacuna de §4, BE-F3-008).** Sem `--out`, html, docx e pdf vão para `gopherscope-report.<ext>` no diretório atual; json e csv vão para a saída padrão. RFC-0011 §5 R7 não vale no CLI: o arquivo é local e quem roda escolhe o nome. Com `--out`, o nome é o dado; `--out` igual a um arquivo de entrada é erro de uso (1), para não sobrescrever o perfil.
- **2026-11-28 — CLI: formato de `--thresholds` (lacuna de §10, BE-F3-008).** Objeto JSON plano `{"<nome>": <valor>}`, com os nomes de `detector.DefaultThresholds()`. Nome desconhecido, JSON inválido ou valor fora do domínio são erro de uso (1); nome ausente mantém o padrão (ADR-0013).
- **2026-11-28 — CLI: tipo de perfil (BE-F3-008).** `analysis.InferKind`, citado na interface de BE-F3-008, não existe: a inferência é `inferKind`, não exportada (`analysis/input.go`). O CLI passa `Kind` explícito só para goroutine em texto e para trace (cabeçalho `go 1.NN trace`); os demais perfis entram sem tipo e a análise infere pelos tipos de valor (RFC-0003 §3).
- **2026-11-28 — CLI: fontes citadas em BE-F3-008 (BE-F3-008).** csv e docx estão em `render/csv` e `render/docx`, com `New()` sem argumentos; o pacote de exportação de PDF é `exporters/pdf`, módulo próprio. O trace do `Bundle` é `analysis.Load` e `analysis.Bundle` (`Trace()`), não `tracex` direto. Os perfis gravados estão em `analysis/testdata` e `detector/*/testdata` (`tools/record/main.go`), e não em `internal/testprog/testdata/recorded/`, que não existe.
- **2026-11-28 — CLI: distribuição (§10, owner) segue aberta.** A tarefa garante `go build` (alvo `build` do `Makefile`, com `bin/gopherscope`) e `go install`; nenhum empacotamento.

- **2026-11-29 — CLI `gopherscope collect` (BE-F4-004): ordem, pares e janela.** O segundo retrato de cada par (`heap`, e `goroutine` nas receitas `goroutine-growth` e `full`) espera o `PairGap` da receita contado desde o primeiro (R3 e R4, V11). A variável `pairGapOverride` só existe para o teste, que não pode esperar 60 s; o CLI nunca a altera. O `goroutine` busca o perfil proto e o dump `?debug=2` (R3 lista os dois); a análise escolhe o dump mais recente (`analysis/bundle.go`). `trace` usa `--window` quando o usuário o dá; sem ele, a janela da receita (5 s).
- **2026-11-29 — CLI `collect`: `--window` em segundos inteiros.** `seconds=N` do `net/http/pprof` é inteiro, e `0` cairia no padrão de 30 s do servidor (V8). Por isso `--window` menor que 1 s ou fracionário é erro de uso (código 1), e não é arredondado.
- **2026-11-29 — CLI `collect`: aviso de `block` e `mutex` vazios no relatório (R3).** `analyze` ganhou `analyzeWith(args, stdout, stderr, notes)`: o `collect` passa as notas, e elas entram em `Warnings` do relatório. A alteração em `analyze.go` ficou fora de `Arquivos:` de BE-F4-004; o motivo é que o relatório, não só o stderr, deve trazer o aviso. Um perfil de `block` ou `mutex` sem amostras é o sinal de que a taxa não estava ligada no alvo (V8).
- **2026-11-29 — CLI `collect`: `gc=1` e nomes.** A receita com `ForceGC` pede `heap?gc=1` (V8). Os nomes dos arquivos são `cpu.pprof`, `heap.pprof`, `allocs.pprof`, `block.pprof`, `mutex.pprof`, `goroutine.pprof`, `goroutine.txt`, `threadcreate.pprof`, `goroutineleak.pprof`, `trace.out`; o segundo retrato de um par leva `-2` antes da extensão (`heap-2.pprof`).
- **2026-11-29 — CLI `collect`: `--header` inválido.** A `flag` da biblioteca padrão imprime o valor rejeitado na própria mensagem de erro. O `collect` marca o cabeçalho malformado e responde com código 1 e uma mensagem sem o valor (RFC-0013 §7).
- **2026-11-29 — CLI `collect`: limite do corpo e prazo.** Cada perfil tem limite de 256 MiB (`maxProfileBytes`, variável só para o teste de limite); o prazo de cada requisição é `--timeout` mais a maior janela da sessão. Certificado HTTPS que não verifica é erro de leitura (código 2); não há opção para ignorá-lo.
- **2026-11-29 — CLI `collect`: URL do alvo.** A URL recebida é a base do pprof com o prefixo (PRJ-06 §5), sem adivinhar por framework. Nenhuma URL nem cabeçalho entra no relatório; as mensagens de erro mostram a URL sem senha (`Redacted`).
- **2026-12-02 — BE-F5-011: itens abertos ficam para depois da v1.0.0 (decisão do owner).** Na conferência de publicação da v1.0.0 (BE-F5-011, Passo 4, item 7), o owner decidiu manter abertos, com ele como dono, os itens de §10 que ainda não tinham decisão: distribuição do binário (`go install`, releases com binários). Nenhum deles muda a API congelada na BE-F4-008 nem o esquema do relatório; cada um vira tarefa só por decisão do owner.
