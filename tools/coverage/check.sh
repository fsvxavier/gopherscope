#!/usr/bin/env bash
# check.sh confere o total de cobertura de coverage.out contra o limiar de tools/coverage/thresholds.yaml (PRJ-08 §2).
# Retira de coverage.out os pacotes listados em exclude, sem arquivo temporário (process substitution).
# Uso: tools/coverage/check.sh. Sai com 0 quando o total chega ao limiar; sai com 1 quando fica abaixo ou falta a entrada.
set -euo pipefail

cd "$(dirname "$0")/../.."

cfg=tools/coverage/thresholds.yaml
if [ ! -f "$cfg" ]; then
	echo "$cfg ausente"
	exit 1
fi
if [ ! -f coverage.out ]; then
	echo "coverage.out ausente: rode 'make coverage-check' ou 'go test -coverprofile=coverage.out ./...'"
	exit 1
fi

limiar=$(awk '/^root:/ { print $2 }' "$cfg")
if [ -z "$limiar" ]; then
	echo "$cfg sem a chave root"
	exit 1
fi

# Cada entrada de exclude vira um padrão de import: "x/**" casa o diretório x inteiro (prefixo "x/"); o resto casa o pacote exato.
padroes=$(awk '/^exclude:/ { ativo = 1; next } ativo && /^  - / { print $2 }' "$cfg" | sed -e 's#/\*\*$#/#' -e 's#^#github.com/fsvxavier/gopherscope/#')
# Linhas de coverage.out: "<arquivo>:<intervalo> <stmts> <cont>"; o pacote é o diretório do arquivo.
filtrado=$(awk -v padroes="$padroes" '
BEGIN { n = split(padroes, p, "\n") }
NR == 1 { print; next }
{
	pkg = $1; sub(/:.*/, "", pkg); sub(/\/[^\/]*$/, "", pkg)
	for (i = 1; i <= n; i++) {
		if (p[i] == "") continue
		if (substr(p[i], length(p[i])) == "/") { if (index(pkg "/", p[i]) == 1) next }
		else if (pkg == p[i]) next
	}
	print
}' coverage.out)

total=$(go tool cover -func=<(printf '%s\n' "$filtrado") | awk '/^total:/ { sub("%", "", $3); print $3 }')
if awk -v t="$total" -v l="$limiar" 'BEGIN { exit !(t + 0 < l + 0) }'; then
	echo "cobertura ${total}% abaixo do limiar ${limiar}% (sem os pacotes de exclude)"
	exit 1
fi
echo "cobertura ${total}% (limiar ${limiar}%)"
