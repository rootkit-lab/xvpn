#!/usr/bin/env python3
"""Assign RoleBot → Cursor agent implementa issue e abre PR (Action assign-agent).

Padrão alinhado a cursor-issue-draft.py / cursor-pr-review.py:
Cursor CLI `agent` no runner + `xg` (comentários com --cursor / agent_label).
Cloud Agents Cursor não clonam o XGIT — não usar runtime cloud.

Atualiza IssueAgentRun via PATCH /api/projects/:org/:slug/agent-runs/:id
quando XGIT_TOKEN estiver disponível.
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
import urllib.error
import urllib.request
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
AGENT_TIMEOUT_SEC = 60 * 60
DEFAULT_MODEL = "composer-2.5"
INSTALL_URL = "https://cursor.com/install"
XGIT_URL_DEFAULT = "https://xgit.corp.ihuull.com"

PROMPT = """Implementa a issue XGIT abaixo neste monorepo (clone local).

Regras:
- Lê AGENTS.md e o contexto da issue antes de editar.
- Faz alterações mínimas e focadas no critério de aceite.
- NÃO commits secrets, tokens, chaves ou .env com credenciais.
- Cria/usa a branch feat/{issue_number}-… (kebab-case curto do título).
- Commits Conventional Commits em português ou inglês curto.
- NÃO faças `git push` nem `xg pr create` — o wrapper CI trata disso.
- NÃO cries walls de Progress/logs na issue; o wrapper posta progresso no PR e checklist na issue.
- No fim, imprime um resumo curto do que mudou (markdown).

Issue #{issue_number}
Título: {title}

Body:
{body}

Modelo: {model}
Repo: {repo}
Run: {run_id}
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
    # --print tem acesso a write/shell; --force/--trust para headless no runner.
    argv = [
        agent,
        "-p",
        prompt,
        "--model",
        model,
        "--output-format",
        "text",
        "--force",
        "--trust",
        "--workspace",
        str(REPO_ROOT),
    ]
    log(f"a correr agent -p --model {model} … (timeout {AGENT_TIMEOUT_SEC}s)")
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
    return out or err or "(sem output)"


def slugify(title: str, issue: int) -> str:
    raw = re.sub(r"[^a-zA-Z0-9]+", "-", title.lower()).strip("-")
    parts = [p for p in raw.split("-") if p][:6]
    base = "-".join(parts) or "assign"
    return f"feat/{issue}-{base}"[:80].rstrip("-")


def load_issue(xg: str, repo: str, number: int) -> dict:
    proc = run([xg, "issue", "view", str(number), "--repo", repo], cwd=REPO_ROOT, timeout=60)
    if proc.returncode != 0:
        raise RuntimeError((proc.stderr or proc.stdout or "xg issue view falhou").strip())
    data = json.loads(proc.stdout)
    if not isinstance(data, dict):
        raise RuntimeError("issue view JSON inválido")
    return data


def comment_issue(xg: str, repo: str, number: int, body: str, model: str) -> None:
    with tempfile.NamedTemporaryFile("w", encoding="utf-8", suffix=".md", delete=False) as tmp:
        tmp.write(body if body.endswith("\n") else body + "\n")
        path = tmp.name
    try:
        proc = run(
            [
                xg,
                "issue",
                "comment",
                str(number),
                "--body-file",
                path,
                "--cursor",
                "--model",
                model,
                "--repo",
                repo,
            ],
            cwd=REPO_ROOT,
            timeout=60,
        )
        if proc.returncode != 0:
            log(f"issue comment avisou: {(proc.stderr or proc.stdout or '').strip()}")
    finally:
        Path(path).unlink(missing_ok=True)


