#!/usr/bin/env bash
# gate_test.sh confere tools/mutation/gate.sh com os JSON de testdata/ (ADR-0019 item 4, BE-F1-016 Passo 1):
# TestGatePass (detector acima do piso, analysis abaixo sem efeito), TestGateFail (detector abaixo do piso)
# TestGateScope (analysis nunca bloqueia) e TestGateUncovered (pacote de detector só com
# NOT COVERED/TIMED OUT reprova). Sai com 0 quando todos passam; sai com 1 na primeira falha.
set -uo pipefail

cd "$(dirname "$0")/../.."

gate=tools/mutation/gate.sh
dados=tools/mutation/testdata
falhas=0

# afirma <nome> <código esperado> <texto esperado na saída ou vazio> <comando...>
afirma() {
	local nome=$1 esperado=$2 texto=$3
	shift 3
	local saida codigo
	saida=$("$@" 2>&1)
	codigo=$?
	if [ "$codigo" -ne "$esperado" ]; then
		echo "FAIL $nome: saída $codigo, esperado $esperado"
		echo "$saida"
		falhas=1
		return
	fi
	if [ -n "$texto" ] && ! grep -qF -- "$texto" <<<"$saida"; then
		echo "FAIL $nome: a saída não cita \"$texto\""
		echo "$saida"
		falhas=1
		return
	fi
	echo "ok $nome"
}

afirma TestGatePass 0 "detector/cpu" bash "$gate" "$dados/pass.json" 0.80
afirma TestGateFail 1 "detector/mem" bash "$gate" "$dados/fail.json" 0.80
afirma TestGateFailEficacia 1 "0.79" bash "$gate" "$dados/fail.json" 0.80
afirma TestGateScope 0 "analysis" bash "$gate" "$dados/scope.json" 0.80
afirma TestGateUncovered 1 "detector/cpu" bash "$gate" "$dados/uncovered.json" 0.80
afirma TestGateUso 2 "uso:" bash "$gate"

exit "$falhas"
