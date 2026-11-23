# DER-01 — Convenções do modelo de dados

**Projeto GopherScope** · v0.1 (proposta) · 2026-11-22

O GopherScope não tem banco de dados (PRJ-05 §6). O "modelo de dados" é o **`Report`**: a estrutura que sai da análise e alimenta a página, o JSON e os exportadores. Este documento fixa as convenções; as entidades estão em DER-02.

## 1. Convenções

1. **Nomes em inglês**, `snake_case` no JSON e no CSV, `PascalCase` em Go.
2. **Códigos estáveis.** `code` de problema, `kind` de perfil, `severity`, `confidence` e `state` usam os valores de PRJ-04 e nunca são traduzidos.
3. **Unidade explícita.** Todo número traz a unidade num campo irmão (`value` + `unit`). Unidades: `nanoseconds`, `bytes`, `count`, `ratio`.
4. **Tempo.** Instantes em RFC 3339 com fuso UTC; durações em nanossegundos inteiros no JSON e em texto legível só na página.
5. **Sem ponto flutuante para contagem e bytes.** Inteiros de 64 bits. Frações (`ratio`) são `float64` com no máximo quatro casas na saída.
6. **Identificador de sessão** aleatório de 128 bits, em hexadecimal (RFC-0009 §3).
7. **Versão de esquema.** `schema_version` inteiro na raiz do `Report`; campo novo opcional não muda a versão; remoção ou mudança de significado muda (RFC-0011 §5 R1).
8. **Determinismo.** Listas saem em ordem definida (RFC-0003 §5 R9, R10); o mesmo `Report` gera o mesmo JSON byte a byte.
9. **Nada sensível.** Sem linha de comando, sem variável de ambiente, sem argumento de função (PRJ-07 §3).
