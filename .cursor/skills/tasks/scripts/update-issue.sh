#!/usr/bin/env bash
# Sincroniza issue XGIT + board Backlog (#1). Uso:
#   update-issue.sh comment <N> "markdown"
#   update-issue.sh body <N> /path/body.md
#   update-issue.sh melhorar <N> "bullet1" "bullet2" ...
#   update-issue.sh assign <N> <user>[,user2]
#   update-issue.sh board <N> <Todo|"In Progress"|Done>
#   update-issue.sh start <N> [--assign user]   # In Progress + comment
#   update-issue.sh done <N> [--close]          # Done + comment (+ close issue)
set -euo pipefail

REPO="${XGIT_REPO:-xcorp/xvpn}"
PROJECT="${XGIT_PROJECT:-1}"
CMD="${1:-}"
NUM="${2:-}"

project_item_id() {
  local issue_num="$1"
  xg project view "$PROJECT" --repo "$REPO" | jq -r --argjson n "$issue_num" '
    (.items // [])[] | select(.issue == $n) | .id // empty' | head -1
}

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
  assign)
    USERS="${3:-}"
    if [[ -z "$USERS" ]]; then
      echo "Erro: passe user(s)" >&2
      exit 1
    fi
    xg issue edit --repo "$REPO" "$NUM" --assignee "$USERS"
    ;;
  board)
    COL="${3:-}"
    if [[ -z "$COL" ]]; then
      echo "Erro: coluna (Todo | In Progress | Done)" >&2
      exit 1
    fi
    ITEM=$(project_item_id "$NUM")
    if [[ -z "$ITEM" ]]; then
      echo "Erro: issue #$NUM não está no project $PROJECT" >&2
      exit 1
    fi
    xg project item move "$PROJECT" "$ITEM" --column "$COL" --repo "$REPO"
    ;;
  start)
    shift 2
    ASSIGNEE=""
    while [[ $# -gt 0 ]]; do
      case "$1" in
        --assign) ASSIGNEE="${2:-}"; shift 2 ;;
        *) echo "Opção desconhecida: $1" >&2; exit 1 ;;
      esac
    done
    xg issue comment --repo "$REPO" "$NUM" --body "## In Progress ($(date +%Y-%m-%d))

Agente a trabalhar nesta issue."
    if [[ -n "$ASSIGNEE" ]]; then
      xg issue edit --repo "$REPO" "$NUM" --assignee "$ASSIGNEE"
    fi
    ITEM=$(project_item_id "$NUM")
    if [[ -n "$ITEM" ]]; then
      xg project item move "$PROJECT" "$ITEM" --column "In Progress" --repo "$REPO"
    fi
    ;;
  done)
    shift 2
    CLOSE=0
    while [[ $# -gt 0 ]]; do
      case "$1" in
        --close) CLOSE=1; shift ;;
        *) echo "Opção desconhecida: $1" >&2; exit 1 ;;
      esac
    done
    xg issue comment --repo "$REPO" "$NUM" --body "## Done ($(date +%Y-%m-%d))

Critérios de aceite cumpridos."
    ITEM=$(project_item_id "$NUM")
    if [[ -n "$ITEM" ]]; then
      xg project item move "$PROJECT" "$ITEM" --column "Done" --repo "$REPO"
    fi
    if [[ "$CLOSE" -eq 1 ]]; then
      xg issue close --repo "$REPO" "$NUM"
    fi
    ;;
  *)
    if [[ -z "$CMD" || -z "$NUM" ]]; then
      echo "Uso:" >&2
      echo "  update-issue.sh comment <N> \"markdown\"" >&2
      echo "  update-issue.sh body <N> /path/body.md" >&2
      echo "  update-issue.sh melhorar <N> \"item1\" \"item2\" ..." >&2
      echo "  update-issue.sh assign <N> <user>[,user2]" >&2
      echo "  update-issue.sh board <N> <Todo|In Progress|Done>" >&2
      echo "  update-issue.sh start <N> [--assign user]" >&2
      echo "  update-issue.sh done <N> [--close]" >&2
      exit 1
    fi
    echo "Comando desconhecido: $CMD" >&2
    exit 1
    ;;
esac

echo "Issue #$NUM actualizada ($CMD)."
