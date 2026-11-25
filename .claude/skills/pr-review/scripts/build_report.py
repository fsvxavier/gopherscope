#!/usr/bin/env python3
"""
Gera os relatórios de code review (Markdown + HTML) a partir de um JSON de achados.

Fonte única: o mesmo JSON alimenta o MD e o HTML, garantindo que o "sheet
padronizado" seja idêntico entre os dois formatos.

Uso:
    python build_report.py \
        --findings findings.json \
        --template-html assets/report-template.html \
        --template-md   assets/report-template.md \
        --out-dir docs/pr-review \
        --effort high [--date 2026-07-02]

Formato do findings.json:
{
  "pr": {"numero": 253, "titulo": "...", "url": "...", "base": "master", "head": "feature/x"},
  "items": [
    {"id","titulo","severidade","prioridade","estado","origem","area",
     "descricao","impacto","como_reproduzir","exemplo_correcao",
     "testes_regressao","validacao"}, ...
  ],
  "discarded": [ {"id","titulo","area","motivo"}, ... ]
}
"""
import argparse
import json
import re
import sys
from datetime import datetime
from pathlib import Path

TZ_NAME = "America/Sao_Paulo"

SEVERITIES = ["Crítico", "Alto", "Médio", "Baixo"]
SEV_EMOJI = {"Crítico": "🔴", "Alto": "🟠", "Médio": "🟡", "Baixo": "🔵"}
REQUIRED_ITEM_KEYS = ("id", "titulo", "severidade")
ITEM_FIELDS = (
    "id", "titulo", "severidade", "prioridade", "estado", "origem", "area",
    "descricao", "impacto", "como_reproduzir", "exemplo_correcao",
    "testes_regressao", "validacao",
)


def _fence(text: str) -> str:
    """Cerca de code fence maior que qualquer sequência de crases no conteúdo."""
    longest = 0
    run = 0
    for ch in text or "":
        if ch == "`":
            run += 1
            longest = max(longest, run)
        else:
            run = 0
    return "`" * max(3, longest + 1)


def _md_field(label: str, value: str) -> str:
    return f"**{label}**\n\n{(value or '_—_').strip()}\n\n"


def _md_item(it: dict) -> str:
    sev = it["severidade"]
    emoji = SEV_EMOJI.get(sev, "")
    prio = it.get("prioridade", "—")
    head = f"### [{it['id']}] {it['titulo']}  ·  {emoji} {sev} · {prio}\n\n"
    meta = (
        f"- **Estado:** {it.get('estado', 'Confirmado')}\n"
        f"- **Origem:** {it.get('origem', '—')}\n"
        f"- **Área:** `{it.get('area', '—')}`\n\n"
    )
    body = ""
    body += _md_field("📋 Descrição", it.get("descricao"))
    body += _md_field("💥 Impacto", it.get("impacto"))
    body += _md_field("🔁 Como reproduzir", it.get("como_reproduzir"))
    code = (it.get("exemplo_correcao") or "").strip()
    if code:
        f = _fence(code)
        body += f"**✅ Exemplo de correção**\n\n{f}\n{code}\n{f}\n\n"
    else:
        body += "**✅ Exemplo de correção**\n\n_—_\n\n"
    body += _md_field("🧪 Testes de regressão", it.get("testes_regressao"))
    body += _md_field("🔎 Validação", it.get("validacao"))
    return head + meta + body + "---\n\n"


def _md_corpo(items: list) -> str:
    out = []
    for sev in SEVERITIES:
        group = [i for i in items if i["severidade"] == sev]
        if not group:
            continue
        out.append(f"## {SEV_EMOJI[sev]} {sev} ({len(group)})\n\n")
        out.extend(_md_item(i) for i in group)
    return "".join(out).rstrip() + "\n"


def _md_apendice(discarded: list) -> str:
    if not discarded:
        return ""
    out = ["\n## ❌ Descartados (falsos-positivos)\n\n"]
    for d in discarded:
        out.append(
            f"### [{d.get('id', '?')}] {d.get('titulo', '')}\n\n"
            f"- **Área:** `{d.get('area', '—')}`\n\n"
            f"**Motivo:** {(d.get('motivo') or '—').strip()}\n\n---\n\n"
        )
    return "".join(out).rstrip() + "\n"


def _validate(data: dict) -> None:
    if "pr" not in data:
        raise ValueError("findings.json: chave 'pr' ausente.")
    for key in ("numero", "titulo", "url", "base"):
        if key not in data["pr"]:
            raise ValueError(f"findings.json: pr.{key} ausente.")
    for idx, it in enumerate(data.get("items", [])):
        for key in REQUIRED_ITEM_KEYS:
            if not it.get(key):
                raise ValueError(f"findings.json: items[{idx}].{key} ausente/vazio.")
        if it["severidade"] not in SEVERITIES:
            raise ValueError(
                f"findings.json: items[{idx}].severidade='{it['severidade']}' "
                f"inválida. Use uma de {SEVERITIES}."
            )


