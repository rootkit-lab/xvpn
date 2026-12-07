#!/usr/bin/env python3
"""Cria issue XGIT a partir de pedido em linguagem natural (Action issue-draft).

Padrão alinhado a cursor-pr-review.py: Cursor CLI `agent` no runner (sem --trust)
+ `xg tarefa buscar` (dedup) + `xg tarefa nova --body-file`.
Cloud Agents Cursor não clonam o XGIT — não usar runtime cloud.
"""
from __future__ import annotations

import argparse
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import urllib.request
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
AGENT_TIMEOUT_SEC = 15 * 60
DEFAULT_MODEL = "composer-2.5"
INSTALL_URL = "https://cursor.com/install"
TEMPLATE_HINT = REPO_ROOT / "docs" / "templates" / "issue-body.md"

PROMPT = """Redige UMA issue XGIT para o monorepo ihuull/xvpn a partir do pedido abaixo.

Regras:
- NÃO edites ficheiros, NÃO cries commits, NÃO faças push, NÃO corras git write, NÃO invoques xg/gh.
- Responde em português (pt-BR).
- Título Conventional Commits: tipo(escopo opcional): resumo curto.
- Body no template XGIT (secções Objetivo, Contexto, Detalhes, Wireframe, Escopo, Fora de escopo, Riscos, Critério de aceite, Branch, Como melhorar?).
- Se for só backend/ops/CI: Wireframe = `_N/A — sem UI_`.
- Inclui 1–3 quick wins em "Como melhorar?".
- Sem segredos, tokens, chaves ou URLs com credenciais.
- Não inventes números de issue/PR existentes.

Formato OBRIGATÓRIO (exactamente estes cabeçalhos):

### TITLE
<uma linha: tipo(escopo): resumo>

### BODY
<markdown completo da issue, sem o título>

Pedido do utilizador:
{request}

Modelo: {model}
Repo: {repo}
"""


def log(msg: str) -> None:
    print(msg, flush=True)


def env(name: str, default: str = "") -> str:
    return (os.environ.get(name) or default).strip()


def run(
    argv: list[str],
    *,
    cwd: Path | None = None,
    timeout: int | None = None,
    check: bool = False,
    env_map: dict[str, str] | None = None,
) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        argv,
        cwd=str(cwd) if cwd else None,
        text=True,
        capture_output=True,
        timeout=timeout,
        check=check,
        stdin=subprocess.DEVNULL,
        env=env_map,
    )


def strip_ansi(text: str) -> str:
    return re.sub(r"\x1b\[[0-9;]*[A-Za-z]", "", text)


def ensure_xg(explicit: str) -> str:
    if explicit:
        path = Path(explicit)
        if not path.is_file():
            raise FileNotFoundError(f"xg não encontrado: {explicit}")
        return str(path)
    found = shutil.which("xg")
    if found:
        return found
    raise RuntimeError("xg não encontrado no PATH (esperado na imagem de CI / setup-xg)")


def ensure_agent() -> str:
    found = shutil.which("agent")
    if found:
        return found
    for cand in (
        Path.home() / ".cursor" / "bin" / "agent",
        Path.home() / ".local" / "bin" / "agent",
    ):
        if cand.is_file():
            return str(cand)
    log(f"a instalar Cursor CLI de {INSTALL_URL}")
    script = Path(os.environ.get("RUNNER_TEMP") or tempfile.gettempdir()) / "cursor-install.sh"
    with urllib.request.urlopen(INSTALL_URL, timeout=60) as resp:
        script.write_bytes(resp.read())
    script.chmod(0o755)
    proc = run(["bash", str(script)], timeout=180)
    if proc.returncode != 0:
        raise RuntimeError((proc.stderr or proc.stdout or "install Cursor CLI falhou").strip())
    os.environ["PATH"] = (
        f"{Path.home() / '.cursor' / 'bin'}:{Path.home() / '.local' / 'bin'}:"
        + os.environ.get("PATH", "")
    )
    found = shutil.which("agent")
    if found:
        return found
    for cand in (
        Path.home() / ".cursor" / "bin" / "agent",
        Path.home() / ".local" / "bin" / "agent",
    ):
        if cand.is_file():
            return str(cand)
    raise FileNotFoundError("binário agent não ficou no PATH após o install")


