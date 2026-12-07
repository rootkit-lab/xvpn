#!/bin/bash
# Envia a branch atual e abre um Pull Request no XGIT com título Conventional Commits.
# Uso: ship-pr.sh "<tipo>(<escopo>): <título>" ["<corpo opcional>"]
set -euo pipefail

if [ $# -lt 1 ]; then
  echo 'Uso: ship-pr.sh "<tipo>(<escopo>): <título Conventional Commits>" ["<corpo opcional>"]' >&2
  exit 1
fi
title="$1"
body="${2:-}"

if ! command -v xg >/dev/null 2>&1; then
  echo "Erro: xg não encontrado no PATH. Instale com server/deploy/install-xg.sh" >&2
  exit 1
fi
if ! command -v jq >/dev/null 2>&1; then
  echo "Erro: jq é necessário para parsear a saída JSON do xg." >&2
  exit 1
fi

current_branch=$(git rev-parse --abbrev-ref HEAD)

if echo "$current_branch" | grep -qE '^(main|master)$'; then
  echo "Erro: você está em '$current_branch'. Crie uma branch de trabalho primeiro (skill start-task)." >&2
  exit 1
fi

if [ -n "$(git status --porcelain)" ]; then
  echo "Erro: há mudanças não commitadas. Commite tudo antes de abrir o PR." >&2
  git status --short >&2
  exit 1
fi

conventional_pattern='^(feat|fix|chore|docs|refactor|test|security|perf)(\([a-zA-Z0-9_-]+\))?!?: .+'
if ! echo "$title" | grep -qE "$conventional_pattern"; then
  echo "Erro: título '$title' não parece seguir Conventional Commits." >&2
  echo "Formato esperado: <tipo>(<escopo opcional>)[!]: <descrição> — tipos: feat, fix, chore, docs, refactor, test, security, perf" >&2
  exit 1
fi

cat <<'EOF'
=====================================================================
Checklist pré-PR (CONTRIBUTING.md § Antes de abrir PR / finalizar uma tarefa)
Confira cada item ANTES de continuar (Ctrl+C para abortar e ajustar):
  [ ] gofmt/go vet limpos no código Go alterado
  [ ] Lint/format do frontend (eslint/prettier) limpos quando aplicável
  [ ] Nenhum segredo (chave privada, token, senha) commitado
  [ ] Nenhum artefato de build commitado (ver PLAN.md §11.1)
  [ ] Nenhuma porta/serviço novo exposto sem registro em PLAN.md §5
  [ ] Checkboxes relevantes do ROADMAP.md atualizados
  [ ] Se mexeu em Samba/FileBrowser/firewall: rodou vps-security-audit
=====================================================================
EOF

echo "Checando auth XGIT..."
xg auth status

echo "Enviando branch '$current_branch'..."
git push -u origin "$current_branch"

echo "Abrindo Pull Request no XGIT..."
tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT
base="$(xg repo view | jq -r '.default_branch // "main"')"
if [ -z "$base" ] || [ "$base" = "null" ]; then
  base="main"
fi
if [ -n "$body" ]; then
  xg pr create --title "$title" --body "$body" --base "$base" --head "$current_branch" >"$tmp"
else
  xg pr create --title "$title" --body "" --base "$base" --head "$current_branch" >"$tmp"
fi
num=$(jq -r '.number // empty' "$tmp")
url=$(jq -r '.html_url // empty' "$tmp")
if [ -z "$num" ]; then
  echo "Erro: xg pr create não retornou number:" >&2
  cat "$tmp" >&2
  exit 1
fi
echo "PR #$num"
[ -n "$url" ] && echo "$url"
cat "$tmp"
