#!/usr/bin/env bash
# Self-update do xg a partir de rootkit-lab/x-cli (épico #184 / #187 / #189).
# Usa XGIT_TOKEN (ApiKey SA com forge+git, ex. ci-xvpn) para clone HTTPS.
# Se o token faltar, mantém o xg assado na imagem ci-* (fallback).
#
# Cache (XCLI_CACHE_DIR ou XDG_CACHE_HOME/x-cli ou ~/.cache/x-cli):
#   bin/xg-<sha>  — binário por commit HEAD
#   src/          — clone shallow reutilizado (remote sem credenciais persistidas)
set -euo pipefail

XGIT_URL="${XGIT_URL:-https://xgit.corp.ihuull.com}"
XCLI_REPO="${XCLI_REPO:-rootkit-lab/x-cli}"
XCLI_GIT_USER="${XCLI_GIT_USER:-ci-xvpn}"
DEST="${XG_INSTALL_DIR:-${HOME:-/tmp}/.local/bin}"
TOKEN="${XGIT_TOKEN:-}"
CACHE_ROOT="${XCLI_CACHE_DIR:-${XDG_CACHE_HOME:-${HOME:-/tmp}/.cache}/x-cli}"
BIN_CACHE="$CACHE_ROOT/bin"
SRC_CACHE="$CACHE_ROOT/src"
KEEP_BINS="${XCLI_CACHE_KEEP:-5}"

host="${XGIT_URL#https://}"
host="${host#http://}"
host="${host%%/*}"
PUBLIC_URL="https://${host}/${XCLI_REPO}.git"

fallback_baked() {
  if command -v xg >/dev/null 2>&1; then
    echo "ci-self-update-xg: fallback → $(command -v xg)"
    exit 0
  fi
  exit 1
}

install_bin() {
  local src="$1"
  mkdir -p "$DEST"
  install -m 0755 "$src" "$DEST/xg"
  if [ -n "${GITHUB_PATH:-}" ]; then
    echo "$DEST" >> "$GITHUB_PATH"
  fi
  export PATH="$DEST:$PATH"
  "$DEST/xg" --help >/dev/null 2>&1 || true
  echo "ci-self-update-xg: OK → $DEST/xg"
}

scrub_remote() {
  # Nunca deixar ApiKey no remote URL do cache em disco.
  git -C "$1" remote set-url origin "$PUBLIC_URL" 2>/dev/null || true
}

prune_bins() {
  local dir="$1" keep="$2"
  [ -d "$dir" ] || return 0
  # shellcheck disable=SC2012
  ls -1t "$dir"/xg-* 2>/dev/null | tail -n +"$((keep + 1))" | while read -r old; do
    rm -f "$old"
  done
}

if [ -z "$TOKEN" ]; then
  if command -v xg >/dev/null 2>&1; then
    echo "ci-self-update-xg: XGIT_TOKEN ausente — a usar xg pré-assado ($(command -v xg))"
    exit 0
  fi
  echo "ci-self-update-xg: XGIT_TOKEN ausente e xg não está no PATH" >&2
  exit 1
fi

AUTH_URL="https://${XCLI_GIT_USER}:${TOKEN}@${host}/${XCLI_REPO}.git"

# Credenciais HTTPS do forge para o workspace do job (git push/pull em xcorp/…).
# O clone do x-cli usa AUTH_URL pontual e depois faz scrub; o helper abaixo fica
# activo para o resto do job sem embutir o secret no remote URL do repo alvo.
configure_workspace_git_auth() {
  local helper_dir helper
  helper_dir="${RUNNER_TEMP:-${TMPDIR:-/tmp}}/xgit-git-auth"
  mkdir -p "$helper_dir"
  helper="$helper_dir/credential-helper.sh"
  # Username baked in (bot pode variar por workflow); password lida de XGIT_TOKEN no get.
  cat > "$helper" <<EOF
#!/usr/bin/env bash
# git credential helper — XGIT Smart HTTP Basic (forge_username + ApiKey xvpn_…).
# Só responde a "get"; nunca grava. Host: ${host}
case "\${1:-}" in
  get)
    proto=""; h=""
    while IFS= read -r line; do
      [ -z "\$line" ] && break
      case "\$line" in
        protocol=*) proto="\${line#protocol=}" ;;
        host=*) h="\${line#host=}" ;;
      esac
    done
    if [ "\$proto" = "https" ] && [ "\$h" = "${host}" ]; then
      printf 'username=%s\n' '${XCLI_GIT_USER}'
      printf 'password=%s\n' "\${XGIT_TOKEN}"
    fi
    ;;
