#!/bin/bash
# Hook afterFileEdit — valida frontmatter de skills/agents Cursor (Fase 73.3).
# Dry-run: só reporta drift em stderr; nunca bloqueia edição nem reescreve ficheiros.

input=$(cat)
file_path=$(echo "$input" | jq -r '.file_path // .path // empty' 2>/dev/null)

if [ -z "$file_path" ] || [ ! -f "$file_path" ]; then
  echo '{"continue": true}'
  exit 0
fi

case "$file_path" in
  .cursor/skills/*/SKILL.md|*/.cursor/skills/*/SKILL.md|.cursor/agents/*.md|*/.cursor/agents/*.md) ;;
  *) echo '{"continue": true}'; exit 0 ;;
esac

repo_root=$(git -C "$(dirname "$file_path")" rev-parse --show-toplevel 2>/dev/null || true)
if [ -z "$repo_root" ]; then
  echo '{"continue": true}'
  exit 0
fi

agents_md="$repo_root/AGENTS.md"
result=$(python3 - "$file_path" "$agents_md" <<'PY'
import re
import sys
from pathlib import Path

path = Path(sys.argv[1])
agents_path = Path(sys.argv[2])
text = path.read_text(encoding="utf-8", errors="replace")

if not text.startswith("---"):
    print("ERR:missing frontmatter delimiters")
    sys.exit(0)

parts = text.split("---", 2)
if len(parts) < 3:
    print("ERR:incomplete frontmatter")
    sys.exit(0)

fm = parts[1]
name_m = re.search(r"^name:\s*(.+)$", fm, re.M)
desc_m = re.search(r"^description:\s*(.+)$", fm, re.M)
name = (name_m.group(1).strip().strip('"').strip("'") if name_m else "")
desc = (desc_m.group(1).strip().strip('"').strip("'") if desc_m else "")

if not name:
    print("ERR:missing name in frontmatter")
    sys.exit(0)
if not desc:
    print("ERR:missing description in frontmatter")
    sys.exit(0)
if not re.fullmatch(r"[a-z0-9]+(?:-[a-z0-9]+)*", name):
    print(f"ERR:name '{name}' is not kebab-case")
    sys.exit(0)

if agents_path.is_file():
    agents = agents_path.read_text(encoding="utf-8", errors="replace")
    if name not in agents and f"`{name}`" not in agents:
        print(f"DRIFT:{name}")
        sys.exit(0)

print(f"OK:{name}")
PY
)

case "$result" in
  OK:*)
    echo "[skills-auto-update] OK: ${result#OK:}" >&2
    ;;
  DRIFT:*)
    echo "[skills-auto-update] DRIFT: '${result#DRIFT:}' not listed in AGENTS.md — add manually" >&2
    ;;
  ERR:*)
    echo "[skills-auto-update] WARN: ${result#ERR:}" >&2
    ;;
esac

echo '{"continue": true}'
