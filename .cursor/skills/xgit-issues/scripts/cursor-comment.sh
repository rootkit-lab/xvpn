#!/usr/bin/env bash
# Publica comentário numa issue XGIT como Cursor (<modelo>).
# Uso: cursor-comment.sh <N> <body.md> [--model NAME] [--repo org/slug]
set -euo pipefail

if [[ $# -lt 2 ]]; then
  echo "Uso: $0 <issue-number> <body.md> [--model NAME] [--repo org/slug]" >&2
  exit 2
fi

num="$1"
body="$2"
shift 2
model="${CURSOR_MODEL:-${CURSOR_AGENT_MODEL:-}}"
repo=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --model) model="${2:-}"; shift 2 ;;
    --repo) repo="${2:-}"; shift 2 ;;
    *) echo "Opção desconhecida: $1" >&2; exit 2 ;;
  esac
done

if [[ ! -f "$body" ]]; then
  echo "Ficheiro não encontrado: $body" >&2
  exit 2
fi

args=(issue comment "$num" --cursor --body-file "$body")
if [[ -n "$model" ]]; then
  args+=(--model "$model")
fi
if [[ -n "$repo" ]]; then
  args+=(--repo "$repo")
fi

xg "${args[@]}"
