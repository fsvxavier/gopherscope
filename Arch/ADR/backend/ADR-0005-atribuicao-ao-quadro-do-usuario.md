# ADR-0005 — Todo problema é atribuído ao primeiro quadro de pilha do código do usuário

- **Status:** 🟡 Proposto (aguarda aceite do owner)
- **Data:** 2026-11-22
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** nenhuma versão anterior (pedido do owner na thread do projeto, 2026-11-22)
- **Referências:** ADR-0003, ADR-0004 · RFC de análise e atribuição (RFC-0003) · DER do relatório (DER-02) · PRJ-02, PRJ-04, PRJ-07, PRJ-11
- **Nota de revisão (2026-11-23, formato):** reescrito no padrão dos ADRs de exemplo enviados pelo owner (decisão numerada, estrutura de pastas quando cabe, consequências neutras). A decisão não muda.

## Contexto

A amostra de um perfil quase sempre cai numa função do runtime ou da biblioteca padrão (`runtime.mallocgc`, `encoding/json.Marshal`, `runtime.chanrecv`). Mostrar essa função não diz à pessoa onde mexer. O owner pede "a função e/ou linha que está o problema", e a linha útil é a do código que a pessoa pode editar.

Os perfis `block` e `mutex` apontam lugares diferentes: `block` aponta o ponto que bloqueou e `mutex` aponta o `Unlock` que liberou quem esperava (PRJ-12 §2 V5). Um `Location` do pprof pode ter várias `Line` quando há inlining.

## Decisão

1. **Quadro do usuário.** O local de um problema é, percorrendo a pilha da folha para a raiz, o primeiro quadro cuja função tem origem `user` (RFC-0003 §5 R3).
2. **Origem por caminho de importação.** Cada função é classificada pelo caminho de importação extraído do nome: `runtime`, biblioteca padrão, dependência ou `user`. É `user` o que pertence ao módulo principal do binário ou a um prefixo dado em `WithUserPackages` (RFC-0003 §5 R2). O módulo principal vem de `runtime/debug.ReadBuildInfo`; no CLI, de `--user-pkg` (RFC-0013 §1).
3. **Sem quadro do usuário, o mais próximo.** Quando a pilha não tem quadro `user`, o problema aponta o primeiro quadro que não é do runtime e marca `attribution: nearest` (DER-02 §3). O relatório mostra essa marca.
4. **Linha da `Line`, não do início da função.** Com inlining, cada `Line` de um `Location` vira um quadro, e a linha reportada é a da `Line` (RFC-0003 §5 R4).
5. **A folha continua visível.** Todo problema mostra também a função folha e a pilha resumida, da folha ao quadro do usuário, com no máximo 12 quadros (DER-02 §3), para a pessoa entender por que aquele local foi apontado.
6. **Caminho de arquivo relativo ao módulo.** O caminho absoluto da máquina de build é cortado até o caminho do módulo (RFC-0003 §5 R5; PRJ-07 §3).
7. **O próprio GopherScope não é usuário.** Amostras do GopherScope saem da análise por prefixo de pacote e pelo rótulo de pprof `gopherscope=1` (RFC-0003 §5 R7).
8. **`mutex` é explicado.** No problema de contenção de mutex, a evidência diz que a linha é a do `Unlock` (DER-02 §3, campo `note`), e o guia do problema ensina a achar quem espera.

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| Mostrar a função folha | Aponta para o runtime ou para a biblioteca padrão; não é acionável. |
| Mostrar a pilha inteira e deixar a pessoa achar | É o que o `go tool pprof` já faz (CMP-01). |
| Atribuir à raiz (o handler HTTP) | Amplo demais; o defeito está perto da folha. |
| Atribuir ao quadro com maior valor acumulado | Tende ao `main` ou ao laço do servidor; não distingue o ponto que causa do ponto que só passa adiante. |

## Consequências

- **Positivas:** o relatório aponta a linha que a pessoa pode editar; o mesmo critério serve a todos os perfis; a marca `nearest` deixa claro quando a atribuição é mais fraca.
- **Negativas / custos:** depende de símbolos e de informação de build; binário sem símbolos ou monorepo com vários módulos exige configuração de prefixos (PRJ-11/R-DET-04); código gerado e bibliotecas internas da empresa precisam entrar em `WithUserPackages` para aparecerem.
- **Neutras:** o perfil bruto continua disponível; quem discordar da atribuição abre o mesmo perfil no `go tool pprof`.
- **Impacto em outros documentos:** RFC-0003 §5 R2 a R7; DER-02 §3 e §4; PRJ-07 §3; tarefa de atribuição da F0 do Plano.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta — a regra é local ao pacote `analysis`.
- **Gatilhos:** (a) relatos de linha errada em mais de um projeto; (b) mudança no formato de nome de função do Go que quebre a extração do caminho de importação.
