# PRJ-03 — Especificação funcional

**Projeto GopherScope** · v0.1 (proposta) · 2026-11-22 · Origem: pedido do owner na thread do projeto

Este documento lista **o que a ferramenta faz**, em módulos e requisitos (`PRJ-03/FR-NNN`) que as tarefas do Plano citam em `Referências:`. O **como** fica nos RFCs.

## 1. Modelo de produto: um pipeline, três entradas

```
entrada ──► coleta ──► normalização ──► detectores ──► relatório ──► exportação
```

| Entrada | Quem usa | Fonte dos perfis |
|---|---|---|
| Handler HTTP embutido | Dev, SRE | o próprio processo, via `runtime/pprof` |
| API Go (`gopherscope.Run`) | testes, jobs, benchmarks | o próprio processo |
| CLI offline | Tech lead | arquivos `.pprof` e `trace.out` já coletados |

As três entradas produzem o mesmo `Report` (DER-02).

## 2. Módulos funcionais

| Módulo | Nome | RFC |
|---|---|---|
| M1 | Coleta de perfis | RFC-0002 |
| M2 | Análise e detectores | RFC-0003, RFC-0004, RFC-0005, RFC-0006, RFC-0007 |
| M3 | Integração HTTP e adaptadores | RFC-0009 |
| M4 | Relatório HTML | RFC-0010 |
| M5 | Exportação | RFC-0011 |
| M6 | Execution trace | RFC-0008 |
| M7 | CLI, segurança e operação | RFC-0012, RFC-0013 |
| M8 | Integração com OpenTelemetry | RFC-0014 |

## 3. Requisitos funcionais

Colunas: **Fase** é a fase do Plano que entrega o requisito (`Arch/Plano/Backend/roadmap.md` §2).

### 3.1 M1 Coleta de perfis

| ID | Requisito | Fase | Fonte |
|---|---|---|---|
| PRJ-03/FR-001 | Coleta perfil de CPU por uma janela configurável (padrão 30 s) | F1 | RFC-0002 §5 R1 |
| PRJ-03/FR-002 | Coleta heap e expõe as quatro visões `inuse_space`, `inuse_objects`, `alloc_space`, `alloc_objects` do mesmo perfil | F1 | RFC-0002 §5 R2 |
| PRJ-03/FR-003 | Coleta `allocs`, `goroutine`, `threadcreate`, `block` e `mutex` | F1 | RFC-0002 §5 R3 |
| PRJ-03/FR-004 | Liga `block` e `mutex` só durante a janela e restaura as taxas anteriores ao terminar | F1 | ADR-0006; RFC-0002 §5 R4 |
| PRJ-03/FR-005 | Coleta dois retratos do mesmo perfil com intervalo e calcula a diferença (modo delta) | F1 | RFC-0002 §5 R5 |
| PRJ-03/FR-006 | Coleta o perfil `goroutineleak` quando o runtime o oferece e degrada para a heurística quando não | F1 | ADR-0008; RFC-0006 §5 |
| PRJ-03/FR-007 | Nunca roda duas sessões de coleta ao mesmo tempo no processo | F1 | RFC-0002 §6 |
| PRJ-03/FR-008 | Guarda o perfil bruto de cada sessão para download no formato `pprof` | F2 | RFC-0010 §4 |
| PRJ-03/FR-009 | Registra na sessão a versão do Go, o módulo principal, `GOMAXPROCS` e as taxas de amostragem usadas | F1 | DER-02 §2 |
| PRJ-03/FR-010 | Oferece receitas de coleta por sintoma (CPU alta, memória subindo, latência com CPU baixa, travado, completo) | F1 | PRJ-04 §4; RFC-0002 §5 R7 |

### 3.2 M2 Análise e detectores

