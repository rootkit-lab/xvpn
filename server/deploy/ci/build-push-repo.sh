#!/usr/bin/env bash
# Build e push da imagem CI de um repositório no registry.corp (Fase 71.2).
# Requer VPN, docker login em registry.corp e ACL pull/push no project <org>/<slug>.
#
# Uso: build-push-repo.sh <org/slug> <tag> [repo-root]
# Procura Dockerfile em .github/ci/Dockerfile ou server/deploy/ci/Dockerfile.
set -euo pipefail

ORG_SLUG="${1:?uso: build-push-repo.sh <org/slug> <tag> [repo-root]}"
TAG="${2:?uso: build-push-repo.sh <org/slug> <tag> [repo-root]}"
REPO_ROOT="${3:-.}"
REGISTRY="${XVPN_CI_REGISTRY:-registry.corp.ihuull.com}"
IMAGE="${REGISTRY}/${ORG_SLUG}:ci-${TAG}"

if [[ ! "$ORG_SLUG" == */* ]]; then
  echo "org/slug inválido: ${ORG_SLUG}" >&2
  exit 1
fi

DOCKERFILE=""
for candidate in \
  "${REPO_ROOT}/.github/ci/Dockerfile" \
  "${REPO_ROOT}/server/deploy/ci/Dockerfile"; do
  if [[ -f "$candidate" ]]; then
    DOCKERFILE="$candidate"
    break
  fi
done
if [[ -z "$DOCKERFILE" ]]; then
  echo "Dockerfile CI não encontrado (.github/ci/Dockerfile ou server/deploy/ci/Dockerfile)" >&2
  exit 1
fi

echo "==> build ${IMAGE} (${DOCKERFILE})"
docker build -f "${DOCKERFILE}" -t "${IMAGE}" "${REPO_ROOT}"

echo "==> push ${IMAGE}"
docker push "${IMAGE}"

echo "OK ${IMAGE}"
echo "Configure no projeto (Settings → Actions):"
echo "  ubuntu-latest=${IMAGE}"
