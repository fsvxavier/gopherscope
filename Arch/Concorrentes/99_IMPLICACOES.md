# 99 — Implicações para o GopherScope

**Projeto GopherScope** · v0.1 · 2026-11-22 · Apoio (sem ID próprio). Síntese do que os dossiês e a matriz mudam no desenho.

## 1 Posicionamento

O espaço livre é o do **diagnóstico embutido**: entre o visualizador que não conclui nada (CMP-01) e a plataforma que exige infraestrutura ou contrato (CMP-02, CMP-05, CMP-06). A frase de PRJ-01 §2 ocupa esse espaço.

## 2 O que adotar

| Técnica | De onde | Onde entra |
|---|---|---|
| Agrupar goroutines bloqueadas por local e aplicar limiar | CMP-03 | RFC-0006 §5 R2 |
| Filtrar espera com temporizador para reduzir falso positivo | CMP-03 | RFC-0006 §5 R2 |
| Comparar dois retratos de heap para achar crescimento | CMP-04; prática do `-base` citada pelo owner | RFC-0005 §5 R1 |
| Flame graph como visão padrão do perfil | CMP-01 | RFC-0010 §5 R4 |
| Disparar a coleta por limiar | CMP-07 | RFC-0012 §5 R8 |
| Oferecer o perfil bruto para a ferramenta oficial | CMP-01 | PRJ-03/FR-008 |

## 3 O que evitar

| Armadilha | Vista em | Como o desenho evita |
|---|---|---|
| Depender de binário externo (toolchain, Graphviz) | CMP-04 | ADR-0003, ADR-0010 |
| Cobrir só parte dos perfis | CMP-04, CMP-06 | PRJ-04 §1 cobre todos |
| Prometer certeza que a heurística não tem | CMP-03 (o artigo admite) | confiança explícita em todo problema (PRJ-04 §2) |
| Virar plataforma de armazenamento | CMP-02, CMP-06 | não-objetivo (PRJ-01 §5) |

## 4 Riscos competitivos

Registrados em PRJ-11. O principal é o runtime do Go absorver detecções: o perfil `goroutineleak` do Go 1.27 já fez isso com vazamento de goroutine. A resposta é usar o que o runtime dá como fonte de alta confiança (ADR-0008) e manter o valor na interpretação, na atribuição ao código do usuário e no relatório.

## 5 Lacunas desta rodada

- Pyroscope e Parca foram lidos por comparativo de terceiro; falta ler a documentação oficial para confirmar se têm diagnóstico automático.
- mosn/holmes não foi lido.
- Não foram pesquisadas extensões de IDE nem serviços de análise de perfil por IA além do CMP-04.
