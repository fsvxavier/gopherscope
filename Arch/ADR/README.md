# ADR — Architecture Decision Records do GopherScope

Registro das decisões estruturais. O ADR registra **a decisão**; o RFC registra o desenho
implementável. ADR aceito não é editado: mudança gera um novo ADR que substitui o anterior e cita
os dois (`AGENTS.md` §3); esclarecimento que não muda a decisão entra como **nota de revisão** no
cabeçalho. Modelo em `TEMPLATE.md`.

- Arquivos em `backend/ADR-NNNN-<slug>.md`. Não há trilha de frontend (ADR-0014).
- Todo ID está em `Arch/_meta/ids.tsv`; `python3 Arch/_tools/check_ids.py Arch` valida citações.
- Formato: o dos ADRs de exemplo enviados pelo owner em 2026-11-23. Cabeçalho com Status, Data,
  Decisores, Origem e Referências; notas de revisão; Contexto; Decisão numerada; Estrutura de
  pastas quando a decisão desenha uma árvore; Alternativas em tabela; Consequências (positivas,
  negativas, neutras e impacto em outros documentos); Reversibilidade e gatilhos.

**Estado desta linha de base:** os ADR-0001 a ADR-0019 foram aceitos pelo owner em 2026-11-25 os ADR-0020 a ADR-0022 em 2026-11-26 e o ADR-0023 em 2026-11-27; os ADR-0001 a ADR-0025 estão como
`✅ Aceito` e são imutáveis: mudança gera um novo ADR que substitui o anterior. O ADR-0026 (2026-11-29) está `🟡 Proposto`.

## 1. Índice

| ID | Título | Status |
|---|---|---|
| [ADR-0001](backend/ADR-0001-biblioteca-embutivel-e-cli.md) | GopherScope é uma biblioteca Go embutível, com um CLI do mesmo código para análise offline | ✅ Aceito |
| [ADR-0002](backend/ADR-0002-nucleo-sem-framework-adaptadores-em-modulos.md) | Núcleo sem framework: um `http.Handler` único e um módulo Go por adaptador | ✅ Aceito |
| [ADR-0003](backend/ADR-0003-leitura-de-perfis-com-google-pprof-profile.md) | Perfis são lidos com `github.com/google/pprof/profile`, nunca por subprocesso | ✅ Aceito |
| [ADR-0004](backend/ADR-0004-deteccao-deterministica-por-regras.md) | Detecção exclusivamente determinística, por regras documentadas; nenhuma IA no caminho de decisão | ✅ Aceito |
| [ADR-0005](backend/ADR-0005-atribuicao-ao-quadro-do-usuario.md) | Todo problema é atribuído ao primeiro quadro de pilha do código do usuário | ✅ Aceito |
| [ADR-0006](backend/ADR-0006-coleta-in-process-uma-sessao-por-vez.md) | Coleta in-process pelo `runtime/pprof`, uma sessão por vez, com `block` e `mutex` ligados só na janela | ✅ Aceito |
| [ADR-0007](backend/ADR-0007-trace-com-flight-recorder-e-x-exp-trace.md) | Execution trace coletado pela biblioteca padrão e lido com `golang.org/x/exp/trace`, isolado num pacote | ✅ Aceito |
| [ADR-0008](backend/ADR-0008-goroutine-leak-pelo-runtime-com-heuristica.md) | Goroutine leak: perfil `goroutineleak` do runtime quando existe, heurística de crescimento quando não | ✅ Aceito |
| [ADR-0009](backend/ADR-0009-relatorio-html-autocontido.md) | Relatório em HTML autocontido, renderizado no servidor, sem recurso externo | ✅ Aceito |
| [ADR-0010](backend/ADR-0010-exportadores-csv-docx-pdf.md) | Exportação: CSV e DOCX só com a biblioteca padrão; PDF em módulo separado, em Go puro | ✅ Aceito |
| [ADR-0011](backend/ADR-0011-endpoint-fechado-por-padrao.md) | Endpoint fechado por padrão: sem função de autorização, o handler recusa tudo | ✅ Aceito |
| [ADR-0012](backend/ADR-0012-go-minimo-1-26.md) | Versão mínima do Go: 1.26 | ✅ Aceito |
| [ADR-0013](backend/ADR-0013-limiares-configuraveis-com-padrao-documentado.md) | Todo limiar de detector é configurável e tem valor padrão documentado no RFC | ✅ Aceito |
| [ADR-0014](backend/ADR-0014-acervo-no-modelo-de-referencia.md) | A documentação segue o modelo de acervo do projeto de origem | ✅ Aceito |
| [ADR-0015](backend/ADR-0015-anti-hallucination-antes-da-skill-de-implementacao.md) | Skill `anti-hallucination` antes de escolher a skill de implementação | ✅ Aceito |
| [ADR-0016](backend/ADR-0016-integracao-opentelemetry-opcional.md) | Integração com OpenTelemetry opcional, em módulo separado, só pela API do OTel; o SDK da aplicação decide o destino | ✅ Aceito |
| [ADR-0017](backend/ADR-0017-estrutura-de-pacotes-em-pipeline.md) | Estrutura de pacotes em pipeline de cinco etapas, com portas por interface e módulos satélites | ✅ Aceito |
| [ADR-0018](backend/ADR-0018-biblioteca-decimal-unica-apd.md) | Biblioteca decimal única: `cockroachdb/apd/v3`, só dentro de `pkg/decimal`; as demais são proibidas | ✅ Aceito |
| [ADR-0019](backend/ADR-0019-mutation-testing-nos-detectores.md) | Mutation testing com gremlins em `analysis` e `detector/**`, com gate bloqueante só nos detectores | ✅ Aceito |
| [ADR-0020](backend/ADR-0020-exemplos-de-uso-em-examples.md) | Todo exemplo de uso vive em `examples/<nome>/`, como módulo próprio, com código, comandos e relatórios gerados | ✅ Aceito |
| [ADR-0021](backend/ADR-0021-exemplos-de-sucesso-e-um-por-problema.md) | Exemplos: um de sucesso (`healthy`) e um por problema detectável por pprof, com o relatório do problema e o corrigido | ✅ Aceito |
| [ADR-0022](backend/ADR-0022-testes-ao-vivo-com-container.md) | Testes ao vivo de servidor externo rodam em Docker com testcontainers-go, num módulo satélite `tests/live` | ✅ Aceito |
| [ADR-0023](backend/ADR-0023-driver-de-banco-dos-exemplos-em-pkg-sqltest.md) | O driver de banco simulado dos exemplos vem do wrapper `pkg/sqltest`, não do próprio exemplo | ✅ Aceito |
| [ADR-0024](backend/ADR-0024-modos-de-integracao-amigaveis.md) | Integração com API, worker e gRPC pelo mesmo handler HTTP ou pela API Go, em exemplos que um júnior implementa, entende e explica | ✅ Aceito |
| [ADR-0025](backend/ADR-0025-terceiro-idioma-es-ES.md) | O relatório e a página saem em três idiomas: pt-BR, en-US e es-ES | ✅ Aceito |
| [ADR-0026](backend/ADR-0026-dashboards-grafana-e-stack-local-de-referencia.md) | Dashboards do Grafana importáveis e uma stack local de referência em `examples/dashboards`, provados por teste estático e ao vivo | 🟡 Proposto |

