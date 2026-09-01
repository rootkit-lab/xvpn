#!/usr/bin/env bash
# Publica comentário numa discussion XGIT como Cursor (modelo).
set -euo pipefail

usage() {
  echo "Usage: cursor-comment.sh <discussion#> <body-file> [--model NAME] [--repo org/slug]" >&2
  exit 2
}

[[ $# -ge 2 ]] || usage

num="$1"
body_file="$2"
shift 2

model="${CURSOR_MODEL:-${CURSOR_AGENT_MODEL:-}}"
repo_args=()

while [[ $# -gt 0 ]]; do
  case "$1" in
    --model)
      [[ $# -ge 2 ]] || usage
      model="$2"
      shift 2
      ;;
    --repo)
      [[ $# -ge 2 ]] || usage
      repo_args=(--repo "$2")
      shift 2
      ;;
    *)
      usage
      ;;
  esac
done

[[ -f "$body_file" ]] || { echo "body file not found: $body_file" >&2; exit 2; }

args=(discussion comment "$num" --cursor --body-file "$body_file" "${repo_args[@]}")
if [[ -n "$model" ]]; then
  args+=(--model "$model")
fi

exec xg "${args[@]}"