def agent_subprocess_env() -> dict[str, str]:
    env_map = os.environ.copy()
    for key in (
        "XGIT_TOKEN",
        "GITHUB_TOKEN",
        "GH_TOKEN",
        "XVPN_PUBLISH_TOKEN",
        "ACTIONS_RUNTIME_TOKEN",
    ):
        env_map.pop(key, None)
    return env_map


def run_agent(agent: str, prompt: str, model: str) -> str:
    argv = [agent, "-p", prompt, "--model", model, "--output-format", "text"]
    log(f"a correr {' '.join(argv[:4])} … (timeout {AGENT_TIMEOUT_SEC}s)")
    proc = run(
        argv,
        cwd=REPO_ROOT,
        timeout=AGENT_TIMEOUT_SEC,
        env_map=agent_subprocess_env(),
    )
    out = strip_ansi((proc.stdout or "").strip())
    err = strip_ansi((proc.stderr or "").strip())
    if proc.returncode != 0:
        raise RuntimeError(err or out or f"agent exit {proc.returncode}")
    if not out:
        raise RuntimeError(err or "agent não escreveu texto")
    return out


def reset_worktree() -> None:
    run(["git", "checkout", "--", "."], cwd=REPO_ROOT)
    run(["git", "clean", "-fd"], cwd=REPO_ROOT)


def parse_draft(text: str) -> tuple[str, str]:
    """Extrai TITLE e BODY do formato obrigatório do agent."""
    text = strip_ansi(text.strip())
    if not text:
        raise ValueError("resposta vazia")
    m = re.search(
        r"(?is)###\s*TITLE\s*\n(?P<title>.+?)\n\s*###\s*BODY\s*\n(?P<body>.+)\Z",
        text,
    )
    if not m:
        raise ValueError("formato inválido: falta ### TITLE / ### BODY")
    title = " ".join(m.group("title").strip().splitlines()).strip()
    body = m.group("body").strip()
    if not title:
        raise ValueError("TITLE vazio")
    if not body:
        raise ValueError("BODY vazio")
    # remove fences acidentais à volta do body
    if body.startswith("```") and body.endswith("```"):
        body = re.sub(r"^```(?:markdown|md)?\n?", "", body)
        body = re.sub(r"\n?```$", "", body).strip()
    return title, body


def decode_search(raw: str) -> list[dict]:
    raw = raw.strip()
    if not raw:
        return []
    data = json.loads(raw)
    if isinstance(data, dict):
        items = data.get("items")
        if items is None:
            return []
        if isinstance(items, list):
            return [x for x in items if isinstance(x, dict)]
    if isinstance(data, list):
        return [x for x in data if isinstance(x, dict)]
    return []


def dedup_open(xg: str, repo: str, request: str) -> list[dict]:
    """Procura issues abertas semelhantes; devolve matches open."""
    # query curta: primeiras palavras úteis
    words = re.findall(r"[A-Za-z0-9_\-/]{3,}", request)
    query = " ".join(words[:12]) or request[:80]
    proc = run(
        [xg, "tarefa", "buscar", query, "--limit", "15", "--repo", repo],
        cwd=REPO_ROOT,
        timeout=60,
    )
    if proc.returncode != 0:
        log(f"tarefa buscar avisou: {(proc.stderr or proc.stdout or '').strip()}")
        return []
    try:
        items = decode_search(proc.stdout)
    except (ValueError, json.JSONDecodeError) as exc:
        log(f"tarefa buscar JSON inválido: {exc}")
        return []
    open_items = [i for i in items if str(i.get("status") or "").lower() == "open"]
    return open_items


