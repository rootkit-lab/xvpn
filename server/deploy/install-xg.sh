#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PREFIX="${PREFIX:-$HOME/.local/bin}"
mkdir -p "$PREFIX"
go -C "$ROOT/server" build -o "$PREFIX/xg" ./cmd/xg
chmod 755 "$PREFIX/xg"
echo "xg instalado em $PREFIX/xg"