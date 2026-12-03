# Architecture.pt-BR.md — GopherScope

[English](Architecture.md) · [Português (Brasil)](Architecture.pt-BR.md) · [Español](Architecture.es-ES.md)

**Versão:** 0.1 (proposta) · **Data:** 2026-11-22 · **Revisão:** 2026-12-02 (F5: dashboards, achados ligados ao trace e p99 do trace medido na BE-F5-010, mediana +1,9%; todas as tarefas concluídas; as tags da v1.0.0 esperam o owner)

Este documento é o mapa da arquitetura para quem vai construir a biblioteca: o que existe, como as
partes se ligam e qual ADR ou RFC fixa cada ponto. É uma **síntese** de PRJ-05, dos ADRs e dos
RFCs. Ele não decide nada novo: se divergir da fonte citada, vale a fonte
(`ADR > RFC > DER > Projeto > Plano`) e a divergência é bug do acervo. O que o produto precisa
fazer está em `PRD.pt-BR.md`.

---

## 1. Visão em uma página

- **Biblioteca Go embutível**, com um CLI do mesmo código (ADR-0001).
- **Núcleo sem framework:** um `http.Handler`; um módulo Go por adaptador (ADR-0002).
- **Perfis lidos com `github.com/google/pprof/profile`**, sem subprocesso (ADR-0003).
- **Detecção determinística por regras**; nenhuma IA no caminho de decisão (ADR-0004).
- **Atribuição ao quadro do usuário:** função, arquivo e linha do código do serviço (ADR-0005).
- **Coleta in-process**, uma sessão por vez, `block` e `mutex` só na janela (ADR-0006).
- **Trace** coletado pela biblioteca padrão e lido com `golang.org/x/exp/trace`, isolado (ADR-0007).
- **Goroutine leak** pelo perfil do runtime quando existe, com heurística de crescimento (ADR-0008).
- **HTML autocontido**, gerado no servidor (ADR-0009).
- **CSV e DOCX** com a biblioteca padrão; **PDF** em módulo separado (ADR-0010).
- **Fechado por padrão** (ADR-0011). **Go 1.26** no mínimo (ADR-0012). **Limiares configuráveis** (ADR-0013).
- **Texto humanizado:** cada problema vira texto em linguagem simples (o quê, onde, quanto custa, por que importa, o que fazer), por catálogo determinístico com números formatados por idioma (RFC-0015).
- **Observabilidade:** o módulo OpenTelemetry liga cada achado ao trace e grava o valor da evidência como métrica (RFC-0014). Seis dashboards do Grafana, gerados do catálogo, e uma stack local em `examples/dashboards` (ADR-0026, RFC-0017).

## 2. Contexto do sistema (C4 nível 1)

```mermaid
flowchart LR
  P[Dev, SRE, Tech lead] -->|HTTPS| GS
  subgraph SVC[Servico Go do usuario]
    APP[Aplicacao] -->|monta o handler| GS[GopherScope]
    GS -->|le perfis| RT[Runtime do Go]
  end
  GS -->|pergunta se pode| AUTH[Autenticacao do servico]
  P -->|arquivos de perfil| CLI[gopherscope CLI]
```

Detalhe em `Arch/Diagramas/c4/c4-1-contexto.md`.

## 3. Organização do repositório

A árvore completa e as seis regras de dependência estão em PRJ-05 §3. Em resumo: módulo raiz (`collector`, `analysis`, `detector`, `tracex`, `report`, `render`, `httpapi`), `adapters/<framework>`, `exporters/pdf` e `integrations/otel` como módulos separados, `cmd/gopherscope`, `internal/testprog` e `tools/` (ferramentas de desenvolvimento). O catálogo de texto humanizado fica em `report/` (RFC-0015). A stack local de observabilidade e os dashboards do Grafana ficam em `examples/dashboards`, que é um exemplo de configuração e não um módulo Go (ADR-0026).

## 4. Pipeline

| Etapa | Pacote | Fonte |
|---|---|---|
| Coleta | `collector` | RFC-0002 |
| Normalização | `analysis` | RFC-0003 |
| Detecção | `detector/{cpu,mem,conc,ioint,rt}` | RFC-0004 a RFC-0008 |
| Relatório | `report` | DER-02 |
| Apresentação | `render/*`, `exporters/pdf` | RFC-0010, RFC-0011 |

Cada etapa depende só da anterior. Detectores não leem o runtime: recebem `ProfileView`, o que os torna testáveis com perfis gravados.

## 5. Ciclo de uma sessão pela página

