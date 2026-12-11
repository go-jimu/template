#!/usr/bin/env bash
# regenerate.sh rebuilds the template's infrastructure with `go tool jimu new
# --database postgresql` and every capability, to take in a jimu release;
# review the diff, since the template may lead the skeleton. With a version argument it first pins jimu
# there.
#
# It replaces internal/pkg/runtime and every other file `new` writes, except
# go.mod and go.sum, which `go mod tidy` settles. Three generated files carry
# hand-written lines over from the repository, the edits a service makes on top
# of `new`:
#   - cmd/server/main.go: the bounded-context imports and Modules (what
#     `jimu add` inserts before runtime.Lifecycle);
#   - migrations/postgresql/schema.sql: the tables owned by a bounded context,
#     appended after the capability tables (what `jimu add` appends);
#   - configs/server/defaults.yml: the kafka.topics this service consumes, in
#     place of the placeholder.
# Example contexts, cmd/client, cmd/server/secret_test.go and deployments are
# hand-written and untouched.
#
# Usage: scripts/regenerate.sh [<jimu version>]
set -euo pipefail

module=github.com/go-jimu/template
capabilities=outbox,idempotency,messaging,tasks

cd "$(dirname "$0")/.."

if [ $# -gt 0 ]; then
	go get -tool "github.com/go-jimu/jimu@$1"
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
out=$work/out
go tool jimu new --dir "$out" --database postgresql --with "$capabilities" "$module" >/dev/null

main=cmd/server/main.go
schema=migrations/postgresql/schema.sql
defaults=configs/server/defaults.yml

grep -E "^[[:space:]]+([a-z0-9_]+ )?\"$module/internal/business/[^\"/]+\"\$" "$main" >"$work/imports" || true
grep -vxF -f "$out/$main" "$main" | grep -E '^[[:space:]]+[a-z0-9_]+\.Module,$' >"$work/modules" || true
contexts=$(for dir in internal/business/*/; do basename "$dir"; done | paste -sd '|' -)
awk -v RS= -v owners="^-- Owner: (${contexts:-^})\n" '$0 ~ owners { printf "\n%s\n", $0 }' "$schema" >"$work/tables"
awk '/^  topics:$/ { listed = 1; next } listed && /^    - / { print; next } { listed = 0 }' "$defaults" >"$work/topics"

rm -rf internal/pkg/runtime
(cd "$out" && find . -type f ! -name go.mod ! -name go.sum | sed 's|^\./||') | while read -r file; do
	mkdir -p "$(dirname "$file")"
	cp "$out/$file" "$file"
done

awk -v imports="$work/imports" -v modules="$work/modules" -v pkg="\"$module/internal/pkg/runtime\"" '
	$0 ~ "^[[:space:]]+" pkg "$" { while ((getline line < imports) > 0) print line }
	/^[[:space:]]+runtime\.Lifecycle,$/ { while ((getline line < modules) > 0) print line }
	{ print }
' "$out/$main" >"$main"
gofmt -w "$main"

cat "$work/tables" >>"$schema"

if [ -s "$work/topics" ]; then
	awk -v topics="$work/topics" '
		listed && /^    - / { next }
		{ listed = 0; print }
		/^  topics:$/ { while ((getline line < topics) > 0) print line; listed = 1 }
	' "$out/$defaults" >"$defaults"
fi

go mod tidy