## 2. Decisões que mais mudam o projeto

Se o owner for revisar só algumas, estas são as que redefinem escopo: ADR-0001 (biblioteca e não
serviço), ADR-0004 (regras e não IA), ADR-0010 (como exportar DOCX e PDF), ADR-0011 (fechado por
padrão), ADR-0012 (Go 1.26 como mínimo) e ADR-0016 (OpenTelemetry opcional, em módulo separado). Revisados em 2026-11-25 e de efeito sobre o processo: ADR-0015 (verificação do início à entrega) e ADR-0019 (gate de mutação nos detectores).

## 3. Decisões do projeto de origem que não se aplicam

Os ADRs de exemplo enviados pelo owner incluem decisões de um SaaS com banco e mensageria. As que
têm equivalente aqui viraram ADR: estrutura do código (ADR-0017), observabilidade por OpenTelemetry
(ADR-0016), skill de verificação do início à entrega (ADR-0015), biblioteca decimal única (ADR-0018) e mutation testing com gate nos pacotes críticos (ADR-0019). As que não têm objeto numa biblioteca
de diagnóstico ficaram de fora, e isso fica registrado para ninguém criá-las por analogia:

| Decisão do projeto de origem | Por que não há ADR equivalente |
|---|---|
| Monólito modular com outbox transacional | Não há banco, fila nem evento de domínio; os eventos de sessão saem por um observador em memória (RFC-0012 §8). |
| Zero `float64` em valor monetário | Não há valor monetário hoje. Frações e percentuais de perfil são estatística; contagens e bytes são inteiros (DER-01). A parte que vale aqui, a biblioteca decimal única e a proibição de ponto flutuante em dinheiro se ele surgir, está em ADR-0018. |
| UUID v7 como chave primária | Não há tabela. O identificador de sessão é definido em DER-02 §2. |
| Stack de serviço (framework HTTP, PostgreSQL, RabbitMQ, Valkey, storage S3) | A biblioteca não tem banco, fila, cache nem storage, e o núcleo não usa framework (ADR-0002, PRJ-05 §3). |
| Wrappers `pkg/` como único ponto de infraestrutura | A regra vale; a biblioteca não tem infraestrutura para embrulhar (o driver do satélite de testes fica em `tests/live/pkg`, ADR-0022); o único HTTP externo é o do `gopherscope collect`, já previsto em ADR-0017 §11. Não precisa de ADR próprio. |
| Observabilidade da própria aplicação com Alloy, Mimir, Tempo, Loki e Grafana; carga com k6 | A biblioteca não escolhe o destino da telemetria: só emite pela API do OpenTelemetry, e o SDK da aplicação decide (ADR-0016). O custo de coleta é medido por benchmark (PRJ-09), não por teste de carga. A stack da Grafana entra como backend de referência na documentação (ADR-0016 item 14) e, se o ADR-0026 for aceito, como stack local de exemplo com dashboards em `examples/dashboards` (RFC-0017). |
| Migrações com Atlas e stack local por Docker Compose | A biblioteca não tem banco nem serviço a subir. Os testes ao vivo sobem container Postgres e servidor HTTP só no satélite `tests/live` (ADR-0022); não há migração. A única stack local por Docker Compose é a de observabilidade de `examples/dashboards`, que é exemplo e não serviço do produto (ADR-0026, proposto). |
