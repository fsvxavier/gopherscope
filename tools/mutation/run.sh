#!/usr/bin/env bash
# run.sh <padrões> <saída> roda o gremlins fixado (ADR-0019 item 1) por pacote, porque o gremlins só
# percorre o diretório que recebe como argumento e nomeia os arquivos a partir dele (ADR-0019 item 3).
# Junta os JSON em <saída>/mutantes.json com o caminho do pacote em file_name e chama gate.sh com o piso
# MUTATION_PISO (padrão 0.90 desde a v1.0.0, MS-04; ADR-0019 item 4: 80% até MS-03). MUTATION_WORKERS (opcional) repassa --workers ao
# gremlins; sem ela vale o padrão dele. Sai com o código do gate.
set -euo pipefail

cd "$(dirname "$0")/../.."

padroes=${1:?uso: tools/mutation/run.sh <padrões> <saída>}
saida=${2:?uso: tools/mutation/run.sh <padrões> <saída>}
# piso de eficácia do gate bloqueante (ADR-0019 item 4: 0.90 a partir do MS-04, v1.0.0; antes, 0.80)
piso=${MUTATION_PISO:-0.90}
versao=v0.6.0
# MUTATION_WORKERS só entra no comando quando é dada; com 8 workers o gremlins v0.6.0 aborta nesta máquina, então use 1.
trabalhadores=()
if [ -n "${MUTATION_WORKERS:-}" ]; then
	if ! [[ "$MUTATION_WORKERS" =~ ^[1-9][0-9]*$ ]]; then
		echo "MUTATION_WORKERS deve ser um inteiro positivo: $MUTATION_WORKERS"
		exit 1
	fi
	trabalhadores=(--workers "$MUTATION_WORKERS")
fi

gremlins=$(command -v gremlins || true)
if [ -z "$gremlins" ]; then
	echo "gremlins ausente: go install github.com/go-gremlins/gremlins/cmd/gremlins@$versao"
	exit 1
fi
if ! go version -m "$gremlins" | grep -q "github.com/go-gremlins/gremlins	$versao"; then
	echo "gremlins em $gremlins não é $versao: go install github.com/go-gremlins/gremlins/cmd/gremlins@$versao"
	exit 1
fi

modulo=$(go list -m)
# shellcheck disable=SC2086 # $padroes é uma lista de padrões de pacote, separada por espaço
pacotes=$(go list -f '{{.ImportPath}}' $padroes | sed "s#^$modulo/##")
# todos os pacotes do módulo: o subpacote que sai da execução do pai pode estar fora de $padroes
todos=$(go list -f '{{.ImportPath}}' ./... | sed "s#^$modulo/##")
mkdir -p "$saida"

for rel in $pacotes; do
	case "$rel" in
	*testdata* | *analysistest*) continue ;; # código de apoio de teste não é alvo (.gremlins.yaml)
	esac
	# -E da linha de comando substitui a lista do .gremlins.yaml: o código de apoio sai aqui também
	excluir=(-E "(^|/)testdata/" -E "(^|/)analysistest/")
	for outro in $todos; do
		case "$outro" in
		"$rel"/*) excluir+=(-E "^${outro#"$rel"/}/") ;; # subpacote tem a própria execução
		esac
	done
	arquivo="$saida/$(tr / _ <<<"$rel").json"
	: >"$arquivo" # zera a saída anterior: o gremlins não grava arquivo quando não há mutante
	# gremlins v0.6.0 às vezes aborta com "error, this is temporary" (falha de go test no worker): uma nova tentativa basta
	for tentativa in 1 2; do
		# O limite de tempo por mutante é um múltiplo do tempo do go test sem mutação. Com o padrão do gremlins (3), mutantes que só
		# alongam um laço ou uma espera passavam do limite sob a carga do -race e ficavam como TIMED OUT, fora da conta da eficácia:
		# detector/rt tinha 40 de 43 mutantes nessa situação (BE-F4-008). Com 10 eles terminam e são contados como mortos ou vivos.
		if "$gremlins" unleash --output "$arquivo" --timeout-coefficient "${MUTATION_TIMEOUT_COEF:-10}" ${trabalhadores[@]+"${trabalhadores[@]}"} ${excluir[@]+"${excluir[@]}"} "./$rel"; then
			break
		fi
		if [ "$tentativa" -eq 2 ]; then
			echo "gremlins falhou duas vezes em ./$rel"
			exit 1
		fi
		echo "gremlins falhou em ./$rel; nova tentativa"
	done
done

python3 - "$saida" $pacotes <<'PY'
import json
import os
import sys

saida, pacotes = sys.argv[1], sys.argv[2:]
juntado = {"go_module": "", "files": []}
for rel in pacotes:
    caminho = os.path.join(saida, rel.replace("/", "_") + ".json")
    if not os.path.exists(caminho):
        continue  # pacote de apoio de teste, fora da execução
    with open(caminho, encoding="utf-8") as arq:
        conteudo = arq.read()
    if not conteudo.strip():
        continue  # pacote sem mutante: o gremlins não grava JSON
    parcial = json.loads(conteudo)
    juntado["go_module"] = parcial.get("go_module", juntado["go_module"])
    for arquivo in parcial.get("files", []):
        arquivo["file_name"] = f"{rel}/{arquivo['file_name']}"
        juntado["files"].append(arquivo)
with open(os.path.join(saida, "mutantes.json"), "w", encoding="utf-8") as arq:
    json.dump(juntado, arq)
PY

bash tools/mutation/gate.sh "$saida/mutantes.json" "$piso"
