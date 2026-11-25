# PRJ-10 — Glossário

**Projeto GopherScope** · v0.1 (proposta) · 2026-11-22 · Origem: pedido do owner na thread do projeto

Fonte dos termos. A chave técnica fica em inglês no código, no JSON e no CSV; o termo em pt-BR é o que aparece no relatório. Como cada termo vira frase em linguagem simples no texto dos problemas está em RFC-0015 §3.2.

| Chave | Termo em pt-BR | Definição | Fonte |
|---|---|---|---|
| `profile` | perfil | conjunto de amostras de pilha de um tipo de evento | PRJ-04 §1 |
| `sample` | amostra | uma pilha de chamadas com um ou mais valores | DER-02 §4 |
| `frame` | quadro | uma posição da pilha: função, arquivo e linha | DER-02 §4 |
| `user frame` | quadro do usuário | o quadro mais próximo do topo que pertence ao código do serviço, não ao runtime, à biblioteca padrão nem a dependência | ADR-0005 |
| `flat` | próprio | valor gasto na função em si, sem contar o que ela chama | RFC-0003 §3 |
| `cum` | acumulado | valor gasto na função e em tudo que ela chama | RFC-0003 §3 |
| `inuse_space` / `inuse_objects` | em uso (bytes / objetos) | memória ainda retida no momento do retrato | PRJ-04 §1 |
| `alloc_space` / `alloc_objects` | alocado (bytes / objetos) | total alocado desde o início do processo | PRJ-04 §1 |
| `snapshot` | retrato | um perfil colhido num instante | RFC-0002 §3 |
| `delta` | diferença | comparação entre dois retratos do mesmo perfil | RFC-0002 §5 R5 |
| `window` | janela | intervalo em que um perfil de duração (CPU, trace, block, mutex) é coletado | RFC-0002 §3 |
| `recipe` | receita | conjunto de perfis e parâmetros para um sintoma | PRJ-04 §4 |
| `session` | sessão | uma execução de receita, da coleta ao relatório | DER-02 §2 |
| `finding` | problema | resultado de um detector: código, local, evidência, severidade, confiança, sugestão | DER-02 §3 |
| `detector` | detector | regra que lê perfis e produz problemas | RFC-0003 §4.1 |
| `evidence` | evidência | o número e a pilha que dispararam a regra | DER-02 §3 |
| `severity` | severidade | `critical`, `high`, `medium`, `low`, `info` | PRJ-04 §2 |
| `confidence` | confiança | `high`, `medium`, `low` | PRJ-04 §2 |
| `threshold` | limiar | valor a partir do qual a regra dispara | ADR-0013 |
| `execution trace` | trace de execução | linha do tempo de eventos do runtime | PRJ-04 §1 |
| `flight recorder` | gravador de voo | trace contínuo em janela móvel, gravado sob demanda | ADR-0007 |
| `goroutine leak` | vazamento de goroutine | goroutine bloqueada que nunca mais vai acordar | PRJ-04 §3.3 |
| `contention` | contenção | disputa por um lock | PRJ-04 §3.3 |
| `GC pressure` | pressão do GC | CPU gasta pelo coletor de lixo por excesso de alocação | PRJ-04 §3.1 |
| `adapter` | adaptador | função que monta o handler num framework | PRJ-06 |