esac
EOF
  chmod 700 "$helper"
  # Limpa helpers prévios deste host e regista o nosso (persistente no container do job).
  git config --global --unset-all "credential.https://${host}.helper" 2>/dev/null || true
  git config --global "credential.https://${host}.helper" "!${helper}"
  # Evita prompt interativo se o helper falhar.
  git config --global "credential.https://${host}.useHttpPath" false
  echo "ci-self-update-xg: git credential helper → https://${host}/ (user ${XCLI_GIT_USER})"
}

configure_workspace_git_auth

# SHA do HEAD remoto (shallow); se falhar, fallback ao binário assado.
SHA=""
if SHA_LINE=$(git ls-remote "$AUTH_URL" HEAD 2>/dev/null | head -n1); then
  SHA="${SHA_LINE%%[[:space:]]*}"
fi
if [ -z "$SHA" ] || [ "${#SHA}" -lt 7 ]; then
  echo "ci-self-update-xg: ls-remote falhou (token sem git SA?)" >&2
  fallback_baked
fi
SHORT="${SHA:0:12}"
CACHED_BIN="$BIN_CACHE/xg-$SHORT"

if [ -x "$CACHED_BIN" ]; then
  echo "ci-self-update-xg: cache hit bin $SHORT"
  install_bin "$CACHED_BIN"
  exit 0
fi

if ! command -v go >/dev/null 2>&1; then
  echo "ci-self-update-xg: go não encontrado (rode setup-go antes)" >&2
  fallback_baked
fi

mkdir -p "$BIN_CACHE"
echo "ci-self-update-xg: a actualizar src cache → $SRC_CACHE ($SHORT)"

if [ -d "$SRC_CACHE/.git" ]; then
  git -C "$SRC_CACHE" remote set-url origin "$AUTH_URL"
  if ! git -C "$SRC_CACHE" fetch --depth 1 origin "$SHA" 2>/tmp/xcli-fetch.err; then
    echo "ci-self-update-xg: fetch falhou — reclonar: $(tr '\n' ' ' </tmp/xcli-fetch.err)" >&2
    rm -rf "$SRC_CACHE"
  else
    git -C "$SRC_CACHE" reset --hard FETCH_HEAD >/dev/null
    scrub_remote "$SRC_CACHE"
  fi
fi

if [ ! -d "$SRC_CACHE/.git" ]; then
  rm -rf "$SRC_CACHE"
  mkdir -p "$CACHE_ROOT"
  if ! git clone --depth 1 --single-branch "$AUTH_URL" "$SRC_CACHE" 2>/tmp/xcli-clone.err; then
    echo "ci-self-update-xg: clone falhou: $(tr '\n' ' ' </tmp/xcli-clone.err)" >&2
    fallback_baked
  fi
  # Alinhar ao SHA se o tip mudou entre ls-remote e clone.
  git -C "$SRC_CACHE" fetch --depth 1 origin "$SHA" 2>/dev/null || true
  git -C "$SRC_CACHE" reset --hard "$SHA" 2>/dev/null || \
    git -C "$SRC_CACHE" reset --hard FETCH_HEAD 2>/dev/null || true
  scrub_remote "$SRC_CACHE"
fi

echo "ci-self-update-xg: a compilar xg → $CACHED_BIN"
TMP_BIN="$(mktemp)"
if ! CGO_ENABLED=0 go -C "$SRC_CACHE" build -trimpath -o "$TMP_BIN" ./cmd/xg; then
  rm -f "$TMP_BIN"
  echo "ci-self-update-xg: build falhou" >&2
  fallback_baked
fi
install -m 0755 "$TMP_BIN" "$CACHED_BIN"
rm -f "$TMP_BIN"
prune_bins "$BIN_CACHE" "$KEEP_BINS"
install_bin "$CACHED_BIN"
