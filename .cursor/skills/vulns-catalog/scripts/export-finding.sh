#!/usr/bin/env bash
# Export a verified finding JSON (stdin or file) to a catalog markdown file.
# Usage: export-finding.sh [--output-dir DIR] [finding.json]
set -euo pipefail

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
SKILL_DIR=$(cd "$SCRIPT_DIR/.." && pwd)
TEMPLATE="$SKILL_DIR/FINDING.template.md"
OUTPUT_DIR="${CATALOG_ROOT:-.}"

while [ $# -gt 0 ]; do
  case "$1" in
    --output-dir)
      OUTPUT_DIR="$2"
      shift 2
      ;;
    -h|--help)
      echo "Usage: export-finding.sh [--output-dir DIR] [finding.json]" >&2
      exit 0
      ;;
    *)
      break
      ;;
  esac
done

if [ $# -ge 1 ]; then
  FINDING_JSON=$(cat "$1")
else
  FINDING_JSON=$(cat)
fi

if [ -z "$FINDING_JSON" ]; then
  echo "error: empty input (pipe JSON or pass file path)" >&2
  exit 1
fi

export FINDING_JSON
python3 - "$TEMPLATE" "$OUTPUT_DIR" <<'PY'
import json
import os
import re
import sys
from datetime import datetime, timezone
from pathlib import Path

template = Path(sys.argv[1]).read_text(encoding="utf-8")
out_root = Path(sys.argv[2])
data = json.loads(os.environ["FINDING_JSON"])

required = ("project", "title", "verification", "summary", "surface")
for key in required:
    if not str(data.get(key, "")).strip():
        raise SystemExit(f"error: missing required field '{key}'")

blob = json.dumps(data)
for pat in (r"BEGIN\s+(RSA\s+|OPENSSH\s+|EC\s+|DSA\s+)?PRIVATE\s+KEY", r"password\s*=", r"api[_-]?key\s*=", r"Bearer\s+[A-Za-z0-9._-]{20,}"):
    if re.search(pat, blob, re.I):
        raise SystemExit("error: input looks like it contains secrets — sanitize before export")

title = data["title"].strip()
surface = data["surface"].strip().lower()
slug_base = re.sub(r"[^a-z0-9]+", "-", title.lower()).strip("-")[:48] or "finding"
day = datetime.now(timezone.utc).strftime("%Y%m%d")
finding_id = str(data.get("id") or f"{day}-{slug_base}")
slug = finding_id if re.fullmatch(r"[a-z0-9-]+", finding_id) else f"{day}-{slug_base}"

verified_at = data.get("verified_at") or datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
date = verified_at[:10]

severity = data.get("severity") or "high"
tool = data.get("tool") or "verify-probe"
verification = data["verification"]
project = data["project"]
summary = data["summary"].strip()
evidence = (data.get("evidence_sanitized") or summary).strip()

body = template
body = body.replace("YYYYMMDD-slug", slug)
body = body.replace('title: ""', f'title: "{title}"')
body = body.replace("surface: http | infra | wasm | code | secret | other", f"surface: {surface}")
body = body.replace("tool: gosec | govulncheck | npm-audit | verify-probe | other", f"tool: {tool}")
body = body.replace("verification: detected | verified | skipped | failed", f"verification: {verification}")
body = body.replace("severity: critical | high | moderate | low | info", f"severity: {severity}")
body = body.replace("project: org/slug", f"project: {project}")
body = body.replace("date: YYYY-MM-DD", f"date: {date}")
body = re.sub(r"^# Title\s*$", f"# {title}", body, count=1, flags=re.M)
body = re.sub(r"Uma frase\. Sem credenciais.*", summary, body, count=1)
body = re.sub(r"- Repo: `org/slug`", f"- Repo: `{project}`", body, count=1)
body = re.sub(r"```\nHTTP / logs / trecho sem secrets\n```", f"```\n{evidence}\n```", body, count=1)

dest_dir = out_root / "findings" / surface
dest_dir.mkdir(parents=True, exist_ok=True)
dest = dest_dir / f"{slug}.md"
dest.write_text(body, encoding="utf-8")
print(str(dest))
PY

echo "Next: commit in rootkit-lab/vulns clone and open PR on xgit.corp" >&2
