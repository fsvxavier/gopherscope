# ADR-0009 — Relatório em HTML autocontido, renderizado no servidor, sem recurso externo

- **Status:** ✅ Aceito (owner, 2026-11-25)
- **Data:** 2026-11-22
- **Decisores:** Owner (Fabricio), a confirmar · construtor do acervo
- **Origem:** nenhuma versão anterior (pedido do owner na thread do projeto, 2026-11-22)
- **Nota de revisão (2026-11-27, ADR-0025):** o item 6 passa a ter três idiomas (`pt-BR`, `en-US`, `es-ES`), por ADR-0025. O resto não muda.
- **Referências:** ADR-0002, ADR-0010, ADR-0011 · RFC do relatório HTML (RFC-0010) · RFC do handler HTTP (RFC-0009) · PRJ-02, PRJ-07
- **Nota de revisão (2026-11-23, formato):** reescrito no padrão dos ADRs de exemplo enviados pelo owner (decisão numerada, estrutura de pastas quando cabe, consequências neutras). A decisão não muda.

## Contexto

O relatório abre em ambiente de produção, muitas vezes sem saída para a internet, e contém detalhe interno do serviço: nomes de função, caminhos de arquivo, contagens. Página que carrega script, fonte ou estilo de CDN falha nesse ambiente e vaza metadado da visita.

O owner pede uma página HTML com possibilidade de exportação. A página é também o que a pessoa salva e envia a um colega, então precisa ser um arquivo só.

## Decisão

1. **Renderizada no servidor.** A página é gerada com `html/template`, com modelos embutidos por `embed` (RFC-0010 §5 R1). `html.Render(w, report, opts)` recebe o `Report`, nunca dados do runtime.
2. **Tudo dentro da resposta.** CSS, script e imagem vão dentro do HTML. Nenhuma URL externa. O cabeçalho `Content-Security-Policy` só permite recursos da própria resposta (RFC-0009 §5 R6), e um teste falha se a página contiver URL de outro servidor.
3. **Legível sem script.** Tudo é visível por padrão; script só recolhe, filtra e ordena (RFC-0010 §5 R2). Enquanto a sessão roda, a página se atualiza com `<meta http-equiv="refresh">` quando não há script (RFC-0009 §5 R4).
4. **Flame graph em SVG gerado no servidor,** a partir do `ProfileView`, com quadros do usuário em destaque (RFC-0010 §5 R4).
5. **Abre pelo resumo.** Contagem por severidade e os problemas mais graves primeiro; depois cada problema com função, arquivo, linha, pilha resumida, evidência, confiança e sugestão; por fim as tabelas de topo por perfil (PRJ-03/FR-041 a FR-043).
6. **Acessível e em dois idiomas.** Severidade nunca só por cor; contraste mínimo AA; textos em `pt-BR` e `en-US` por catálogo (RFC-0010 §5 R3 e R6).
7. **Pronta para imprimir.** Folha `@media print` como alternativa de PDF sem dependência (RFC-0010 §5 R7).
8. **Sem framework de frontend.** Fica proibido framework com etapa de build (React, Vue e similares) e gerenciador de pacotes de frontend no repositório.
9. **Tamanho limitado.** A página não passa de `max_html_bytes`; acima disso os flame graphs são reduzidos e a página avisa (RFC-0010 §5 R9).

## Estrutura de pastas

O renderizador e seus arquivos embutidos (§1, §2):

```
gopherscope/
└── render/
    └── html/
        ├── render.go              # Render(w io.Writer, r *report.Report, opts Options) error
        ├── top.go  index.go       # tabelas de topo e resumo (§5)
        ├── flame.go               # flame graph em SVG (§4)
        ├── templates/*.tmpl       # embutidos com embed (§1)
        ├── assets/                # CSS (com @media print, §7) e script de recolher, filtrar e ordenar (§3)
        └── i18n/{pt-BR,en-US}.json   # catálogos de texto (§6)
```

## Alternativas consideradas

| Alternativa | Por que não |
|---|---|
| SPA em React ou similar | Etapa de build, peso e superfície de ataque desproporcionais a um relatório; quebra a regra de arquivo único. |
| Bibliotecas de gráfico por CDN | Falha sem internet e vaza a visita. |
| Reusar a interface web do `go tool pprof` | É um visualizador; não tem lugar para diagnóstico, severidade e sugestão (CMP-01). |
| Só JSON, e o usuário monta a página | O owner pediu a página; o JSON continua disponível para quem quiser outra interface. |

## Consequências

- **Positivas:** um único arquivo que pode ser salvo e enviado; funciona isolado; nada a construir no frontend; a mesma estrutura alimenta DOCX e PDF (ADR-0010).
- **Negativas / custos:** interatividade limitada; flame graph próprio em SVG é trabalho de implementação; página grande em serviço com muitos problemas, daí o limite de tamanho.
- **Neutras:** quem quer exploração interativa abre o perfil bruto no `go tool pprof`, que o relatório sempre oferece (PRJ-03/FR-008).
- **Impacto em outros documentos:** RFC-0010 inteiro; RFC-0009 §5 R4 e R6; PRJ-07 §4; tarefas de página na F2 e de flame graph na F3 do Plano.

## Reversibilidade e gatilhos de revisão

- **Reversibilidade:** alta — o `Report` em JSON permite outra interface sem tocar o pipeline.
- **Gatilhos:** (a) pedido recorrente de exploração interativa que SVG estático não atende; (b) relatório típico passar do limite de tamanho com frequência.
