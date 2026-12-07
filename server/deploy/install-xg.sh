#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PREFIX="${PREFIX:-$HOME/.local/bin}"
mkdir -p "$PREFIX"

# Origem canônica e ÚNICA do xg é rootkit-lab/x-cli (épico xcorp/xvpn#183):
# um repo de tooling com cmd/xc + cmd/xg + xc_mcp. O espelho server/cmd/xg foi
# removido (issue #184); a CI usa o xg assado na imagem registry.corp/xcorp/xvpn:ci-*.
# Localmente compilamos do clone do x-cli (traz o porcelain: xg entregar / xg tarefa).
XCLI_DIR="${XCLI_DIR:-}"
if [ -z "$XCLI_DIR" ]; then
  for cand in \
    "$ROOT/../../../labs/x-cli" \
    "$HOME/Projects/labs/x-cli" \
    "/media/wiz/x01/repositories/labs/x-cli"; do
    if [ -d "$cand/cmd/xg" ]; then XCLI_DIR="$cand"; break; fi
  done
fi

if [ -z "$XCLI_DIR" ] || [ ! -d "$XCLI_DIR/cmd/xg" ]; then
  echo "xg: clone de rootkit-lab/x-cli não encontrado." >&2
  echo "    Defina XCLI_DIR ou clone em labs/x-cli e rode 'make -C labs/x-cli install'." >&2
  exit 1
fi
echo "xg: origem canônica x-cli ($XCLI_DIR)"
go -C "$XCLI_DIR" build -o "$PREFIX/xg" ./cmd/xg
chmod 755 "$PREFIX/xg"
echo "xg instalado em $PREFIX/xg"