def comment_pr(xg: str, repo: str, pr_number: int, body: str, model: str) -> None:
    with tempfile.NamedTemporaryFile("w", encoding="utf-8", suffix=".md", delete=False) as tmp:
        tmp.write(body if body.endswith("\n") else body + "\n")
        path = tmp.name
    try:
        proc = run(
            [
                xg,
                "pr",
                "comment",
                str(pr_number),
                "--body-file",
                path,
                "--cursor",
                "--model",
                model,
                "--repo",
                repo,
            ],
            cwd=REPO_ROOT,
            timeout=60,
        )
        if proc.returncode != 0:
            log(f"pr comment avisou: {(proc.stderr or proc.stdout or '').strip()}")
    finally:
        Path(path).unlink(missing_ok=True)


FORBIDDEN_PATH_RE = re.compile(
    r"(^|/)\.env($|\.)|(^|/)id_rsa|(^|/)id_ed25519|\.pem$|\.ppk$|credentials\.json$"
    r"|secret|passwd|\.key$",
    re.I,
)


def list_dirty_paths() -> list[str]:
    proc = run(["git", "status", "--porcelain", "-uall"], cwd=REPO_ROOT)
    paths: list[str] = []
    for line in (proc.stdout or "").splitlines():
        if not line.strip():
            continue
        entry = line[3:]
        if " -> " in entry:
            entry = entry.split(" -> ", 1)[1]
        paths.append(entry.strip())
    return paths


def assert_worktree_hygiene(paths: list[str] | None = None) -> list[str]:
    """Fail clearly on secrets / unexpected junk before commit+push."""
    dirty = paths if paths is not None else list_dirty_paths()
    bad = [p for p in dirty if FORBIDDEN_PATH_RE.search(p)]
    if bad:
        raise RuntimeError(
            "worktree hygiene: ficheiros proibidos no dirty tree: " + ", ".join(bad[:20])
        )
    return dirty


def mark_issue_checklist(xg: str, repo: str, number: int, body: str) -> str:
    """Mark unchecked checklist items as done when agent finished."""
    if not body:
        return body
    updated, n = re.subn(r"(?m)^(\s*[-*]\s+)\[ \]", r"\1[x]", body)
    if n == 0:
        return body
    with tempfile.NamedTemporaryFile("w", encoding="utf-8", suffix=".md", delete=False) as tmp:
        tmp.write(updated if updated.endswith("\n") else updated + "\n")
        path = tmp.name
    try:
        proc = run(
            [xg, "issue", "edit", str(number), "--body-file", path, "--repo", repo],
            cwd=REPO_ROOT,
            timeout=60,
        )
        if proc.returncode != 0:
            log(f"issue checklist edit avisou: {(proc.stderr or proc.stdout or '').strip()}")
            return body
        log(f"checklist: marcou {n} item(ns) na issue #{number}")
        return updated
    finally:
        Path(path).unlink(missing_ok=True)


def patch_run(repo: str, run_id: str, payload: dict) -> None:
    token = env("XGIT_TOKEN")
    if not token or not run_id:
        log("patch_run skip (sem XGIT_TOKEN ou run_id)")
        return
    base = env("XGIT_URL") or XGIT_URL_DEFAULT
    url = f"{base.rstrip('/')}/api/projects/{repo}/agent-runs/{run_id}"
    req = urllib.request.Request(
        url,
        data=json.dumps(payload).encode("utf-8"),
        headers={
            "Authorization": f"Bearer {token}",
            "Content-Type": "application/json",
            "Accept": "application/json",
        },
        method="PATCH",
    )
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            log(f"patch run {run_id}: HTTP {resp.status}")
    except urllib.error.HTTPError as exc:
        body = exc.read().decode("utf-8", errors="replace")[:300]
        log(f"patch run HTTP {exc.code}: {body}")
    except Exception as exc:  # noqa: BLE001
        log(f"patch run falhou: {exc}")


def ensure_branch(branch: str) -> None:
    cur = run(["git", "rev-parse", "--abbrev-ref", "HEAD"], cwd=REPO_ROOT)
    current = (cur.stdout or "").strip()
    if current == branch:
        return
    # Prefer branching from main/master
    for base in ("origin/main", "main", "origin/master", "master"):
        if run(["git", "rev-parse", "--verify", base], cwd=REPO_ROOT).returncode == 0:
            run(["git", "checkout", "-B", branch, base], cwd=REPO_ROOT)
            return
    run(["git", "checkout", "-B", branch], cwd=REPO_ROOT)


