# PRJ-07 — Segurança e privacidade

**Projeto GopherScope** · v0.1 (proposta) · 2026-11-22 · Origem: pedido do owner na thread do projeto

## 1. Por que este endpoint é sensível

Um endpoint de profiling exposto sem proteção permite a quem o alcança:

| Risco | Como acontece |
|---|---|
| **Negação de serviço** | disparar perfis de CPU, trace e dumps de goroutine em sequência consome CPU e memória do serviço |
| **Vazamento de estrutura interna** | nomes de função, caminhos de arquivo, dependências e versões revelam a arquitetura |
| **Vazamento de dados** | o dump de goroutines traz argumentos de função em forma bruta; rótulos de pprof podem conter identificadores de usuário ou de tenant |
| **Vazamento da linha de comando** | o `/debug/pprof/cmdline` padrão expõe os argumentos do processo, que às vezes contêm segredo |

## 2. Postura

1. **Fechado por padrão.** Sem função de autorização configurada, o handler responde `403` a tudo (ADR-0011). Não existe modo "aberto em desenvolvimento" implícito; abrir exige uma opção com nome explícito.
2. **Quem autoriza é o serviço.** O GopherScope recebe `func(*http.Request) error` e não implementa login. O serviço usa o que já tem (sessão, token, mTLS, rede interna).
3. **Limite de uso.** Uma sessão por vez, intervalo mínimo entre sessões e janela máxima (RFC-0012 §5).
4. **Sem linha de comando, sem variável de ambiente.** O relatório nunca inclui argumentos do processo nem ambiente.
5. **Sem saída de rede.** A página não carrega recurso externo (ADR-0009) e a biblioteca não envia dado a lugar nenhum.
6. **Nada em disco sem pedido.** Sessões ficam em memória, com limite (PRJ-05 §6).

## 3. Dados no relatório

| Dado | Vai para o relatório? | Observação |
|---|---|---|
| Nome de função, arquivo e linha | sim | é o propósito da ferramenta |
| Caminho absoluto de arquivo de build | reduzido | o prefixo do módulo é mantido; o diretório da máquina de build é cortado (RFC-0003 §5 R5) |
| Rótulos de pprof | chave e valor, com lista de chaves a mascarar | configurável (RFC-0012 §5 R5) |
| Argumentos de função do dump de goroutines | não | o dump bruto só sai no download do perfil, que exige a mesma autorização |
| Versão do Go, módulo principal e dependências | sim | útil para reproduzir; pode ser desligado |
| Telemetria por OpenTelemetry (spans, métricas, logs) | segue as mesmas regras do relatório | só com o módulo `integrations/otel`; o registro de log de um problema leva função, arquivo e linha, e pode ser desligado ou filtrado por severidade (RFC-0014 §7) |
| `trace_id` e `span_id` vindos de rótulos de pprof | sim, em `exemplars` | identificadores opacos; passam pela máscara de rótulos (RFC-0014 §5 R12) |

## 4. Exportação

Arquivos exportados (CSV, DOCX, PDF) saem do controle do serviço. Todo arquivo traz no cabeçalho a data, o serviço e o aviso de que contém detalhes internos. Células de CSV que começam com `=`, `+`, `-` ou `@` são neutralizadas para evitar injeção de fórmula em planilha (RFC-0011 §5 R3).

## 5. Cadeia de dependências

O módulo raiz tem duas dependências externas (PRJ-05 §3). Adaptadores e exportador de PDF são módulos separados, de modo que o serviço só traz o que usa (ADR-0002). `govulncheck` roda no CI (PRJ-08 §2).
