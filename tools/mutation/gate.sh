#!/usr/bin/env bash
# gate.sh <json> <piso> lê o JSON de mutation testing (ADR-0019 item 4) e calcula a eficácia por pacote
# com a mesma conta do gremlins, KILLED/(KILLED+LIVED). Sai com 1 quando algum pacote de detector/**
# fica abaixo do piso (fração, por exemplo 0.80). Pacotes fora de detector/** (analysis/**) são só
# informativos e nunca bloqueiam. TIMED OUT e NOT COVERED ficam fora da conta, como no gremlins; são
# mostrados na tabela para não esconder código sem teste. Pacote de detector/** sem nenhum KILLED/LIVED e com
# mutante NOT COVERED ou TIMED OUT reprova; pacote sem mutante algum (detector/rt) não bloqueia.
set -euo pipefail

if [ "$#" -ne 2 ]; then
	echo "uso: tools/mutation/gate.sh <json> <piso>   (piso em fração, ex.: 0.80)"
	exit 2
fi

exec python3 - "$1" "$2" <<'PY'
import json
import os
import sys
from collections import defaultdict
from fractions import Fraction

caminho, piso_txt = sys.argv[1], sys.argv[2]
try:
    piso = Fraction(piso_txt)
except ValueError:
    print(f"piso inválido: {piso_txt}")
    sys.exit(2)
try:
    with open(caminho, encoding="utf-8") as arq:
        dados = json.load(arq)
except (OSError, ValueError) as erro:
    print(f"JSON não lido: {caminho}: {erro}")
    sys.exit(2)

estados = {"KILLED": "mortos", "LIVED": "sobreviventes", "NOT COVERED": "nao_cobertos", "TIMED OUT": "tempo_esgotado"}
contagem = defaultdict(lambda: defaultdict(int))
for arquivo in dados.get("files", []):
    pacote = os.path.dirname(arquivo["file_name"]) or "."
    for mutante in arquivo.get("mutations", []):
        chave = estados.get(mutante["status"])
        if chave:
            contagem[pacote][chave] += 1

falhas = []
print(f"{'pacote':<28}{'mortos':>8}{'sobrev.':>9}{'eficacia':>10}{'nao_cob.':>10}{'timeout':>9}  situacao")
for pacote in sorted(contagem):
    c = contagem[pacote]
    mortos, sobreviventes = c["mortos"], c["sobreviventes"]
    total = mortos + sobreviventes
    eficacia = Fraction(mortos, total) if total else None
    bloqueante = pacote == "detector" or pacote.startswith("detector/")
    if not bloqueante:
        situacao = "informativo"
    elif eficacia is None and (c["nao_cobertos"] or c["tempo_esgotado"]):
        # sem KILLED/LIVED mas com mutantes não cobertos ou esgotados: a cobertura quebrou, e o pacote reprova.
        situacao = "SEM MUTANTE AVALIADO"
        falhas.append(
            f"{pacote}: nenhum mutante avaliado ({c['nao_cobertos']} nao cobertos, {c['tempo_esgotado']} timeout)"
        )
    elif eficacia is None:
        situacao = "sem mutantes (nao bloqueia)"
    elif eficacia < piso:
        situacao = "ABAIXO DO PISO"
        falhas.append(
            f"{pacote}: eficacia {float(eficacia):.2f} ({mortos} mortos, {sobreviventes} sobreviventes) "
            f"abaixo do piso {piso_txt}"
        )
    else:
        situacao = "ok"
    texto_efic = f"{float(eficacia):.2f}" if eficacia is not None else "-"
    print(f"{pacote:<28}{mortos:>8}{sobreviventes:>9}{texto_efic:>10}{c['nao_cobertos']:>10}{c['tempo_esgotado']:>9}  {situacao}")

for falha in falhas:
    print(f"GATE: {falha}")
sys.exit(1 if falhas else 0)
PY
