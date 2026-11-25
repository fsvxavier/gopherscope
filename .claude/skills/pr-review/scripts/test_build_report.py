#!/usr/bin/env python3
"""
Testes do build_report.py. Roda sem pytest: `python3 test_build_report.py`.
"""
import json
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
from build_report import build_reports, main  # noqa: E402

HERE = Path(__file__).parent
ASSETS = HERE.parent / "assets"


def _load():
    data = json.loads((HERE / "example_findings.json").read_text(encoding="utf-8"))
    html_tpl = (ASSETS / "report-template.html").read_text(encoding="utf-8")
    md_tpl = (ASSETS / "report-template.md").read_text(encoding="utf-8")
    return data, html_tpl, md_tpl


def test_no_leftover_placeholders():
    data, html_tpl, md_tpl = _load()
    html, md = build_reports(data, html_tpl, md_tpl, "high", "2026-07-02")
    assert "{{" not in html, "HTML tem placeholder não substituído"
    assert "{{" not in md, "MD tem placeholder não substituído"


def test_md_has_findings_and_fence():
    data, html_tpl, md_tpl = _load()
    _, md = build_reports(data, html_tpl, md_tpl, "high", "2026-07-02")
    assert "[C1] Corpo JSON malformado" in md
    assert "🔴 Crítico" in md and "🔵 Baixo" in md
    assert "```" in md, "code fence do exemplo de correção ausente"
    assert "## ❌ Descartados" in md and "CRL assinada" in md


def test_branches_rendered():
    data, html_tpl, md_tpl = _load()
    html, md = build_reports(data, html_tpl, md_tpl, "high", "2026-07-02")
    # head (branch requisitada) → base (destino) em ambos os formatos
    assert "feature/redis-resilience" in md and "master" in md, "branches ausentes no MD"
    assert "feature/redis-resilience" in html and "master" in html, "branches ausentes no HTML"


def test_head_defaults_when_absent():
    data, html_tpl, md_tpl = _load()
    data["pr"].pop("head", None)
    _, md = build_reports(data, html_tpl, md_tpl, "high", "2026-07-02")
    assert "não informado" in md, "head ausente deveria degradar para 'não informado'"


def test_html_injects_json():
    data, html_tpl, md_tpl = _load()
    html, _ = build_reports(data, html_tpl, md_tpl, "high", "2026-07-02")
    assert '"id": "C1"' in html or '"id":"C1"' in html
    assert "const ITEMS =" in html and "const DISCARDED =" in html
    assert "</script>" not in html.split("const ITEMS =")[1].split(";")[0], \
        "JSON injetado não deve conter fechamento de </script>"


def test_counts():
    data, html_tpl, md_tpl = _load()
    _, md = build_reports(data, html_tpl, md_tpl, "high", "2026-07-02")
    # 1 crítico, 0 alto, 1 médio, 1 baixo, 1 descartado, total 3
    assert "| 🔴 Crítico" in md and "P0 — corrigir antes do merge" in md
    assert "| 🟠 Alto" in md and "P1 — antes do próximo release" in md
    assert "Total de achados confirmados: **3**" in md


def test_invalid_severity_raises():
    data, html_tpl, md_tpl = _load()
    data["items"][0]["severidade"] = "Urgente"
    try:
        build_reports(data, html_tpl, md_tpl, "high", "2026-07-02")
    except ValueError:
        return
    raise AssertionError("severidade inválida deveria levantar ValueError")


def test_missing_required_raises():
    data, html_tpl, md_tpl = _load()
    del data["items"][0]["titulo"]
    try:
        build_reports(data, html_tpl, md_tpl, "high", "2026-07-02")
    except ValueError:
        return
    raise AssertionError("item sem título deveria levantar ValueError")


def test_output_path_structure():
    with tempfile.TemporaryDirectory() as tmp:
        main([
            "--findings", str(HERE / "example_findings.json"),
            "--template-html", str(ASSETS / "report-template.html"),
            "--template-md", str(ASSETS / "report-template.md"),
            "--out-dir", tmp,
            "--agent", "Copilot",
            "--model", "GPT-5.3-Codex",
            "--effort", "high",
            "--now", "2026-07-02T14:30:05",
        ])
        base = Path(tmp) / "docknito" / "253" / "2026-07-02_14-30-05"   # <repo>/<N>/<timestamp>/
        assert base.is_dir(), "pasta <repo>/<N>/<timestamp> não criada"
        md = base / "report.md"
        html = base / "report.html"
        js = base / "findings.json"
        assert md.exists(), f"MD esperado ausente: {md}"
        assert html.exists(), f"HTML esperado ausente: {html}"
        assert js.exists(), f"JSON de findings esperado ausente: {js}"
        assert "2026-07-02 14:30:05" in md.read_text(encoding="utf-8"), "header sem timestamp legível"
        assert "Agente:" in md.read_text(encoding="utf-8"), "metadata de agente não renderizada no MD"
        assert "Copilot" in md.read_text(encoding="utf-8"), "agente não renderizado no MD"
        assert "GPT-5.3-Codex" in md.read_text(encoding="utf-8"), "modelo não renderizado no MD"
        assert json.loads(js.read_text(encoding="utf-8"))["pr"]["numero"] == 253, "JSON persistido inválido"


def test_execution_metadata_from_findings_when_no_args():
    data, html_tpl, md_tpl = _load()
    data["execution"] = {"agent": "Claude Code", "model": "Claude Sonnet"}
    html, md = build_reports(data, html_tpl, md_tpl, "high", "2026-07-02")
    assert "Claude Code" in md and "Claude Sonnet" in md
    assert "Claude Code" in html and "Claude Sonnet" in html


if __name__ == "__main__":
    tests = [v for k, v in sorted(globals().items()) if k.startswith("test_")]
    for t in tests:
        t()
        print(f"PASS {t.__name__}")
    print(f"\n{len(tests)} testes OK")
