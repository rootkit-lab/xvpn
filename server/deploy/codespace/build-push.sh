#!/usr/bin/env bash
# Build da imagem DX do XCODESPACES + push para registry.corp (issue #79).
# Corre no **host** do runner/control (Docker Engine local) — sem DinD, sem
# docker.sock no container do codespace. Espelha o padrão de server/deploy/ci/.
#
# Uso (raiz do monorepo):
#   ./server/deploy/codespace/build-push.sh [tag] [--no-push]
#
# Produz:
#   ihuull/codespace:<tag>                                    (local — DefaultCodespaceImage)
#   registry.corp.ihuull.com/xcorp/xvpn:codespace-<tag>       (registry)
#
# Pré-requisitos: VPN, docker login em registry.corp, ACL push em xcorp/xvpn.
# Background (sem timeout no chat):
#   nohup ./server/deploy/codespace/build-push.sh > /tmp/codespace-build.log 2>&1 &
#   tail -f /tmp/codespace-build.log
set -euo pipefail

TAG="1.98.2"
NO_PUSH=0
REPO_ROOT=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --no-push) NO_PUSH=1; shift ;;
    --root)
      REPO_ROOT="${2:?--root precisa de path}"
      shift 2
      ;;
    -*)
      echo "flag desconhecida: $1" >&2
      exit 2
      ;;
    *)
      TAG="$1"
      shift
      ;;
  esac
done

if [[ ! "$TAG" =~ ^[A-Za-z0-9._-]{1,64}$ ]]; then
  echo "tag inválida: ${TAG}" >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
if [[ -z "$REPO_ROOT" ]]; then
  REPO_ROOT="$(cd "${SCRIPT_DIR}/../../.." && pwd)"
fi
DOCKERFILE="${REPO_ROOT}/server/deploy/codespace/Dockerfile"
if [[ ! -f "$DOCKERFILE" ]]; then
  echo "Dockerfile DX não encontrado: ${DOCKERFILE}" >&2
  exit 1
fi

REGISTRY="${XVPN_CODESPACE_REGISTRY:-${XVPN_CI_REGISTRY:-registry.corp.ihuull.com}}"
ORG_SLUG="${XVPN_CODESPACE_ORG_SLUG:-xcorp/xvpn}"
LOCAL_IMAGE="ihuull/codespace:${TAG}"
REMOTE_IMAGE="${REGISTRY}/${ORG_SLUG}:codespace-${TAG}"

echo "==> build ${LOCAL_IMAGE} (${DOCKERFILE})"
docker build -f "${DOCKERFILE}" -t "${LOCAL_IMAGE}" "${REPO_ROOT}"

echo "==> tag ${REMOTE_IMAGE}"
docker tag "${LOCAL_IMAGE}" "${REMOTE_IMAGE}"

if [[ "$NO_PUSH" -eq 1 ]]; then
  echo "OK ${LOCAL_IMAGE} (sem push)"
  echo "Recreate do codespace para usar a layer nova (restart puro não basta)."
  exit 0
fi

echo "==> push ${REMOTE_IMAGE}"
docker push "${REMOTE_IMAGE}"

echo "OK ${LOCAL_IMAGE}"
echo "OK ${REMOTE_IMAGE}"
echo "Create/Recreate do XC usa ${LOCAL_IMAGE} no host (já tagada)."
echo "Noutro host: docker pull ${REMOTE_IMAGE} && docker tag ${REMOTE_IMAGE} ${LOCAL_IMAGE}"