def create_issue(xg: str, repo: str, title: str, body: str) -> dict:
    with tempfile.NamedTemporaryFile(
        "w", encoding="utf-8", suffix=".md", delete=False
    ) as tmp:
        tmp.write(body if body.endswith("\n") else body + "\n")
        path = tmp.name
    try:
        proc = run(
            [
                xg,
                "tarefa",
                "nova",
                title,
                "--body-file",
                path,
                "--repo",
                repo,
            ],
            cwd=REPO_ROOT,
            timeout=120,
        )
        if proc.returncode != 0:
            raise RuntimeError((proc.stderr or proc.stdout or "xg tarefa nova falhou").strip())
        out = (proc.stdout or "").strip()
        if not out:
            return {"title": title, "raw": ""}
        try:
            data = json.loads(out)
            if isinstance(data, dict):
                return data
        except json.JSONDecodeError:
            pass
        return {"title": title, "raw": out}
    finally:
        Path(path).unlink(missing_ok=True)


def main() -> int:
    parser = argparse.ArgumentParser(description="Cursor agent → xg tarefa nova (issue-draft)")
    parser.add_argument("--prompt", default=env("ISSUE_DRAFT_PROMPT"), help="pedido em linguagem natural")
    parser.add_argument("--repo", default=env("XGIT_REPO") or env("GITHUB_REPOSITORY") or "xcorp/xvpn")
    parser.add_argument("--model", default=env("CURSOR_MODEL") or DEFAULT_MODEL)
    parser.add_argument("--xg", default="", help="path do binário xg")
    parser.add_argument("--dry-run", action="store_true", help="imprime TITLE/BODY sem criar")
    parser.add_argument(
        "--from-file",
        default="",
        help="usar texto já gerado (skip agent) — testes / smoke",
    )
    parser.add_argument(
        "--force",
        action="store_true",
        help="criar mesmo se dedup encontrar issues abertas",
    )
    args = parser.parse_args()

    if env("ISSUE_DRAFT_DRY_RUN").lower() in {"1", "true", "yes"}:
        args.dry_run = True

    request = (args.prompt or "").strip()
    if not request:
        log("prompt vazio — skip.")
        return 0

    if not env("CURSOR_API_KEY") and not args.from_file:
        log("CURSOR_API_KEY ausente — skip (job verde).")
        return 0
    if not env("XGIT_TOKEN") and not args.dry_run:
        log("XGIT_TOKEN ausente — skip (não dá para criar issue).")
        return 0

    try:
        xg = ensure_xg(args.xg)
    except (OSError, RuntimeError) as exc:
        log(f"xg: {exc}")
        return 1

    open_hits = dedup_open(xg, args.repo, request)
    if open_hits and not args.force:
        log(f"dedup: {len(open_hits)} issue(s) aberta(s) semelhantes — abort (use --force para ignorar):")
        for item in open_hits[:8]:
            num = item.get("number")
            title = item.get("title") or ""
            log(f"  #{num}: {title[:100]}")
        return 0

    draft_text = ""
    if args.from_file:
        draft_text = Path(args.from_file).read_text(encoding="utf-8")
    else:
        prompt = PROMPT.format(request=request, model=args.model, repo=args.repo)
        if TEMPLATE_HINT.is_file():
            # hint curto — não embutir template inteiro (custa tokens)
            prompt += "\nTemplate canónico no repo: docs/templates/issue-body.md\n"
        try:
            agent = ensure_agent()
            draft_text = run_agent(agent, prompt, args.model)
        except (OSError, RuntimeError, subprocess.TimeoutExpired) as exc:
            log(f"agent: {exc}")
            return 0
        finally:
            reset_worktree()

    try:
        title, body = parse_draft(draft_text)
    except ValueError as exc:
        log(f"parse draft: {exc}")
        log("--- resposta bruta (truncada) ---")
        log(draft_text[:2000])
        return 0

    log(f"TITLE: {title}")
    if args.dry_run:
        log("--- BODY (dry-run) ---")
        log(body)
        log("--- fim dry-run (não criei issue) ---")
        return 0

    try:
        created = create_issue(xg, args.repo, title, body)
    except (OSError, RuntimeError) as exc:
        log(f"criar issue: {exc}")
        return 1

    num = created.get("number")
    log(f"issue criada #{num}: {created.get('title') or title}")
    if num:
        log(f"https://xgit.corp.ihuull.com/{args.repo}/issues/{num}")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except subprocess.TimeoutExpired:
        log("timeout — skip para não deixar o job vermelho.")
        reset_worktree()
        sys.exit(0)