1. `POST /sessions` com a receita; o handler autoriza, confere limites e devolve o identificador (RFC-0009 §4.2; RFC-0012 §5).
2. Em segundo plano, o coletor liga `block` e `mutex`, inicia a CPU, tira os retratos iniciais, espera a janela, para tudo, restaura as taxas e coleta `goroutineleak` por último (RFC-0002 §5).
3. `analysis` monta o `Bundle`; os detectores produzem os problemas; o pós-processamento funde e ordena (RFC-0003 §5).
4. A página consulta o estado e, ao fim, mostra o relatório e os botões de exportação (RFC-0010).

Sequência em `Arch/Diagramas/sequencia/01-sessao-de-diagnostico.md`; estados em `Arch/Diagramas/estados/01-sessao.md`.

## 6. Detectores

| Área | Problemas | Perfis | RFC |
|---|---|---|---|
| CPU | 6 | `cpu` | RFC-0004 |
| Memória | 5 | `heap`, `allocs` | RFC-0005 |
| Concorrência | 5 (+1 por trace) | `goroutine`, `goroutineleak`, `block`, `mutex`, `threadcreate` | RFC-0006 |
| I/O e integração | 3 | `goroutine`, `block`, `cpu` | RFC-0007 |
| Runtime | 2 | `trace` | RFC-0008 |

Catálogo em PRJ-04 §3. Os nomes de função do runtime que cada detector procura ficam num catálogo versionado por versão do Go (RFC-0003 §5 R6), porque mudam: `runtime.scanobject` não existe no Go 1.27 (PRJ-12 §2 V9).

## 7. Integração HTTP

Todos os frameworks avaliados aceitam `http.Handler` direto ou por conversor oficial; cada adaptador registra a rota e delega (PRJ-06 §2; RFC-0009 §5 R5). A sessão é assíncrona para não depender de conexão longa (RFC-0009 §3).

## 8. Dados

Sem banco. O modelo é o `Report` (DER-02). Sessões em memória, com limite; nada em disco (RFC-0012 §5 R6).

## 9. Segurança

Fechado por padrão, autorização fornecida pelo serviço, limites de frequência e de janela, máscara de rótulos, sem linha de comando nem ambiente no relatório, página sem recurso externo (PRJ-07; RFC-0012).

## 10. Operação

Nenhum custo sem sessão ativa; perfis caros com aviso; uma sessão por vez; disparo automático opcional na F4 (PRJ-09). O custo foi medido em `docs/overhead.pt-BR.md`, seção 7.1: o aumento de CPU por fase ficou abaixo do limite de 5 pontos do PRJ-09 §2 nas três rodadas, lido em pontos de um núcleo, como decidiu o owner em 2026-11-29. O limite candidato de 10% no p99 não é cumprido pelo trace (`uso-trace`, rodada r3, +32,3%); o owner mandou esse item para a tarefa BE-F5-010, antes da v1.0.0. Em 2026-12-01 essa tarefa ainda estava aberta.

## 11. Qualidade

Três camadas de teste por detector: perfil sintético, perfil gravado e programa-cobaia ao vivo com a linha esperada marcada (PRJ-08 §3). `-race` em todo teste e cobertura de 98% (PRJ-08 §2). Mutation testing diário com gate em `detector/**` (ADR-0019). Documentação godoc obrigatória (PRJ-08 §7).

## 12. Índice de decisões por tema

| Tema | ADR | RFC |
|---|---|---|
| Forma do produto | ADR-0001 | RFC-0001, RFC-0013 |
| Módulos e frameworks | ADR-0002, ADR-0017 | RFC-0009, RFC-0001 |
| OpenTelemetry | ADR-0016 | RFC-0014 |
| Dashboards e stack local | ADR-0026 | RFC-0017 |
| Processo dos agentes | ADR-0015 | — |
| Leitura de perfis | ADR-0003 | RFC-0003 |
| Detecção | ADR-0004, ADR-0013 | RFC-0004 a RFC-0008 |
| Função e linha | ADR-0005 | RFC-0003 |
| Coleta | ADR-0006, ADR-0008 | RFC-0002, RFC-0006 |
| Trace | ADR-0007 | RFC-0008 |
| Relatório e exportação | ADR-0009, ADR-0010 | RFC-0010, RFC-0011 |
| Texto humanizado dos problemas | ADR-0004, ADR-0005 | RFC-0015 |
| Qualidade dos testes | ADR-0019 | — |
| Segurança | ADR-0011 | RFC-0012 |
| Dependências e infraestrutura | ADR-0017, ADR-0018 | RFC-0001 |
| Versão do Go | ADR-0012 | RFC-0001 |
| Acervo | ADR-0014 | — |