| ID | Requisito | Fase | Fonte |
|---|---|---|---|
| PRJ-03/FR-020 | Atribui cada problema ao primeiro quadro de pilha do código do usuário, com função, arquivo e linha | F1 | ADR-0005; RFC-0003 §5 |
| PRJ-03/FR-021 | Detecta os problemas de CPU do catálogo | F1 | PRJ-04 §3.1; RFC-0004 |
| PRJ-03/FR-022 | Detecta os problemas de memória do catálogo | F1 | PRJ-04 §3.2; RFC-0005 |
| PRJ-03/FR-023 | Detecta os problemas de concorrência do catálogo | F1 | PRJ-04 §3.3; RFC-0006 |
| PRJ-03/FR-024 | Detecta os problemas de I/O e integração do catálogo | F1 | PRJ-04 §3.4; RFC-0007 |
| PRJ-03/FR-025 | Todo problema traz severidade, confiança, evidência numérica e sugestão de correção | F1 | PRJ-04 §2; DER-02 §3 |
| PRJ-03/FR-026 | Todo limiar de detector é configurável e tem valor padrão documentado | F1 | ADR-0013 |
| PRJ-03/FR-027 | Aceita detectores escritos pelo usuário, pela mesma interface dos nativos | F4 | RFC-0003 §4.1 |
| PRJ-03/FR-028 | Permite silenciar um problema por código e por função, com justificativa | F4 | RFC-0003 §5 R9 |

### 3.3 M3 Integração HTTP e adaptadores

| ID | Requisito | Fase | Fonte |
|---|---|---|---|
| PRJ-03/FR-030 | Expõe um `http.Handler` único com a página, a API JSON e os downloads | F2 | ADR-0002; RFC-0009 §4 |
| PRJ-03/FR-031 | Monta em `net/http` e em roteadores compatíveis (chi, gorilla/mux) sem adaptador | F2 | PRJ-06 §2 |
| PRJ-03/FR-032 | Oferece adaptador para gin, echo, fiber e fasthttp, cada um em módulo Go separado | F2 | ADR-0002; PRJ-06 §2 |
| PRJ-03/FR-033 | O prefixo de rota é configurável e a página funciona atrás de proxy reverso com subcaminho | F2 | RFC-0009 §5 R3 |
| PRJ-03/FR-034 | A coleta longa não é cortada pelo `WriteTimeout` do servidor: a página dispara a sessão e consulta o estado | F2 | RFC-0009 §5 R4 |

### 3.4 M4 Relatório HTML

| ID | Requisito | Fase | Fonte |
|---|---|---|---|
| PRJ-03/FR-040 | Página HTML autocontida, sem requisição a servidor externo | F2 | ADR-0009 |
| PRJ-03/FR-041 | Abre pelo resumo (contagem por severidade e os problemas mais graves) | F2 | PRJ-02 §3 |
| PRJ-03/FR-042 | Cada problema mostra função, arquivo, linha, pilha resumida, evidência, confiança e sugestão | F2 | RFC-0010 §3 |
| PRJ-03/FR-043 | Mostra as tabelas de topo por perfil (equivalente ao `top` do pprof) | F2 | RFC-0010 §3 |
| PRJ-03/FR-044 | Mostra um flame graph por perfil, em SVG gerado no servidor | F3 | RFC-0010 §5 |
| PRJ-03/FR-045 | Texto em pt-BR e en-US | F2 | RFC-0010 §5 R6; RFC-0015 §5 R3, R9 |
| PRJ-03/FR-047 | Cada problema é explicado em linguagem simples: o que acontece, onde, quanto custa (número relativo e formatado no idioma), por que importa e o que fazer, com a ressalva de confiança; sem IA | F2 | RFC-0015 §3.1, §5 |
| PRJ-03/FR-046 | Compara duas sessões e mostra o que piorou e o que melhorou | F4 | RFC-0010 §5 R8 |

### 3.5 M5 Exportação

| ID | Requisito | Fase | Fonte |
|---|---|---|---|
| PRJ-03/FR-050 | Exporta os problemas em CSV, com colunas estáveis | F3 | DER-02 §5; RFC-0011 §5 |
| PRJ-03/FR-051 | Exporta o relatório em DOCX | F3 | ADR-0010; RFC-0011 §5 |
| PRJ-03/FR-052 | Exporta o relatório em PDF, sem depender de navegador nem de binário externo | F3 | ADR-0010; RFC-0011 §5 |
| PRJ-03/FR-053 | Exporta o `Report` completo em JSON | F2 | DER-02 |

### 3.6 M6 Execution trace

| ID | Requisito | Fase | Fonte |
|---|---|---|---|
| PRJ-03/FR-055 | Coleta execution trace por uma janela curta (padrão 5 s) | F3 | RFC-0008 §5 |
| PRJ-03/FR-056 | Mantém um flight recorder opcional e grava a janela recente sob demanda | F3 | ADR-0007; RFC-0008 §5 |
| PRJ-03/FR-057 | Extrai do trace os problemas de paralelismo e de latência de GC e de escalonador | F3 | PRJ-04 §3.3, §3.5; RFC-0008 |