def _repo_from_url(url: str) -> str:
    """Extrai o nome do repositório da URL de PR do GitHub.

    Ex.: https://github.com/SeekST/sk-core-api/pull/253 -> 'sk-core-api'.
    Levanta se a URL não casar com o padrão (nunca inferir um repo).
    """
    m = re.match(r"https?://github\.com/[^/]+/([^/]+)/pull/\d+", url or "")
    if not m:
        raise ValueError(
            f"findings.json: pr.url={url!r} não casa com "
            "https://github.com/<owner>/<repo>/pull/<N>; não dá para extrair o repo."
        )
    return m.group(1)


def _resolve_now(iso: str = None) -> datetime:
    """Datetime para timestamp: override ISO (testes) ou agora em America/Sao_Paulo."""
    if iso:
        return datetime.fromisoformat(iso)
    try:
        from zoneinfo import ZoneInfo
        return datetime.now(ZoneInfo(TZ_NAME))
    except Exception:
        return datetime.now()


def build_reports(
    data: dict,
    html_tpl: str,
    md_tpl: str,
    effort: str,
    gen_date: str,
    agent: str = None,
    model: str = None,
):
    """Retorna (html, md). Levanta se sobrar algum placeholder não substituído."""
    _validate(data)
    pr = data["pr"]
    items = data.get("items", [])
    discarded = data.get("discarded", [])

    counts = {sev: sum(1 for i in items if i["severidade"] == sev) for sev in SEVERITIES}
    execution = data.get("execution") or {}
    agent_name = (agent or execution.get("agent") or "não informado").strip()
    model_name = (model or execution.get("model") or "não informado").strip()
    scalars = {
        "PR_NUMERO": str(pr["numero"]),
        "PR_TITULO": pr["titulo"],
        "PR_URL": pr["url"],
        "PR_BASE": pr["base"],
        "PR_HEAD": (pr.get("head") or "não informado").strip(),
        "EFFORT": effort,
        "AGENT": agent_name,
        "MODEL": model_name,
        "DATA": gen_date,
        "COUNT_CRITICO": str(counts["Crítico"]),
        "COUNT_ALTO": str(counts["Alto"]),
        "COUNT_MEDIO": str(counts["Médio"]),
        "COUNT_BAIXO": str(counts["Baixo"]),
        "COUNT_DESCARTADOS": str(len(discarded)),
        "COUNT_TOTAL": str(len(items)),
    }

    # ---- HTML (data-driven): injeta JSON; protege contra fechamento de <script> ----
    def js(obj):
        return json.dumps(obj, ensure_ascii=False).replace("</", "<\\/")

    html = html_tpl
    for k, v in scalars.items():
        html = html.replace("{{" + k + "}}", v)
    html = html.replace("{{PR_JSON}}", js(pr))
    html = html.replace("{{ITEMS_JSON}}", js(items))
    html = html.replace("{{DISCARDED_JSON}}", js(discarded))

    # ---- Markdown (renderizado pelo script) ----
    md = md_tpl
    for k, v in scalars.items():
        md = md.replace("{{" + k + "}}", v)
    md = md.replace("{{CORPO}}", _md_corpo(items))
    md = md.replace("{{APENDICE}}", _md_apendice(discarded))

    for name, out in (("HTML", html), ("Markdown", md)):
        if "{{" in out:
            leftover = out[out.index("{{"): out.index("{{") + 40]
            raise ValueError(f"{name}: placeholder não substituído perto de: {leftover!r}")
    return html, md


def main(argv=None):
    ap = argparse.ArgumentParser(description="Gera relatórios MD+HTML de code review.")
    ap.add_argument("--findings", required=True)
    ap.add_argument("--template-html", required=True)
    ap.add_argument("--template-md", required=True)
    ap.add_argument("--out-dir", required=True)
    ap.add_argument("--effort", default="high")
    ap.add_argument("--agent", default=None,
                    help="agente que executou a skill (ex.: Copilot, Claude Code)")
    ap.add_argument("--model", default=None,
                    help="modelo usado na execução (ex.: GPT-5.3-Codex)")
    ap.add_argument("--now", default=None,
                    help="datetime ISO p/ o timestamp (default: agora em America/Sao_Paulo)")
    args = ap.parse_args(argv)

    dt = _resolve_now(args.now)
    fname_ts = dt.strftime("%Y-%m-%d_%H-%M-%S")   # nome do arquivo
    header = dt.strftime("%Y-%m-%d %H:%M:%S")      # exibição no relatório

    data = json.loads(Path(args.findings).read_text(encoding="utf-8"))
    html_tpl = Path(args.template_html).read_text(encoding="utf-8")
    md_tpl = Path(args.template_md).read_text(encoding="utf-8")

    html, md = build_reports(
        data,
        html_tpl,
        md_tpl,
        args.effort,
        header,
        agent=args.agent,
        model=args.model,
    )

    num = data["pr"]["numero"]
    repo = _repo_from_url(data["pr"]["url"])
    out_dir = Path(args.out_dir) / repo / str(num) / fname_ts   # docs/pr-review/<repo>/<N>/<timestamp>/
    out_dir.mkdir(parents=True, exist_ok=True)
    md_path = out_dir / "report.md"
    html_path = out_dir / "report.html"
    json_path = out_dir / "findings.json"                # findings persistidos junto
    md_path.write_text(md, encoding="utf-8")
    html_path.write_text(html, encoding="utf-8")
    json_path.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"OK: {md_path}\nOK: {html_path}\nOK: {json_path}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
