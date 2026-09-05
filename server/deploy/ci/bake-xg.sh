#!/usr/bin/env bash
# Gera server/deploy/ci/bin/xg (estático) a partir do clone rootkit-lab/x-cli,
# para ser assado na imagem de CI (Dockerfile COPY). Binário é gitignored.
# Uso: ./server/deploy/ci/bake-xg.sh [XCLI_DIR]
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$HERE/../../.." && pwd)"
OUT="$HERE/bin/xg"

XCLI_DIR="${1:-${XCLI_DIR:-}}"
if [ -z "$XCLI_DIR" ]; then
  for cand in \
    "$ROOT/../../../labs/x-cli" \
    "$HOME/Projects/labs/x-cli" \
    "/media/wiz/x01/repositories/labs/x-cli"; do
    if [ -d "$cand/cmd/xg" ]; then XCLI_DIR="$cand"; break; fi
  done
fi
if [ -z "$XCLI_DIR" ] || [ ! -d "$XCLI_DIR/cmd/xg" ]; then
  echo "clone de rootkit-lab/x-cli não encontrado; passe XCLI_DIR" >&2
  exit 1
fi

mkdir -p "$HERE/bin"
echo "==> build xg estático de $XCLI_DIR"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go -C "$XCLI_DIR" build -trimpath -o "$OUT" ./cmd/xg
chmod 0755 "$OUT"
echo "OK $OUT"
