#!/usr/bin/env bash
# variants.sh checks that this branch and the other variant of the template
# differ only in the files bound to the database. master is the MySQL variant
# and postgresql the PostgreSQL one: two trees with the same paths, kept in
# step by cherry-picking each change to a shared file. A file off the list
# below that differs means a change was not cherry-picked, or a shared file
# forked.
#
# This script and the Template workflow are the same on both branches.
#
# Usage: scripts/variants.sh <ref of the other variant>
set -euo pipefail

other=${1:?usage: scripts/variants.sh <ref of the other variant>}

bound=(
	'^README\.md$'
	'^Makefile$'
	'^go\.(mod|sum)$'
	'^cmd/server/main\.go$'
	'^configs/server/defaults\.yml$'
	'^deployments/kubernetes/secret\.yaml$'
	'^scripts/regenerate\.sh$'
	'^migrations/'
	'^internal/pkg/(module|lifecycle)\.go$'
	'^internal/pkg/database/'
	'^internal/pkg/outbox/(outbox\.go|schema_integration_test\.go)$'
	'^internal/pkg/idempotency/(idempotency\.go|schema_integration_test\.go)$'
	'^internal/pkg/messagebus/(inbox\.go|schema_integration_test\.go)$'
	'^internal/business/[^/]+/infrastructure/(do|[a-z_]+_repository)\.go$'
	'^internal/business/[^/]+/infrastructure/[a-z_]+_integration_test\.go$'
)

cd "$(dirname "$0")/.."
pattern=$(IFS='|'; echo "${bound[*]}")
forked=$(git diff --name-only "$other" HEAD -- | grep -Ev "$pattern" || true)
if [ -n "$forked" ]; then
	echo "these files differ from $other and are not bound to the database:" >&2
	echo "$forked" | sed 's/^/  /' >&2
	echo "cherry-pick the change that touched them to the other variant, or add the path to scripts/variants.sh when the database binds it" >&2
	exit 1
fi
