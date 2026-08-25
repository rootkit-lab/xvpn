#!/bin/bash
# Squash-merge de uma PR na main no XGIT e sincroniza o clone local.
# Uso: land-pr.sh [número-do-PR]
set -euo pipefail

if ! command -v xg >/dev/null 2>&1; then
  echo "Erro: xg não encontrado no PATH. Instale com server/deploy/install-xg.sh" >&2
  exit 1
fi
if ! command -v jq >/dev/null 2>&1; then
  echo "Erro: jq é necessário para parsear a saída JSON do xg." >&2
  exit 1
fi

xg auth status

if [ $# -ge 1 ]; then
  pr="$1"
else
  branch=$(git rev-parse --abbrev-ref HEAD)
  pr="$(xg pr list --state open | jq -r --arg b "$branch" '
    (.items // .)
    | if type=="array" then . else [] end
    | map(select((.source_branch // .headRefName) == $b))
    | .[0].number // empty
  ')"
fi

if [ -z "$pr" ] || [ "$pr" = "null" ]; then
  echo "Erro: nenhum PR associado a esta branch. Passe o número: land-pr.sh 61" >&2
  exit 1
fi

echo "=== PR #$pr ==="
view="$(xg pr view "$pr")"
echo "$view" | jq -r '"\(.title // "")\n\(.html_url // .url // "")\nstatus=\(.status) can_merge=\(.can_merge) checks_block=\(.checks_block // "") head=\(.headRefName // .source_branch)"'
head_ref="$(echo "$view" | jq -r '.headRefName // .source_branch // empty')"

echo
echo "=== CI (watch) ==="
set +e
xg actions list --mr "$pr" --watch
watch_rc=$?
set -e
if [ "$watch_rc" -eq 6 ]; then
  echo "Erro: checks falharam. Corrija o CI ou (somente com autorização humana) use: xg pr merge $pr --squash --admin --delete-branch" >&2
  exit 6
fi
if [ "$watch_rc" -eq 7 ]; then
  echo "Erro: timeout aguardando checks." >&2
  exit 7
fi
if [ "$watch_rc" -ne 0 ]; then
  echo "Erro: xg actions list --watch falhou (exit $watch_rc)." >&2
  exit "$watch_rc"
fi

echo
echo "=== Squash merge ==="
xg pr merge "$pr" --squash --delete-branch

echo
echo "=== Sync main ==="
default_branch="$(xg repo view | jq -r '.default_branch // "main"')"
if [ -z "$default_branch" ] || [ "$default_branch" = "null" ]; then
  default_branch="main"
fi
git checkout "$default_branch"
git pull --ff-only
if [ -n "$head_ref" ]; then
  git branch -D "$head_ref" 2>/dev/null || true
fi
git log -1 --oneline
git status -sb
