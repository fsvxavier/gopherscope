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

- Distribuição do binário (`go install`, releases com binários): owner.

### 10.1 Revisões registradas

- **2026-11-27 — idioma es-ES (ADR-0025, BE-F2-013).** `--lang` aceita `pt-BR`, `en-US` e `es-ES`.

- **2026-11-25 — Texto dos problemas.** Títulos, explicações e sugestões exportados são os de RFC-0015 (texto humanizado, números formatados por idioma); os valores crus continuam nas colunas e campos de evidência.
