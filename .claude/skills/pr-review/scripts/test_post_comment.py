#!/usr/bin/env python3
"""Testes do post_comment.py (só a lógica de split; não chama gh). Roda sem pytest."""
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
from post_comment import chunk_text, build_comments  # noqa: E402


def test_chunk_preserves_content():
    text = "".join(f"linha {i}\n" for i in range(500))
    chunks = chunk_text(text, 200)
    assert "".join(chunks) == text, "conteúdo alterado ao dividir"
    assert all(len(c) <= 200 for c in chunks), "chunk acima do limite"
    assert len(chunks) > 1, "deveria dividir"


def test_chunk_hard_splits_long_line():
    text = "x" * 1000  # uma única linha maior que o limite
    chunks = chunk_text(text, 100)
    assert "".join(chunks) == text
    assert all(len(c) <= 100 for c in chunks)


def test_small_report_single_comment_no_header():
    text = "# Report pequeno\n\nok"
    comments = build_comments(text, 65000, "Code Review PR #1")
    assert comments == [text], "report pequeno deve virar 1 comentário sem cabeçalho"


def test_large_report_gets_parts_within_limit():
    text = "".join(f"linha {i} " * 5 + "\n" for i in range(2000))
    limit = 500
    comments = build_comments(text, limit, "Code Review PR #253")
    assert len(comments) > 1, "report grande deveria virar várias partes"
    assert all(len(c) <= limit for c in comments), "parte acima do limite do GitHub"
    assert "parte 1/" in comments[0] and "🧩" in comments[0], "cabeçalho de parte ausente"
    # o conteúdo (sem cabeçalho) deve reconstituir o texto original
    bodies = ["\n".join(c.split("\n\n", 1)[1:]) for c in comments]
    assert "".join(bodies) == text, "conteúdo perdido/alterado na divisão"


if __name__ == "__main__":
    tests = [v for k, v in sorted(globals().items()) if k.startswith("test_")]
    for t in tests:
        t()
        print(f"PASS {t.__name__}")
    print(f"\n{len(tests)} testes OK")
