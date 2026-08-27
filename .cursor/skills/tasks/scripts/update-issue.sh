#!/usr/bin/env bash
# Sincroniza issue XGIT rapidamente. Uso:
#   update-issue.sh comment <N> "texto markdown"
#   update-issue.sh body <N> /path/body.md
#   update-issue.sh melhorar <N> "bullet1" "bullet2" ...
set -euo pipefail

REPO="${XGIT_REPO:-xcorp/xvpn}"
CMD="${1:-}"
NUM="${2:-}"

if [[ -z "$CMD" || -z "$NUM" ]]; then
  echo "Uso:" >&2
  echo "  update-issue.sh comment <N> \"markdown\"" >&2
  echo "  update-issue.sh body <N> /path/body.md" >&2
  echo "  update-issue.sh melhorar <N> \"item1\" \"item2\" ..." >&2
  exit 1
fi

case "$CMD" in
  comment)
    BODY="${3:-}"
    if [[ -z "$BODY" ]]; then
      echo "Erro: body vazio" >&2
      exit 1
    fi
    xg issue comment --repo "$REPO" "$NUM" --body "$BODY"
    ;;
  body)
    FILE="${3:-}"
    if [[ ! -f "$FILE" ]]; then
      echo "Erro: ficheiro não encontrado: $FILE" >&2
      exit 1
    fi
    xg issue edit --repo "$REPO" "$NUM" --body-file "$FILE"
    ;;
  melhorar)
    shift 2
    if [[ $# -lt 1 ]]; then
      echo "Erro: passe pelo menos um bullet" >&2
      exit 1
    fi
    TMP=$(mktemp)
    {
      echo "## Como melhorar? (actualizado $(date +%Y-%m-%d))"
      echo
      for item in "$@"; do
        echo "- [ ] $item"
      done
    } >"$TMP"
    xg issue comment --repo "$REPO" "$NUM" --body-file "$TMP"
    rm -f "$TMP"
    ;;
  *)
    echo "Comando desconhecido: $CMD" >&2
    exit 1
    ;;
esac

echo "Issue #$NUM actualizada ($CMD)."
