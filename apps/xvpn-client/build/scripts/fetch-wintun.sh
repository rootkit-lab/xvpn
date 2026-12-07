#!/usr/bin/env bash
# Fetch wintun.dll (WireGuard LLC) into internal/platform/windows/wintun/ for go:embed.
# Linux/CI counterpart of build/windows/fetch-wintun.ps1 — used by release-client.
set -euo pipefail

WINTUN_VERSION="${WINTUN_VERSION:-0.14.1}"
# SHA256 of https://www.wintun.net/builds/wintun-0.14.1.zip (pinned for reproducible CI).
WINTUN_ZIP_SHA256="${WINTUN_ZIP_SHA256:-07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"
DEST_DIR="${ROOT_DIR}/internal/platform/windows/wintun"
DEST_DLL="${DEST_DIR}/wintun.dll"
ZIP_URL="https://www.wintun.net/builds/wintun-${WINTUN_VERSION}.zip"

if [[ -f "${DEST_DLL}" ]] && file "${DEST_DLL}" | grep -qi 'PE32'; then
  size="$(wc -c <"${DEST_DLL}" | tr -d ' ')"
  if [[ "${size}" -gt 100000 ]]; then
    echo "wintun.dll already present (${size} bytes) — skip fetch"
    exit 0
  fi
fi

TMP="$(mktemp -d)"
trap 'rm -rf "${TMP}"' EXIT

echo "Downloading ${ZIP_URL} ..."
curl -fsSL -o "${TMP}/wintun.zip" "${ZIP_URL}"

got="$(sha256sum "${TMP}/wintun.zip" | awk '{print $1}')"
if [[ "${got}" != "${WINTUN_ZIP_SHA256}" ]]; then
  echo "SHA256 mismatch for wintun-${WINTUN_VERSION}.zip" >&2
  echo "  expected: ${WINTUN_ZIP_SHA256}" >&2
  echo "  got:      ${got}" >&2
  exit 1
fi

unzip -q -o "${TMP}/wintun.zip" -d "${TMP}/extract"
SRC="${TMP}/extract/wintun/bin/amd64/wintun.dll"
if [[ ! -f "${SRC}" ]]; then
  echo "wintun.dll (amd64) missing in zip" >&2
  exit 1
fi

mkdir -p "${DEST_DIR}"
cp -f "${SRC}" "${DEST_DLL}"
echo "wintun.dll installed at ${DEST_DLL} ($(wc -c <"${DEST_DLL}" | tr -d ' ') bytes)"