### 3.7 M7 CLI, segurança e operação

| ID | Requisito | Fase | Fonte |
|---|---|---|---|
| PRJ-03/FR-060 | CLI analisa arquivos `.pprof` e `trace.out` e gera o mesmo relatório | F3 | RFC-0013 |
| PRJ-03/FR-061 | CLI coleta de um serviço remoto pelo `/debug/pprof` padrão | F4 | RFC-0013 §5 |
| PRJ-03/FR-070 | O handler recusa requisição sem autorização por padrão; quem integra fornece a função de autorização | F2 | ADR-0011; RFC-0012 §5 |
| PRJ-03/FR-071 | Limita a frequência de sessões e a duração máxima da janela | F2 | RFC-0012 §5 |
| PRJ-03/FR-072 | Registra em log estruturado quem iniciou cada sessão e o que foi coletado | F2 | RFC-0012 §8 |
| PRJ-03/FR-073 | Oferece disparo automático por limiar (CPU, memória, número de goroutines) | F4 | RFC-0012 §5 R8 |

### 3.8 M8 Integração com OpenTelemetry

| ID | Requisito | Fase | Fonte |
|---|---|---|---|
| PRJ-03/FR-080 | A integração com OpenTelemetry vive em módulo Go separado; o módulo raiz não importa o OTel, e o destino da telemetria é o do SDK da aplicação | F3 | ADR-0016; RFC-0014 §4.1 |
| PRJ-03/FR-081 | Emite um span por sessão de diagnóstico e um por passo de coleta e de análise | F3 | RFC-0014 §5 R4, R5 |
| PRJ-03/FR-082 | Emite métricas de sessões, de duração e de problemas por código, severidade e confiança | F3 | RFC-0014 §3, §5 R6 |
| PRJ-03/FR-083 | Emite um registro de log do OTel por problema, com código, severidade, função, arquivo e linha, correlacionado ao span da sessão | F3 | RFC-0014 §5 R7 |
| PRJ-03/FR-084 | Correlaciona problemas de CPU e de goroutines com `trace_id` e `span_id` por rótulos de pprof e mostra no problema os traces que mais contribuíram | F3 | RFC-0014 §5 R8 a R11; DER-02 §3 |

## 4. Roadmap funcional por fase

| Fase | Entrega | Requisitos |
|---|---|---|
| F0 Fundação | repositório, CI, modelo de dados, leitor de perfis | base para todos |
| F1 Coleta e detectores | diagnóstico pela API Go, saída JSON | FR-001 a FR-007, FR-009, FR-010, FR-020 a FR-026 |
| F2 HTTP e relatório | página HTML em todos os frameworks | FR-008, FR-030 a FR-034, FR-040 a FR-043, FR-045, FR-053, FR-070 a FR-072 |
| F3 Exportação, trace, CLI e OpenTelemetry | CSV, DOCX, PDF, trace, flame graph, CLI, OpenTelemetry | FR-044, FR-050 a FR-052, FR-055 a FR-057, FR-060, FR-080 a FR-084 |
| F4 Maturidade | comparação, detectores do usuário, disparo automático; API e esquema congelados, sem tag | FR-027, FR-028, FR-046, FR-061, FR-073 |
| F5 Dashboards e v1.0 | dashboards do Grafana para a integração OpenTelemetry, stack local de referência, achado ligado ao trace, valor da evidência como métrica, demonstração dos 22 códigos; p99 do trace investigado (PRJ-09 §2); publicação da v1.0.0 | nenhum FR novo: os pedidos do owner de 2026-11-29 são rastreados pelo ADR-0026, por RFC-0017 e RFC-0014 R14, e pela decisão sobre o p99 em PRJ-09 §2 |

## 5. Requisitos não funcionais

| Tema | Requisito | Fonte |
|---|---|---|
| Custo parado | zero goroutine e zero amostragem extra enquanto não há sessão (exceto flight recorder, se ligado) | PRJ-09 §1 |
| Dependências do núcleo | só a biblioteca padrão, `github.com/google/pprof/profile` e `golang.org/x/exp/trace` | ADR-0003, ADR-0007 |
| Versão do Go | mínimo Go 1.26 | ADR-0012 |
| Concorrência | todo `go test` com `-race` | PRJ-08 §2 |
| Cobertura | 98% no módulo | PRJ-08 §2 |
