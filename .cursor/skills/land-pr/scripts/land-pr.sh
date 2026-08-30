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
printf '%s\n' "$view" | jq -r '"\(.title // "")\n\(.html_url // .url // "")\nstatus=\(.status) can_merge=\(.can_merge) checks_block=\(.checks_block // "") head=\(.headRefName // .source_branch)"'
head_ref="$(printf '%s\n' "$view" | jq -r '.headRefName // .source_branch // empty')"
html_url="$(printf '%s\n' "$view" | jq -r '.html_url // .url // empty')"
desc="$(printf '%s\n' "$view" | jq -r '.description // empty' | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"

if [ -z "$desc" ]; then
  echo >&2
  echo "Erro: PR #$pr sem descrição. O squash-merge usa o título+corpo; descreva o trabalho antes do land." >&2
  echo "  xg pr edit $pr --body-file /tmp/pr-body.md" >&2
  echo "  ou na UI: ${html_url:-xgit}/conversation" >&2
  exit 1
fi

echo
echo "=== Conversation (revisar antes do merge) ==="
if ! reviews_json="$(xg pr reviews "$pr" 2>/dev/null)"; then
  echo "Aviso: não foi possível listar reviews (atualize o xg: server/deploy/install-xg.sh)." >&2
  reviews_json='{"items":[]}'
fi
count="$(printf '%s\n' "$reviews_json" | jq -r '(.items // []) | length')"
changes="$(printf '%s\n' "$reviews_json" | jq -r '[.items[]? | select(.state=="request_changes")] | length')"
printf '%s\n' "$reviews_json" | jq -r '
  (.items // [])
  | if length==0 then "  (nenhuma conversa / review ainda)"
    else .[] | "  #\(.id) @\(.author) [\(.state)] \((.body // "") | gsub("\n"; " ") | .[0:120])"
    end
'
echo
echo "Revise e responda conversas antes do merge:"
echo "  UI:  $html_url"
echo "  CLI: xg pr comment $pr --body \"…\""
echo "       xg pr reply $pr --to <id> --body \"…\""
echo "       xg pr edit $pr --body-file …"
if [ "$changes" != "0" ]; then
  echo >&2
  echo "Erro: há $changes review(s) com request_changes. Responda/corrija antes do land (ou aprove após o fix)." >&2
  exit 5
fi
if [ "$count" != "0" ]; then
  echo "( $count item(ns) na conversation — confirme na UI se algo ficou pendente )"
fi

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
