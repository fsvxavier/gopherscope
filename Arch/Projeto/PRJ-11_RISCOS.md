# PRJ-11 — Riscos

**Projeto GopherScope** · v0.1 (proposta) · 2026-11-22 · Origem: pesquisa registrada em PRJ-12

Registro único. Probabilidade e impacto em três níveis (B, M, A).

| ID | Risco | P | I | Gatilho observável | Mitigação |
|---|---|---|---|---|---|
| PRJ-11/R-DET-01 | **Falso positivo** tira a confiança no relatório | A | A | problema de severidade alta num serviço saudável | confiança explícita em todo problema; caso "não dispara" obrigatório por detector (PRJ-08 §3); limiares configuráveis (ADR-0013) |
| PRJ-11/R-DET-02 | **Falso negativo**: o defeito existe e não aparece | M | M | defeito plantado não é encontrado | programas-cobaia por problema; o relatório lista o que foi e o que não foi coletado |
| PRJ-11/R-DET-03 | **Nomes de função do runtime mudam** entre versões do Go e os detectores param de casar | A | A | perfil gravado de versão nova falha na suíte | lista de símbolos versionada e perfis gravados por versão (RFC-0003 §5 R6); já observado: `runtime.scanobject` não existe no Go 1.27 e `sync.Mutex` passou a viver em `internal/sync` (PRJ-12 §2 V9) |
| PRJ-11/R-DET-04 | **Atribuição errada de linha** por inlining ou por binário sem símbolos | M | A | problema aponta linha que não contém a chamada | usar as linhas de inlining do perfil; avisar quando o binário foi construído com `-ldflags=-s -w` ou `-trimpath` muda os caminhos |
| PRJ-11/R-DET-05 | **Limiar padrão não separa o defeito do serviço saudável** em todo serviço: `cpu.serialization_share` (a referência codifica JSON em cada chamada) e `mem.churn_share` (a referência tem um sítio de alocação com fração perto da do defeito) não dão 1,5 de margem dos dois lados (BE-F4-006, medição de 2026-11-29) | M | M | `cpu.serialization` ou `mem.alloc_churn` de severidade `medium` num serviço saudável | padrão mantido; ajustar o limiar no serviço afetado com `WithThresholds` (`options.go`); se o padrão precisar mudar, a medição vai antes e a mudança é revisão em RFC-0004 §10.1 e RFC-0005 §10.1. Não ajustar o padrão para caber: a regra precisa de outro sinal, em tarefa nova |
| PRJ-11/R-DEP-01 | **`golang.org/x/exp/trace` é experimental** e pode mudar ou sumir | M | M | quebra de compilação ao atualizar | isolar em `tracex` (ADR-0007); fixar versão; o trace é a única área afetada |
| PRJ-11/R-DEP-02 | **Biblioteca de PDF** fica sem manutenção | M | B | sem versão nova em 12 meses | exportador em módulo separado, atrás de interface (ADR-0010) |
| PRJ-11/R-DEP-03 | **Framework quebra o adaptador** numa versão maior | M | B | CI do adaptador falha | um módulo por framework e por versão maior (ADR-0002) |
| PRJ-11/R-SEG-01 | **Endpoint exposto** sem autorização | M | A | relato ou varredura | fechado por padrão (ADR-0011); aviso no log ao montar com autorização aberta |
| PRJ-11/R-SEG-02 | **Dado sensível no relatório exportado** | M | A | relato | máscara de rótulos; sem argumentos de função; aviso no arquivo (PRJ-07 §3, §4) |
| PRJ-11/R-OPE-01 | **A coleta piora o incidente** que se quer diagnosticar | M | A | latência sobe durante a sessão | limites de PRJ-09 §3; aviso antes de perfil caro; uma sessão por vez |
| PRJ-11/R-OPE-02 | **Várias réplicas**: a página consulta uma réplica diferente da que coletou | A | M | sessão "não encontrada" | identificador de instância na página; documentar afinidade ou acesso direto (PRJ-09 §4) |
| PRJ-11/R-OPE-03 | **Janela curta não pega o problema** intermitente | A | M | relatório limpo com sintoma presente | disparo automático por limiar e flight recorder (F3, F4) |
| PRJ-11/R-ESC-01 | **Escopo cresce** para profiling contínuo | M | M | pedido de histórico e de armazenamento | não-objetivo declarado (PRJ-01 §5); integrar com quem já faz isso |
| PRJ-11/R-ACV-01 | **Acervo diverge do código** | M | M | tarefa contradiz RFC | regra de autoridade e validadores (`Arch/README.md`) |
| PRJ-11/R-CUS-01 | **Pausa longa do mundo** ao coletar `goroutine` com muitas goroutines vivas: uma sessão para o serviço por cerca de 1,1 a 1,5 s com 100 mil goroutines (medido em 2026-11-29, `docs/overhead/stw-goroutine.txt`) | M | A | sessão de `goroutine` com 100 mil goroutines vivas, ou latência de cauda que sobe no momento da coleta | aviso da página acima de 100 mil goroutines (PRJ-09 §2); documentado em `docs/overhead.md` §7.2 e no README; não coletar `goroutine` em sequência com muitas goroutines (PRJ-09 §2) |