def has_changes() -> bool:
    proc = run(["git", "status", "--porcelain"], cwd=REPO_ROOT)
    return bool((proc.stdout or "").strip())


def commit_all(message: str) -> None:
    dirty = assert_worktree_hygiene()
    if not dirty:
        return
    log("a commitar ficheiros: " + ", ".join(dirty[:40]))
    run(["git", "add", "-A", "--", *dirty], cwd=REPO_ROOT)
    staged = run(["git", "diff", "--cached", "--name-only"], cwd=REPO_ROOT)
    staged_paths = [ln for ln in (staged.stdout or "").splitlines() if ln.strip()]
    assert_worktree_hygiene(staged_paths)
    proc = run(["git", "commit", "-m", message], cwd=REPO_ROOT)
    if proc.returncode != 0:
        raise RuntimeError((proc.stderr or proc.stdout or "git commit falhou").strip())
    leftover = list_dirty_paths()
    if leftover:
        raise RuntimeError("worktree hygiene: dirty tree apos commit (nao esperado): " + ", ".join(leftover[:20]))


def ensure_git_identity(bot: str) -> None:
    """Identity local ao repo — commits do worker sem depender do gitconfig do runner."""
    bot = (bot or "ci-xvpn").strip() or "ci-xvpn"
    email = f"{bot}@users.noreply.xgit.corp.ihuull.com"
    run(["git", "config", "user.name", bot], cwd=REPO_ROOT)
    run(["git", "config", "user.email", email], cwd=REPO_ROOT)


def forge_host() -> str:
    base = env("XGIT_URL") or XGIT_URL_DEFAULT
    host = base.removeprefix("https://").removeprefix("http://")
    return host.split("/", 1)[0] or "xgit.corp.ihuull.com"


def scrub_remote_url(url: str) -> str:
    """Remove userinfo de https://user:token@host/... → https://host/..."""
    url = (url or "").strip()
    if "://" not in url:
        return url
    scheme, rest = url.split("://", 1)
    if "@" in rest:
        rest = rest.split("@", 1)[1]
    return f"{scheme}://{rest}"


def auth_remote_url(public_url: str, user: str, token: str) -> str:
    """https://user:token@host/org/slug.git — token URL-encoded."""
    from urllib.parse import quote

    public = scrub_remote_url(public_url)
    if "://" not in public:
        raise RuntimeError(f"remote origin inválido: {public_url!r}")
    scheme, rest = public.split("://", 1)
    user_q = quote(user, safe="")
    token_q = quote(token, safe="")
    return f"{scheme}://{user_q}:{token_q}@{rest}"


