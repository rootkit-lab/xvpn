#!/usr/bin/env bash
# Wrapper legado — monorepo xcorp/xvpn (Fase 71.1).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
exec "${ROOT}/build-push-repo.sh" xcorp/xvpn "${1:?uso: build-push.sh <tag>}"
