#!/bin/bash
# Build + troca de binários no VPS de produção.
# Uso: deploy.sh [--mode local|remote] [--only auto|server|provision|git-shell|runner|all] [--force] [--base REF]
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../../../.." && pwd)"
HOST="${XVPN_DEPLOY_HOST:-root@66.29.147.100}"
DEPLOY_SRC="${XVPN_DEPLOY_SRC:-/opt/xvpn/src/xvpn}"
GIT_REMOTE="${XVPN_DEPLOY_GIT:-git@xgit.corp.ihuull.com:xcorp/xvpn.git}"

MODE="${XVPN_DEPLOY_MODE:-remote}"
ONLY="auto"
FORCE=0
BASE_REF="origin/main"
DEPLOY_REF="${XVPN_DEPLOY_REF:-main}"

usage() {
  cat <<'EOF'
Uso: deploy.sh [opções]

  --mode local|remote   remote = build no VPS (default); local = build local + scp
  --only auto|server|provision|git-shell|runner|all
                        auto = git diff vs --base (fallback: server)
  --force               ignora comparação de hash (modo local)
  --base REF            base do git diff em --only auto (default: origin/main)
  --ref REF             branch/commit para checkout no VPS (default: main)
  -h, --help            esta ajuda

Exemplos:
  deploy.sh --mode remote --only server
  deploy.sh --mode remote --only server --ref feat/cursor-pr-review
  deploy.sh --mode local --only runner --force
  deploy.sh --only auto
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --mode)
      MODE="$2"
      shift 2
      ;;
    --only)
      ONLY="$2"
      shift 2
      ;;
    --force)
      FORCE=1
      shift
      ;;
    --base)
      BASE_REF="$2"
      shift 2
      ;;
    --ref)
      DEPLOY_REF="$2"
      shift 2
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      echo "opção desconhecida: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

case "$MODE" in
  local | remote) ;;
  *)
    echo "modo inválido: $MODE (use local ou remote)" >&2
    exit 2
    ;;
esac

declare -A COMPONENT_BIN COMPONENT_PKG COMPONENT_CGO COMPONENT_OWNER COMPONENT_GROUP
COMPONENT_BIN[server]=xvpn-server
COMPONENT_BIN[provision]=xvpn-user-provision
COMPONENT_BIN[git-shell]=xvpn-git-shell
COMPONENT_BIN[runner]=xvpn-runner
COMPONENT_PKG[server]=./cmd/xvpn-server
COMPONENT_PKG[provision]=./cmd/xvpn-user-provision
COMPONENT_PKG[git-shell]=./cmd/xvpn-git-shell
COMPONENT_PKG[runner]=./cmd/xvpn-runner
COMPONENT_CGO[server]=1
COMPONENT_CGO[provision]=0
COMPONENT_CGO[git-shell]=1
COMPONENT_CGO[runner]=0
COMPONENT_OWNER[server]=xvpn
COMPONENT_OWNER[provision]=root
COMPONENT_OWNER[git-shell]=root
COMPONENT_OWNER[runner]=xvpn
COMPONENT_GROUP[server]=xvpn
COMPONENT_GROUP[provision]=root
COMPONENT_GROUP[git-shell]=root
COMPONENT_GROUP[runner]=xvpn

ALL_COMPONENTS=(server provision git-shell runner)
SELECTED=()