def push_branch(branch: str, *, bot: str = "ci-xvpn") -> None:
    """git push com Basic forge SA (docs: https://forge_username:xvpn_…@host/org/slug.git).

    Act/nektos pode injectar Basic `runner:…` (só clone) via credential/extraheader —
    isso dá 403 em receive-pack. Por isso preferimos remote user:token do bot e
    limpamos extraheaders do host antes do push. Depois verificamos ls-remote
    (rejectSecretPush já chegou a dar "ok" falso e apagar o ref).
    """
    token = env("XGIT_TOKEN")
    user = env("XCLI_GIT_USER") or bot or "ci-xvpn"
    if not token:
        raise RuntimeError(
            "XGIT_TOKEN ausente — não consigo autenticar git push "
            "(precisa ApiKey SA com scopes forge+git; ver docs/runbooks/forge-service-account.md)"
        )

    origin = run(["git", "remote", "get-url", "origin"], cwd=REPO_ROOT)
    public = scrub_remote_url((origin.stdout or "").strip())
    if not public:
        host = forge_host()
        repo = env("XGIT_REPO") or env("GITHUB_REPOSITORY") or "xcorp/xvpn"
        public = f"https://{host}/{repo}.git"

    host = forge_host()
    # Evita que o token `runner` do act ganhe ao Basic do bot.
    run(["git", "config", "--unset-all", f"http.https://{host}/.extraheader"], cwd=REPO_ROOT)
    run(["git", "config", "--global", "--unset-all", f"http.https://{host}/.extraheader"])

    auth_url = auth_remote_url(public, user, token)
    try:
        run(["git", "remote", "set-url", "origin", auth_url], cwd=REPO_ROOT)
        proc = run(["git", "push", "-u", "origin", branch], cwd=REPO_ROOT, timeout=180)
        if proc.returncode != 0:
            raise RuntimeError((proc.stderr or proc.stdout or "git push falhou").strip())
        # Confirma persistência do ref (receive-pack "ok" ≠ ref no bare).
        check = run(
            ["git", "ls-remote", "--exit-code", "origin", f"refs/heads/{branch}"],
            cwd=REPO_ROOT,
            timeout=60,
        )
        if check.returncode != 0:
            raise RuntimeError(
                f"git push reportou sucesso mas refs/heads/{branch} não existe no remoto "
                "(possível rejectSecretPush / false positive de secret scan)"
            )
        log(f"git push ok → origin/{branch}")
    finally:
        run(["git", "remote", "set-url", "origin", public], cwd=REPO_ROOT)


def create_pr(xg: str, repo: str, issue: int, title: str, branch: str, summary: str) -> int | None:
    body = (
        f"Closes #{issue}\n\n"
        f"## Summary\n{summary.strip() or '_implementação via assign-agent_'}\n\n"
        f"## Test plan\n- [ ] CI verde\n"
    )
    with tempfile.NamedTemporaryFile("w", encoding="utf-8", suffix=".md", delete=False) as tmp:
        tmp.write(body)
        path = tmp.name
    try:
        proc = run(
            [
                xg,
                "pr",
                "create",
                "--title",
                title[:120],
                "--body-file",
                path,
                "--head",
                branch,
                "--base",
                "main",
                "--repo",
                repo,
            ],
            cwd=REPO_ROOT,
            timeout=120,
        )
        if proc.returncode != 0:
            # retry base master
            proc = run(
                [
                    xg,
                    "pr",
                    "create",
                    "--title",
                    title[:120],
                    "--body-file",
                    path,
                    "--head",
                    branch,
                    "--base",
                    "master",
                    "--repo",
                    repo,
                ],
                cwd=REPO_ROOT,
                timeout=120,
            )
        if proc.returncode != 0:
            raise RuntimeError((proc.stderr or proc.stdout or "xg pr create falhou").strip())
        out = (proc.stdout or "").strip()
        try:
            data = json.loads(out)
            if isinstance(data, dict):
                num = data.get("number")
                if isinstance(num, int):
                    return num
        except json.JSONDecodeError:
            pass
        m = re.search(r"#(\d+)", out)
        if m:
            return int(m.group(1))
        log(f"pr create output: {out[:400]}")
        return None
    finally:
        Path(path).unlink(missing_ok=True)


