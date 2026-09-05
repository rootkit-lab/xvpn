#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PREFIX="${PREFIX:-$HOME/.local/bin}"
mkdir -p "$PREFIX"

# Origem canônica do xg é agora rootkit-lab/x-cli (épico xcorp/xvpn#183):
# um repo de tooling com cmd/xc + cmd/xg + xc_mcp. O xvpn mantém apenas um
# ESPELHO em server/cmd/xg para a CI (release-client.yml, cursor-pr-review.py)
# até a migração da CI para clonar o x-cli. Localmente, preferimos compilar do
# x-cli para pegar o porcelain (xg entregar / xg tarefa).
XCLI_DIR="${XCLI_DIR:-}"
if [ -z "$XCLI_DIR" ]; then
  for cand in \
    "$ROOT/../../../labs/x-cli" \
    "$HOME/Projects/labs/x-cli" \
    "/media/wiz/x01/repositories/labs/x-cli"; do
    if [ -d "$cand/cmd/xg" ]; then XCLI_DIR="$cand"; break; fi
  done
fi

if [ -n "$XCLI_DIR" ] && [ -d "$XCLI_DIR/cmd/xg" ]; then
  echo "xg: origem canônica x-cli ($XCLI_DIR)"
  go -C "$XCLI_DIR" build -o "$PREFIX/xg" ./cmd/xg
else
  echo "xg: x-cli não encontrado; usando espelho local do xvpn (server/cmd/xg)"
  go -C "$ROOT/server" build -o "$PREFIX/xg" ./cmd/xg
fi
chmod 755 "$PREFIX/xg"
echo "xg instalado em $PREFIX/xg"