path_matches_component() {
  local path="$1"
  local comp="$2"
  case "$comp" in
    server)
      [[ "$path" == server/cmd/xvpn-server/* || "$path" == server/internal/* || "$path" == server/web/* ]]
      ;;
    provision)
      [[ "$path" == server/cmd/xvpn-user-provision/* || "$path" == server/internal/provision/* ]]
      ;;
    git-shell)
      [[ "$path" == server/cmd/xvpn-git-shell/* || "$path" == server/internal/gitssh/* ]]
      ;;
    runner)
      [[ "$path" == server/cmd/xvpn-runner/* ]]
      ;;
    *)
      return 1
      ;;
  esac
}

detect_components() {
  local base="$1"
  local -A seen=()
  local files found=0

  if ! git -C "$ROOT" rev-parse --verify "$base" >/dev/null 2>&1; then
    echo "server"
    return
  fi

  while IFS= read -r path; do
    [[ -z "$path" ]] && continue
    found=1
    for comp in "${ALL_COMPONENTS[@]}"; do
      if path_matches_component "$path" "$comp"; then
        seen[$comp]=1
      fi
    done
  done < <(git -C "$ROOT" diff --name-only "$base" HEAD 2>/dev/null || true)

  if [[ "$found" -eq 0 ]]; then
    echo "server"
    return
  fi

  local out=()
  for comp in "${ALL_COMPONENTS[@]}"; do
    [[ -n "${seen[$comp]:-}" ]] && out+=("$comp")
  done

  if [[ ${#out[@]} -eq 0 ]]; then
    echo "server"
  else
    printf '%s\n' "${out[@]}"
  fi
}

resolve_selected() {
  SELECTED=()
  case "$ONLY" in
    all)
      SELECTED=("${ALL_COMPONENTS[@]}")
      ;;
    auto)
      mapfile -t SELECTED < <(detect_components "$BASE_REF")
      ;;
    server | provision | git-shell | runner)
      SELECTED=("$ONLY")
      ;;
    *)
      echo "--only inválido: $ONLY" >&2
      exit 2
      ;;
  esac
}

component_in_selected() {
  local want="$1"
  local c
  for c in "${SELECTED[@]}"; do
    [[ "$c" == "$want" ]] && return 0
  done
  return 1
}

local_tmp_bin() {
  echo "/tmp/${COMPONENT_BIN[$1]}-new"
}

remote_ssh() {
  ssh -o ConnectTimeout=15 "$HOST" "$@"
}

baseline_readonly() {
  echo "=== baseline produção (read-only) ==="
  remote_ssh 'systemctl is-active xvpn-server; curl -sf -o /dev/null -w "api_status=%{http_code}\n" http://127.0.0.1:8080/api/status; ss -tulnp | grep -E "xvpn-server|:445 " || true; wg show wg0 | head -12'
}

build_server_assets() {
  local workdir="$1"
  echo "=== npm (painel) ==="
  if [[ -d "$workdir/apps/xvpn-chat/frontend" ]]; then
    (cd "$workdir/apps/xvpn-chat/frontend" && npm ci)
  fi
  (cd "$workdir/server/web" && npm ci && npm run build)
}

build_component_local() {
  local comp="$1"
  local out
  out="$(local_tmp_bin "$comp")"
  echo "=== go build local: $comp ==="
  (
    cd "$ROOT/server"
    if [[ "${COMPONENT_CGO[$comp]}" == 1 ]]; then
      CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o "$out" "${COMPONENT_PKG[$comp]}"
    else
      CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$out" "${COMPONENT_PKG[$comp]}"
    fi
  )
  ls -lh "$out"
  file "$out"
}

remote_hash() {
  local bin="$1"
  remote_ssh "if test -f /opt/xvpn/bin/$bin; then sha256sum /opt/xvpn/bin/$bin | awk '{print \$1}'; else echo MISSING; fi" 2>/dev/null || echo MISSING
}

local_hash() {
  sha256sum "$1" | awk '{print $1}'
}

needs_upload_local() {
  local comp="$1"
  local tmp
  tmp="$(local_tmp_bin "$comp")"
  local bin="${COMPONENT_BIN[$comp]}"
  if [[ "$FORCE" -eq 1 ]]; then
    return 0
  fi
  local local_h remote_h
  local_h="$(local_hash "$tmp")"
  remote_h="$(remote_hash "$bin")"
  if [[ "$remote_h" == "MISSING" ]]; then
    return 0
  fi
  if [[ "$local_h" == "$remote_h" ]]; then
    echo "skip $bin (hash igual)"
    return 1
  fi
  return 0
}

remote_build_script() {
  local comps_csv="$1"
  cat <<EOF
set -euo pipefail
export PATH=/usr/local/go/bin:/usr/bin:/bin:\$PATH
DEPLOY_SRC='$DEPLOY_SRC'
GIT_REMOTE='$GIT_REMOTE'
COMPS='$comps_csv'
git_host="\${GIT_REMOTE#*@}"
git_host="\${git_host%%:*}"
mkdir -p ~/.ssh && chmod 700 ~/.ssh
touch ~/.ssh/known_hosts && chmod 600 ~/.ssh/known_hosts
if ! ssh-keygen -F "\$git_host" >/dev/null 2>&1; then
  echo "=== ssh-keyscan \$git_host ==="
  ssh-keyscan -H "\$git_host" >> ~/.ssh/known_hosts 2>/dev/null || true
fi
mkdir -p "\$(dirname "\$DEPLOY_SRC")"
if test -d "\$DEPLOY_SRC/.git"; then
  :
elif test -d "\$DEPLOY_SRC"; then
  rm -rf "\$DEPLOY_SRC"
fi
if test ! -d "\$DEPLOY_SRC/.git"; then
  echo "=== clone \$DEPLOY_SRC ==="
  git clone "\$GIT_REMOTE" "\$DEPLOY_SRC"
fi
cd "\$DEPLOY_SRC"
git fetch origin
git checkout "$DEPLOY_REF"
git pull --ff-only origin "$DEPLOY_REF" 2>/dev/null || git reset --hard "origin/$DEPLOY_REF"
build_server=0
IFS=',' read -r -a COMP_ARR <<< "\$COMPS"
for c in "\${COMP_ARR[@]}"; do
  if test "\$c" = server; then build_server=1; fi
done
if test "\$build_server" -eq 1; then
  echo "=== npm (painel) ==="
  if test -d apps/xvpn-chat/frontend; then
    (cd apps/xvpn-chat/frontend && npm ci)
  fi
  (cd server/web && npm ci && npm run build)
fi
cd server
for c in "\${COMP_ARR[@]}"; do
  case "\$c" in
    server)
      CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /tmp/xvpn-server-new ./cmd/xvpn-server
      ;;
    provision)
      CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /tmp/xvpn-user-provision-new ./cmd/xvpn-user-provision
      ;;
    git-shell)
      CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /tmp/xvpn-git-shell-new ./cmd/xvpn-git-shell
      ;;
    runner)
      CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /tmp/xvpn-runner-new ./cmd/xvpn-runner
      ;;
  esac
done
TS=\$(date -u +%Y%m%dT%H%M%SZ)
swap_one() {
  local tmp="\$1" dest="\$2" owner="\$3" group="\$4"
  if test ! -f "\$tmp"; then return 0; fi
  if test -f "\$dest"; then cp -a "\$dest" "\$dest.bak-\$TS"; fi
  install -o "\$owner" -g "\$group" -m 0755 "\$tmp" "\$dest"
  rm -f "\$tmp"
  echo "installed \$dest"
}
for c in "\${COMP_ARR[@]}"; do
  case "\$c" in
    server) swap_one /tmp/xvpn-server-new /opt/xvpn/bin/xvpn-server xvpn xvpn ;;
    provision) swap_one /tmp/xvpn-user-provision-new /opt/xvpn/bin/xvpn-user-provision root root ;;
    git-shell) swap_one /tmp/xvpn-git-shell-new /opt/xvpn/bin/xvpn-git-shell root root ;;
    runner) swap_one /tmp/xvpn-runner-new /opt/xvpn/bin/xvpn-runner xvpn xvpn ;;
  esac
done
restart_server=0
restart_runner=0
for c in "\${COMP_ARR[@]}"; do
  case "\$c" in
    server) restart_server=1 ;;
    runner) restart_runner=1 ;;
  esac
done
systemctl reset-failed xvpn-server xvpn-runner || true
MAINT_FILE=/var/www/xvpn-maintenance/maintenance.json
set_maintenance() {
  mkdir -p /var/www/xvpn-maintenance
  printf '%s\n' "{\"active\":true,\"message\":\"Sistema em manutenção — atualização em andamento\",\"started_at\":\"\$(date -u +%Y-%m-%dT%H:%M:%SZ)\"}" > "\$MAINT_FILE"
  echo "maintenance=on"
}
clear_maintenance() {
  mkdir -p /var/www/xvpn-maintenance
  printf '%s\n' '{"active":false}' > "\$MAINT_FILE"
  echo "maintenance=off"
}
if test "\$restart_server" -eq 1; then set_maintenance; fi
if test "\$restart_server" -eq 1; then systemctl restart xvpn-server; fi
restart_runner_graceful() {
  echo "=== CI: stop gracioso xvpn-runner ==="
  systemctl stop xvpn-runner || true
  sleep 2
  if test -f /etc/xvpn/xvpn-runner.env; then
    set -a
    . /etc/xvpn/xvpn-runner.env
    set +a
    if test -n "\${XVPN_RUNNER_TOKEN:-}"; then
      curl -sf -X POST \
        -H "Authorization: Bearer \${XVPN_RUNNER_TOKEN}" \
        "\${XVPN_CI_URL:-http://10.66.66.1:8080}/api/ci/runners/reconcile" \
        || true
    fi
  fi
  systemctl start xvpn-runner
}
if test "\$restart_runner" -eq 1; then restart_runner_graceful; fi
if test "\$restart_server" -eq 1 || test "\$restart_runner" -eq 1; then sleep 4; fi
echo "active=\$(systemctl is-active xvpn-server) runner=\$(systemctl is-active xvpn-runner)"
if test "\$restart_server" -eq 1; then
  for i in 1 2 3 4 5 6 7 8 9 10; do
    if curl -sf -o /dev/null http://127.0.0.1:8080/api/status; then
      clear_maintenance
      break
    fi
    sleep 2
  done
  if curl -sf -o /dev/null http://127.0.0.1:8080/api/status; then
    :
  else
    echo "WARN: API ainda down — flag maintenance permanece activa" >&2
  fi
fi
EOF
}

remote_swap_script() {
  local upload_list="$1"
  local restart_server="$2"
  local restart_runner="$3"
  cat <<EOF
set -e
TS=\$(date -u +%Y%m%dT%H%M%SZ)
swap_one() {
  local tmp="\$1" dest="\$2" owner="\$3" group="\$4"
  if test ! -f "\$tmp"; then return 0; fi
  if test -f "\$dest"; then cp -a "\$dest" "\$dest.bak-\$TS"; fi
  install -o "\$owner" -g "\$group" -m 0755 "\$tmp" "\$dest"
  rm -f "\$tmp"
  echo "installed \$dest"
}
$upload_list
systemctl reset-failed xvpn-server xvpn-runner || true
MAINT_FILE=/var/www/xvpn-maintenance/maintenance.json
set_maintenance() {
  mkdir -p /var/www/xvpn-maintenance
  printf '%s\n' "{\"active\":true,\"message\":\"Sistema em manutenção — atualização em andamento\",\"started_at\":\"\$(date -u +%Y-%m-%dT%H:%M:%SZ)\"}" > "\$MAINT_FILE"
  echo "maintenance=on"
}
clear_maintenance() {
  mkdir -p /var/www/xvpn-maintenance
  printf '%s\n' '{"active":false}' > "\$MAINT_FILE"
  echo "maintenance=off"
}
if test "$restart_server" -eq 1; then set_maintenance; fi
if test "$restart_server" -eq 1; then systemctl restart xvpn-server; fi
restart_runner_graceful() {
  echo "=== CI: stop gracioso xvpn-runner ==="
  systemctl stop xvpn-runner || true
  sleep 2
  if test -f /etc/xvpn/xvpn-runner.env; then
    set -a
    . /etc/xvpn/xvpn-runner.env
    set +a
    if test -n "\${XVPN_RUNNER_TOKEN:-}"; then
      curl -sf -X POST \
        -H "Authorization: Bearer \${XVPN_RUNNER_TOKEN}" \
        "\${XVPN_CI_URL:-http://10.66.66.1:8080}/api/ci/runners/reconcile" \
        || true
    fi
  fi
  systemctl start xvpn-runner
}
if test "$restart_runner" -eq 1; then restart_runner_graceful; fi
if test "$restart_server" -eq 1 || test "$restart_runner" -eq 1; then sleep 4; fi
echo "active=\$(systemctl is-active xvpn-server) runner=\$(systemctl is-active xvpn-runner)"
if test "$restart_server" -eq 1; then
  for i in 1 2 3 4 5 6 7 8 9 10; do
    if curl -sf -o /dev/null http://127.0.0.1:8080/api/status; then
      clear_maintenance
      break
    fi
    sleep 2
  done
  if curl -sf -o /dev/null http://127.0.0.1:8080/api/status; then
    :
  else
    echo "WARN: API ainda down — flag maintenance permanece activa" >&2
  fi
fi
EOF
}

health_checks() {
  if ! component_in_selected server; then
    return 0
  fi
  remote_ssh '
curl -sf -o /dev/null -w "api_local=%{http_code}\n" http://127.0.0.1:8080/api/status
curl -s -o /dev/null -w "ws_query=%{http_code}\n" "http://127.0.0.1:8080/api/ws?token=nope"
ss -tulnp | grep -E "xvpn-server|smbd" || true
wg show wg0 | head -16
journalctl -u xvpn-server -n 15 --no-pager | tail -15
'
  echo "=== público ==="
  curl -sf -o /dev/null -w "public_api=%{http_code}\n" https://xvpn.ihuull.com/api/status
  curl -s https://xvpn.ihuull.com/ 2>/dev/null | grep -oE 'assets/index-[A-Za-z0-9_-]+\.js' | head -1 || true
}

deploy_remote() {
  local comps_csv
  comps_csv="$(IFS=,; echo "${SELECTED[*]}")"
  echo "=== deploy remote: componentes [$comps_csv] ==="
  remote_ssh "$(remote_build_script "$comps_csv")"
  health_checks
}

deploy_local() {
  if component_in_selected server; then
    build_server_assets "$ROOT"
  fi

  local to_upload=()
  local comp
  for comp in "${SELECTED[@]}"; do
    build_component_local "$comp"
    if needs_upload_local "$comp"; then
      to_upload+=("$comp")
    fi
  done

  if [[ ${#to_upload[@]} -eq 0 ]]; then
    echo "=== nada a enviar (todos os hashes iguais; use --force para forçar) ==="
    return 0
  fi

  echo "=== upload + swap (local): ${to_upload[*]} ==="
  local scp_args=()
  for comp in "${to_upload[@]}"; do
    scp_args+=("$(local_tmp_bin "$comp")")
  done
  scp -C -o ConnectTimeout=15 "${scp_args[@]}" "$HOST:/tmp/"

  local upload_cmds=""
  local restart_server=0
  local restart_runner=0
  for comp in "${to_upload[@]}"; do
    local tmp="${COMPONENT_BIN[$comp]}-new"
    local dest="/opt/xvpn/bin/${COMPONENT_BIN[$comp]}"
    local owner="${COMPONENT_OWNER[$comp]}"
    local group="${COMPONENT_GROUP[$comp]}"
    upload_cmds+="swap_one /tmp/$tmp $dest $owner $group"$'\n'
    [[ "$comp" == server ]] && restart_server=1
    [[ "$comp" == runner ]] && restart_runner=1
  done

  remote_ssh "$(remote_swap_script "$upload_cmds" "$restart_server" "$restart_runner")"

  for comp in "${to_upload[@]}"; do
    rm -f "$(local_tmp_bin "$comp")"
  done

  health_checks
}

resolve_selected
echo "=== deploy ($MODE) componentes: ${SELECTED[*]} ==="
baseline_readonly

case "$MODE" in
  remote) deploy_remote ;;
  local) deploy_local ;;
esac

echo "deploy ok"
