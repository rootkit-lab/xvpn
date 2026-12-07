#!/bin/bash
# Lista as PRs de release abertas pelo release-please no XGIT, com changelog pendente.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../../../.." && pwd)"
cd "$ROOT"

if ! command -v xg >/dev/null 2>&1; then
  echo "xg não encontrado. Instale: server/deploy/install-xg.sh" >&2
  exit 1
fi

echo "Consultando PRs de release no XGIT (label: autorelease: pending)..."
echo

if ! out="$(xg pr list --state open --json number,title,headRefName,body,url,labels 2>/dev/null)"; then
  echo "(fallback: xg pr list texto)"
  xg pr list --state open || true
  echo
  echo "Filtre manualmente PRs com label autorelease: pending / título chore(main): release."
  exit 0
fi

export RELEASE_STATUS_JSON="$out"
python3 - <<'PY'
import json, os, sys

raw = os.environ.get("RELEASE_STATUS_JSON") or ""
try:
    prs = json.loads(raw)
except Exception:
    print("(fallback: JSON inválido — use xg pr list)")
    sys.exit(0)

if not isinstance(prs, list):
    print("(fallback: formato inesperado)")
    sys.exit(0)

pending = []
for pr in prs:
    labels = pr.get("labels") or []
    names = []
    for lab in labels:
        if isinstance(lab, dict):
            names.append((lab.get("name") or "").lower())
        else:
            names.append(str(lab).lower())
    title = (pr.get("title") or "").lower()
    joined = " ".join(names)
    if "autorelease: pending" in names or "autorelease" in joined or "release" in title:
        pending.append(pr)

if not pending:
    print("Nenhuma PR de release pendente.")
    print("Isso significa: todos os componentes estão na última versão publicada, ou o")
    print("workflow release-please ainda não rodou no XGIT (GraphQL 69.4 feito — ver")
    print("skill xgit-github-graphql / runner ProjectEnv).")
    sys.exit(0)

for pr in pending:
    print("=" * 70)
    print(f"#{pr.get('number')} — {pr.get('title')}")
    print(f"Branch: {pr.get('headRefName') or pr.get('head') or '?'}")
    url = pr.get("url") or ""
    if url:
        print(f"URL: {url}")
    print()
    body = pr.get("body") or ""
    print(body[:1500])
    if len(body) > 1500:
        print("... (truncado)")
    print()
PY
