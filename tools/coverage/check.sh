#!/usr/bin/env bash
# check.sh confere o total de cobertura de coverage.out contra o limiar passado (PRJ-08 §2).
# Uso: tools/coverage/check.sh <limiar>. Sai com 0 quando o total chega ao limiar; sai com 1 quando fica abaixo.
# BE-F1-015 liga o limiar de 98% no módulo raiz; até lá o Makefile passa 0.
set -euo pipefail

cd "$(dirname "$0")/../.."

limiar=${1:?uso: tools/coverage/check.sh <limiar>}
if [ ! -f coverage.out ]; then
	echo "coverage.out ausente: rode 'make coverage-check' ou 'go test -coverprofile=coverage.out ./...'"
	exit 1
fi

total=$(go tool cover -func=coverage.out | awk '/^total:/ { sub("%", "", $3); print $3 }')
if awk -v t="$total" -v l="$limiar" 'BEGIN { exit !(t + 0 < l + 0) }'; then
	echo "cobertura ${total}% abaixo do limiar ${limiar}%"
	exit 1
fi
echo "cobertura ${total}% (limiar ${limiar}%)"
