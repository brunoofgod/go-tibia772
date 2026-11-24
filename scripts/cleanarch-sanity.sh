#!/usr/bin/env bash
# Teste de sanidade dos linters de arquitetura (ADR-004).
#
# Injeta uma violação proposital (game/domain importando game/infrastructure)
# e exige que go-cleanarch E archlint FALHEM. Se algum passar, o linter não
# está checando nada (ex.: go-cleanarch rodando no Windows) e o CI falha.
set -euo pipefail

cd "$(dirname "$0")/.."
MOD="$(go list -m)"
DIR="internal/game/domain/zzsanityviolation"

cleanup() { rm -rf "$DIR"; }
trap cleanup EXIT

mkdir -p "$DIR"
cat > "$DIR/violation.go" <<GO
package zzsanityviolation

import _ "$MOD/internal/game/infrastructure/filestore"
GO

status=0

if go-cleanarch -ignore-tests . >/dev/null 2>&1; then
	echo "FALHA: go-cleanarch não detectou a violação proposital" >&2
	status=1
else
	echo "ok: go-cleanarch detectou a violação"
fi

if go run ./tools/archlint >/dev/null 2>&1; then
	echo "FALHA: archlint não detectou a violação proposital" >&2
	status=1
else
	echo "ok: archlint detectou a violação"
fi

exit $status
