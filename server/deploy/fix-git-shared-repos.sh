#!/usr/bin/env bash
# Aplica core.sharedRepository=group e permissões g+rwX em todos os bare repos.
# Uso no VPS (como root): server/deploy/fix-git-shared-repos.sh [--dry-run]
set -euo pipefail

ROOT="${XVPN_GIT_DIR:-/opt/xvpn/data/git}"
DRY=0
[[ "${1:-}" == "--dry-run" ]] && DRY=1

if [[ ! -d "$ROOT" ]]; then
  echo "Erro: $ROOT não existe" >&2
  exit 1
fi

mapfile -t repos < <(find "$ROOT" -name '*.git' -type d | sort)
if [[ ${#repos[@]} -eq 0 ]]; then
  echo "Nenhum bare repo em $ROOT"
  exit 0
fi

echo "Repos: ${#repos[@]} em $ROOT"
for dir in "${repos[@]}"; do
  echo "== $dir"
  if [[ $DRY -eq 1 ]]; then
    git --git-dir="$dir" config core.sharedRepository || true
    stat -c '%a %U:%G' "$dir/objects" 2>/dev/null || true
    continue
  fi
  git --git-dir="$dir" config core.sharedRepository group
  chmod -R g+rwX "$dir"
  find "$dir" -type d -exec chmod g+s {} +
done
echo "OK"
