#!/usr/bin/env bash
# Build e push da imagem CI no project xcorp/xvpn (tag ci-<date>, Fase 71.1).
# Requer VPN, docker login em registry.corp e ACL pull/push no project xcorp/xvpn.
set -euo pipefail

TAG="${1:?uso: build-push.sh <tag> (ex.: 2026-08-27)}"
REGISTRY="${XVPN_CI_REGISTRY:-registry.corp.ihuull.com}"
IMAGE="${REGISTRY}/xcorp/xvpn:ci-${TAG}"
ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"

echo "==> build ${IMAGE}"
docker build -f "${ROOT}/server/deploy/ci/Dockerfile" -t "${IMAGE}" "${ROOT}"

echo "==> push ${IMAGE}"
docker push "${IMAGE}"

echo "OK ${IMAGE}"
echo "Configure no runner:"
echo "  XVPN_ACT_PLATFORMS=ubuntu-latest=${IMAGE}"
