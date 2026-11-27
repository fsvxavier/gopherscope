# ADR-0023 — O driver de banco simulado dos exemplos vem do wrapper `pkg/sqltest`, não do próprio exemplo

- **Status:** ✅ Aceito (owner, 2026-11-27)
- **Data:** 2026-11-27
- **Decisores:** Owner (Fabricio) · Tech Lead (agente de análise)
- **Origem:** conflito achado na BE-F1-014 e na BE-F1-018 (PR #29 e PR #43) entre ADR-0021 item 5 e ADR-0017 item 11; o owner aceitou em 2026-11-27 escrever um ADR que substitui o item 5
- **Referências:** ADR-0017 · ADR-0020 · ADR-0021 · ADR-0022 · RFC de exemplos de uso (RFC-0016) · RFC-0007 · PRJ-05 §3

## Contexto

ADR-0021 item 5 manda os exemplos de I/O simularem o banco com um driver de `database/sql` em memória escrito no próprio exemplo, e diz que a regra 6 de PRJ-05 §3 (ADR-0017 item 11) não vale em `examples/`.

Na prática o driver já existe, testado e com cobertura de 100%, no wrapper `pkg/sqltest` (BE-F1-014, RFC-0007 §10.1). As cobaias de `internal/testprog` o usam porque o teste de arquitetura (regra r6) proíbe `database/sql` fora de `pkg/`. Copiar o driver em cada exemplo de I/O duplicaria cerca de 150 linhas por exemplo, com duas versões do mesmo código para manter. A BE-F1-018 usou `pkg/sqltest` e registrou a divergência em RFC-0016 §10.1.

## Decisão

1. **Driver do wrapper.** Exemplo que precisa de banco simulado usa `github.com/fsvxavier/gopherscope/pkg/sqltest` (`sqltest.Open` e o alias `sqltest.DB`). Não escreve driver próprio nem importa driver, cliente ou SDK de terceiro.
2. **Isenção da autoexclusão.** Os quadros de `pkg/sqltest` ficam fora da autoexclusão do RFC-0003 §5 R7, como os de `internal/testprog` (`analysis.SelfExempt`), para que o custo do banco simulado apareça no relatório do exemplo.
3. **O resto do item 5 vale.** Serviço externo continua simulado com `net/http/httptest`. As regras de dependência proibida (ADR-0018) continuam valendo em `examples/`.
4. **Substitui ADR-0021 item 5, só na parte do driver.** Os demais itens de ADR-0021 não mudam.

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Driver escrito em cada exemplo (ADR-0021 item 5 literal) | Duplica o driver em cada exemplo de I/O; duas versões do mesmo código divergem com o tempo |
| Isentar `examples/` e `internal/testprog` da regra r6 | Enfraquece a regra do wrapper por conveniência, sem ganho sobre reusar o wrapper |
| Driver de terceiro (por exemplo SQLite) | Dependência externa nos exemplos e binário mais pesado, contra ADR-0021 item 5 |

## Consequências

- **Positivas:** um só driver simulado, testado num lugar; exemplos menores; a regra do wrapper (ADR-0017 item 11) passa a valer sem exceção.
- **Negativas / custos:** os exemplos de I/O dependem de um pacote do módulo raiz que não é API do produto; mudança em `pkg/sqltest` pode quebrar exemplo (o `make examples` pega).
- **Impacto em outros documentos:** ADR-0021 ganha nota de revisão apontando para cá; RFC-0016 §10.1 registra a revisão de I5; o README de `examples/problem-io-*` cita `pkg/sqltest`.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta — trocar o import nos exemplos de I/O e escrever o driver no exemplo.
- **Gatilhos:** (a) `pkg/sqltest` passar a ter dependência de terceiro; (b) um exemplo precisar de comportamento de banco que o driver simulado não oferece.
