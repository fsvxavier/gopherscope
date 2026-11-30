# RFC-NNNN — <subsistema: desenho implementável>

<!-- Arquivo: Arch/RFC/RFC-NNNN-<slug>.md. Registre o ID em Arch/_meta/ids.tsv.
     O ADR registra a decisão; o RFC registra o desenho implementável. Tarefas do
     Plano apontam para seções deste documento (ex.: "RFC-NNNN §4"), então mantenha a
     numeração das seções estável. Remova estes comentários no RFC final. -->

- **Status:** rascunho | aceito | revisado por RFC-NNNN
- **Data:** AAAA-MM-DD
- **Decisões que implementa:** <ADR-NNNN, …>
- **Origem:** <de onde veio o desenho>
- **Referências:** <PRJ-NN, DER-NN, outros RFC; só IDs existentes>

## 1. Problema

<O que este subsistema resolve e para quem. Limites, volumes, SLO esperado.>

## 2. Escopo e fora de escopo

- **Escopo:** <o que este RFC cobre>
- **Fora de escopo:** <o que fica em outro RFC, com o ID>

## 3. Modelo

<Entidades, relacionamentos e invariantes. Aponte para o DER (`DER-NN §…`) em vez de
repetir colunas. >

## 4. Contratos

### 4.1 Ports (assinaturas Go)

```go
// Só assinatura: interfaces, tipos de entrada/saída, erros sentinela.
```

### 4.2 Rotas HTTP

| Método | Rota | Permissão | Payload | Respostas / erros |
|---|---|---|---|---|


### 4.3 Eventos

| Evento | Quando | Payload | Consumidores |
|---|---|---|---|

## 5. Algoritmos e regras

<Passo a passo determinístico, tolerâncias, arredondamento, ordem de avaliação.
Regras de negócio numeradas (R1, R2, …) para citação em tarefa e teste.>

## 6. Estados e erros

<Máquina de estados (ou ponteiro para `Arch/Diagramas/estados/…`), transições permitidas,
erros tipados com código, mensagem e ação esperada do cliente.>

## 7. Segurança

<Autorização, dados sensíveis, criptografia, auditoria, limites de taxa.>

## 8. Observabilidade

<Métricas, logs estruturados, traces (spans e atributos), alertas e SLIs.>

## 9. Plano de teste

<Casos obrigatórios (unit, integração, E2E), fixtures/samples usados, cobertura
mínima. Cada caso referenciável por número (T1, T2, …).>

## 10. Abertos

<Questões em aberto, com dono e prazo, ou "nenhuma".>