def main() -> int:
    parser = argparse.ArgumentParser(description="Cursor agent → implement issue + PR (assign-agent)")
    parser.add_argument("--issue", default=env("ASSIGN_ISSUE_NUMBER"), help="número da issue")
    parser.add_argument("--run-id", default=env("ASSIGN_RUN_PUBLIC_ID"), help="IssueAgentRun public id")
    parser.add_argument("--bot", default=env("ASSIGN_BOT_USERNAME") or "ci-xvpn")
    parser.add_argument("--repo", default=env("XGIT_REPO") or env("GITHUB_REPOSITORY") or "xcorp/xvpn")
    parser.add_argument("--model", default=env("CURSOR_MODEL") or DEFAULT_MODEL)
    parser.add_argument("--xg", default="", help="path do binário xg")
    args = parser.parse_args()

    if not env("CURSOR_API_KEY"):
        log("CURSOR_API_KEY ausente — skip.")
        patch_run(args.repo, args.run_id, {"status": "skipped", "error": "CURSOR_API_KEY ausente"})
        return 0

    try:
        issue_number = int(str(args.issue).strip())
    except ValueError:
        log(f"issue_number inválido: {args.issue!r}")
        patch_run(args.repo, args.run_id, {"status": "failed", "error": "issue_number inválido"})
        return 1

    model = args.model or DEFAULT_MODEL
    agent_label = f"Cursor ({model})"
    patch_run(
        args.repo,
        args.run_id,
        {"status": "running", "model": model, "agent_label": agent_label},
    )

    try:
        xg = ensure_xg(args.xg)
        issue = load_issue(xg, args.repo, issue_number)
        title = str(issue.get("title") or f"fix(#{issue_number})").strip()
        body = str(issue.get("body") or "").strip()
        branch = slugify(title, issue_number)

        comment_issue(
            xg,
            args.repo,
            issue_number,
            f"▶️ Agent `{args.run_id}` iniciado (`{args.bot}` / `{model}`). Branch `{branch}`.",
            model,
        )

        ensure_git_identity(args.bot)
        ensure_branch(branch)
        agent_bin = ensure_agent()
        prompt = PROMPT.format(
            issue_number=issue_number,
            title=title,
            body=body[:12000],
            model=model,
            repo=args.repo,
            run_id=args.run_id or "-",
        )
        summary = run_agent(agent_bin, prompt, model)

        if not has_changes():
            # Agent may have committed already
            dirty = run(["git", "status", "--porcelain"], cwd=REPO_ROOT)
            log(f"worktree após agent: {(dirty.stdout or '').strip()[:200]!r}")

        if has_changes():
            commit_all(f"{title}\n\nImplemented via assign-agent for #{issue_number}.")

        # Always try push if branch diverged from remote
        push_branch(branch, bot=args.bot)
        pr_title = title if title.lower().startswith(("feat", "fix", "chore", "docs")) else f"feat: {title}"
        pr_number = create_pr(xg, args.repo, issue_number, pr_title, branch, summary[:4000])

        # Checklist na issue + resumo curto; detalhe tecnico vai para o PR.
        mark_issue_checklist(xg, args.repo, issue_number, body)
        short = summary.strip().splitlines()
        short_txt = "\n".join(short[:8])[:800] if short else "_sem resumo_"
        issue_done = (
            f"✅ Agent `{args.run_id}` concluiu."
            + (f" PR #{pr_number}." if pr_number else " (PR: ver branches.)")
            + f"\n\n{short_txt}"
        )
        comment_issue(xg, args.repo, issue_number, issue_done, model)
        if pr_number:
            comment_pr(
                xg,
                args.repo,
                pr_number,
                f"## Progress — assign-agent `{args.run_id}`\n\n{summary[:6000]}",
                model,
            )
        payload: dict = {
            "status": "succeeded",
            "agent_label": agent_label,
            "model": model,
            "error": "",
        }
        if pr_number:
            payload["pr_number"] = pr_number
        patch_run(args.repo, args.run_id, payload)
        log(f"ok issue=#{issue_number} pr={pr_number} branch={branch}")
        return 0
    except Exception as exc:  # noqa: BLE001
        msg = str(exc)[:2000]
        log(f"falha: {msg}")
        try:
            xg = ensure_xg(args.xg)
            comment_issue(
                xg,
                args.repo,
                issue_number,
                f"❌ Agent `{args.run_id}` falhou: `{msg[:400]}`",
                model,
            )
        except Exception:  # noqa: BLE001
            pass
        patch_run(args.repo, args.run_id, {"status": "failed", "error": msg, "agent_label": agent_label})
        return 1


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except KeyboardInterrupt:
        raise SystemExit(130)
