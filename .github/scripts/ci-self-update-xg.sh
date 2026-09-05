#!/usr/bin/env bash
# Self-update do xg a partir de rootkit-lab/x-cli (épico #184 / #187).
# Usa XGIT_TOKEN (ApiKey SA com forge+git, ex. ci-xvpn) para clone HTTPS.
# Se o token faltar, mantém o xg assado na imagem ci-* (fallback).
set -euo pipefail

XGIT_URL="${XGIT_URL:-https://xgit.corp.ihuull.com}"
XCLI_REPO="${XCLI_REPO:-rootkit-lab/x-cli}"
XCLI_GIT_USER="${XCLI_GIT_USER:-ci-xvpn}"
DEST="${XG_INSTALL_DIR:-${HOME:-/tmp}/.local/bin}"
TOKEN="${XGIT_TOKEN:-}"

host="${XGIT_URL#https://}"
host="${host#http://}"
host="${host%%/*}"

if [ -z "$TOKEN" ]; then
  if command -v xg >/dev/null 2>&1; then
    echo "ci-self-update-xg: XGIT_TOKEN ausente — a usar xg pré-assado ($(command -v xg))"
    exit 0
  fi
  echo "ci-self-update-xg: XGIT_TOKEN ausente e xg não está no PATH" >&2
  exit 1
fi

if ! command -v go >/dev/null 2>&1; then
  echo "ci-self-update-xg: go não encontrado (rode setup-go antes)" >&2
  exit 1
fi

TMP="$(mktemp -d)"
cleanup() { rm -rf "$TMP"; }
trap cleanup EXIT

echo "ci-self-update-xg: a clonar ${XCLI_REPO} (shallow)…"
# Basic: username do bot forge + ApiKey (git Smart HTTP, #186).
# Se o secret ainda for JWE humano (migração), o clone falha — fallback ao xg assado.
if ! git clone --depth 1 --single-branch \
  "https://${XCLI_GIT_USER}:${TOKEN}@${host}/${XCLI_REPO}.git" \
  "$TMP/x-cli" 2>"$TMP/clone.err"; then
  echo "ci-self-update-xg: clone falhou (token sem git SA?): $(tr '\n' ' ' <"$TMP/clone.err")" >&2
  if command -v xg >/dev/null 2>&1; then
    echo "ci-self-update-xg: fallback → $(command -v xg)"
    exit 0
  fi
  exit 1
fi

mkdir -p "$DEST"
echo "ci-self-update-xg: a compilar xg → $DEST/xg"
if ! CGO_ENABLED=0 go -C "$TMP/x-cli" build -trimpath -o "$DEST/xg" ./cmd/xg; then
  echo "ci-self-update-xg: build falhou" >&2
  if command -v xg >/dev/null 2>&1; then
    echo "ci-self-update-xg: fallback → $(command -v xg)"
    exit 0
  fi
  exit 1
fi
chmod 0755 "$DEST/xg"

if [ -n "${GITHUB_PATH:-}" ]; then
  echo "$DEST" >> "$GITHUB_PATH"
fi
export PATH="$DEST:$PATH"

"$DEST/xg" --help >/dev/null 2>&1 || true
echo "ci-self-update-xg: OK → $DEST/xg"
