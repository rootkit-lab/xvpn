#!/usr/bin/env python3
"""Review de PR no XGIT via Cursor CLI + xg (job do xvpn-runner).

Sempre pensado para o workflow cursor-review.yml: o YAML faz exit 0
mesmo quando este script devolve 1, porque no forge um CiJob failed
bloqueia o merge.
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
SERVER_DIR = REPO_ROOT / "server"
MAX_DIFF_CHARS = 180_000
# Reviews no XGIT: utf8.RuneCount ≤ 8000 (mr_handler). Header do bot conta.
MAX_COMMENT_RUNES = 7800
AGENT_TIMEOUT_SEC = 15 * 60
DEFAULT_MODEL = "composer-2.5"
INSTALL_URL = "https://cursor.com/install"

PROMPT = """Revisa este Pull Request do monorepo ihuull/xvpn. Responde em português (pt-BR).

Regras:
- NÃO edites ficheiros, NÃO cries commits, NÃO faças push, NÃO corras git write, NÃO invoques xg/gh.
- NÃO escrevas o título "Review Cursor CLI" — a identidade vem do sistema.
- Respeita AGENTS.md: chave WG só no cliente; Samba/Mongo/dnsmasq nunca em eth0; sem secrets no git; branch ≠ main.
- Foca riscos reais. Sem elogios genéricos.
- Cada finding DEVE ter: (1) trecho do código actual em fence com path; (2) **Correção sugerida** com o código já corrigido.
- No máximo 3 findings. Cada finding ≤ 2000 caracteres.
- O sistema publica CADA finding como comentário separado — não juntes vários no mesmo bloco sem o cabeçalho ### Finding.

Formato OBRIGATÓRIO (um bloco por finding, nesta ordem):

### Finding — `path/to/file.go` (contexto curto)
```path/to/file.go
// trecho problemático (poucas linhas)
```
**Correção sugerida**:
```path/to/file.go
// mesmo trecho já corrigido
```

Se não houver problemas, escreve exactamente uma linha:
### Finding — ok
_Sem problemas materiais neste diff._

Branch: {branch}
PR: #{pr}
Modelo: {model}

Diff (pode estar truncado):
```
{diff}
```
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
    input_text: str | None = None,
    env_map: dict[str, str] | None = None,
) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        argv,
        cwd=str(cwd) if cwd else None,
        text=True,
        capture_output=True,
        timeout=timeout,
        check=check,
        input=input_text,
        stdin=subprocess.DEVNULL if input_text is None else None,
        env=env_map,
    )


def decode_json(raw: str) -> object:
    raw = raw.strip()
    if not raw:
        raise ValueError("JSON vazio")
    return json.loads(raw)


def pr_items(data: object) -> list[dict]:
    if isinstance(data, dict):
        items = data.get("items")
        if isinstance(items, list):
            return [x for x in items if isinstance(x, dict)]
        if "number" in data:
            return [data]
    if isinstance(data, list):
        return [x for x in data if isinstance(x, dict)]
    return []


def strip_ref(ref: str) -> str:
    ref = ref.strip()
    for prefix in ("refs/heads/", "refs/pull/"):
        if ref.startswith(prefix):
            rest = ref[len(prefix) :]
            if prefix == "refs/pull/":
                return rest.split("/", 1)[0]
            return rest
    return ref


def looks_like_branch(name: str) -> bool:
    name = name.strip()
    if not name or "%!" in name or name.endswith("/merge"):
        return False
    if name.isdigit():
        return False
    if name.startswith("refs/"):
        return False
    return True


def pr_number_from_ref(ref: str) -> int | None:
    ref = ref.strip()
    m = re.match(r"refs/pull/(\d+)(?:/|$)", ref)
    if m:
        return int(m.group(1))
    # act/XGIT por vezes deixa lixo tipo "%!f(<nil>)/merge" — sem número útil
    return None


def branch_from_git() -> str:
    proc = run(["git", "symbolic-ref", "--quiet", "--short", "HEAD"], cwd=REPO_ROOT)
    if proc.returncode == 0 and looks_like_branch(proc.stdout):
        return proc.stdout.strip()
    # detached HEAD no runner: name-rev → remotes/origin/feat/…
    proc = run(
        ["git", "name-rev", "--name-only", "--exclude=tags/*", "HEAD"],
        cwd=REPO_ROOT,
    )
    if proc.returncode == 0:
        name = proc.stdout.strip()
        for prefix in ("remotes/origin/", "origin/", "remotes/"):
            if name.startswith(prefix):
                name = name[len(prefix) :]
                break
        # name-rev pode acrescentar ~N / ^N
        name = re.split(r"[~^]", name, maxsplit=1)[0]
        if looks_like_branch(name):
            return name
    proc = run(["git", "branch", "-r", "--contains", "HEAD"], cwd=REPO_ROOT)
    if proc.returncode == 0:
        for line in proc.stdout.splitlines():
            line = line.strip().lstrip("* ")
            if "->" in line or not line:
                continue
            if line.startswith("origin/"):
                cand = line[len("origin/") :]
                if looks_like_branch(cand) and cand not in {"HEAD", "main", "master"}:
                    return cand
    return ""


def current_branch() -> str:
    for key in ("GITHUB_HEAD_REF", "GITHUB_REF_NAME"):
        val = env(key)
        if looks_like_branch(val):
            return val
    ref = env("GITHUB_REF")
    if ref.startswith("refs/heads/"):
        return strip_ref(ref)
    return branch_from_git()


def parse_pr_number(raw: str) -> int | None:
    raw = (raw or "").strip()
    if not raw or raw.lower() in {"null", "undefined", "none"}:
        return None
    try:
        n = int(raw)
    except ValueError:
        return None
    return n if n > 0 else None


def head_sha() -> str:
    proc = run(["git", "rev-parse", "HEAD"], cwd=REPO_ROOT)
    return proc.stdout.strip() if proc.returncode == 0 else ""


def resolve_pr(xg: str, repo: str, branch: str, hinted: int | None) -> int | None:
    if hinted:
        log(f"PR hint={hinted}")
        return hinted
    for ref in (env("GITHUB_REF"), env("GITHUB_HEAD_REF"), env("GITHUB_REF_NAME")):
        n = pr_number_from_ref(ref)
        if n:
            log(f"PR de ref {ref!r} → #{n}")
            return n

    proc = run([xg, "pr", "list", "--state", "open", "--repo", repo], cwd=REPO_ROOT)
    if proc.returncode != 0:
        log(f"xg pr list falhou: {(proc.stderr or proc.stdout).strip()}")
        return None
    try:
        items = pr_items(decode_json(proc.stdout))
    except (ValueError, json.JSONDecodeError) as exc:
        log(f"xg pr list JSON inválido: {exc}")
        return None

    if looks_like_branch(branch):
        matches: list[int] = []
        for item in items:
            src = str(item.get("source_branch") or item.get("headRefName") or "").strip()
            num = item.get("number")
            if src == branch and isinstance(num, int) and num > 0:
                matches.append(num)
        if len(matches) == 1:
            return matches[0]
        if len(matches) > 1:
            log(f"vários PRs abertos para {branch}: {matches} — uso o maior")
            return max(matches)

    # Fallback act/XGIT: detached HEAD — casa SHA com tip de origin/<source_branch>
    sha = head_sha()
    if sha:
        sha_matches: list[int] = []
        for item in items:
            src = str(item.get("source_branch") or item.get("headRefName") or "").strip()
            num = item.get("number")
            if not src or not isinstance(num, int) or num <= 0:
                continue
            tip = run(["git", "rev-parse", f"origin/{src}"], cwd=REPO_ROOT)
            if tip.returncode == 0 and tip.stdout.strip() == sha:
                sha_matches.append(num)
        if len(sha_matches) == 1:
            log(f"PR por SHA {sha[:12]} → #{sha_matches[0]}")
            return sha_matches[0]
        if len(sha_matches) > 1:
            log(f"vários PRs no SHA {sha[:12]}: {sha_matches} — uso o maior")
            return max(sha_matches)

    log(f"nenhum PR aberto (branch={branch!r} sha={sha[:12]!r})")
    return None


def git_diff() -> str:
    """Diff da PR vs base (não só HEAD~1 — empty commit re-trigger ficava vazio no act)."""
    bases: list[str] = []
    base_sha = env("GITHUB_BASE_SHA")
    if base_sha and run(["git", "rev-parse", "--verify", base_sha], cwd=REPO_ROOT).returncode == 0:
        bases.append(base_sha)
    base_ref = env("GITHUB_BASE_REF")  # ex.: main
    if base_ref:
        for cand in (f"origin/{base_ref}", base_ref):
            if run(["git", "rev-parse", "--verify", cand], cwd=REPO_ROOT).returncode == 0:
                bases.append(cand)
                break
        else:
            # act/checkout por vezes só tem a head — tenta fetch da base
            fetch = run(
                ["git", "fetch", "--no-tags", "--depth=1", "origin", base_ref],
                cwd=REPO_ROOT,
                timeout=120,
            )
            if fetch.returncode == 0:
                for cand in (f"origin/{base_ref}", "FETCH_HEAD"):
                    if run(["git", "rev-parse", "--verify", cand], cwd=REPO_ROOT).returncode == 0:
                        bases.append(cand)
                        break
    for cand in ("origin/main", "main"):
        if cand not in bases and run(["git", "rev-parse", "--verify", cand], cwd=REPO_ROOT).returncode == 0:
            bases.append(cand)
    if not bases:
        # último recurso: fetch main
        fetch = run(
            ["git", "fetch", "--no-tags", "--depth=1", "origin", "main"],
            cwd=REPO_ROOT,
            timeout=120,
        )
        if fetch.returncode == 0:
            for cand in ("origin/main", "FETCH_HEAD"):
                if run(["git", "rev-parse", "--verify", cand], cwd=REPO_ROOT).returncode == 0:
                    bases.append(cand)
                    break

    if bases:
        mb = run(["git", "merge-base", "HEAD", bases[0]], cwd=REPO_ROOT)
        start = mb.stdout.strip() if mb.returncode == 0 and mb.stdout.strip() else bases[0]
        proc = run(["git", "diff", start, "HEAD"], cwd=REPO_ROOT)
        text = proc.stdout or ""
        if text.strip():
            if len(text) > MAX_DIFF_CHARS:
                text = text[:MAX_DIFF_CHARS] + "\n… [diff truncado]\n"
            return text
        log(f"diff vazio vs {start} — tento próximos bases {bases[1:]}")
        for b in bases[1:]:
            mb = run(["git", "merge-base", "HEAD", b], cwd=REPO_ROOT)
            start = mb.stdout.strip() if mb.returncode == 0 and mb.stdout.strip() else b
            proc = run(["git", "diff", start, "HEAD"], cwd=REPO_ROOT)
            text = proc.stdout or ""
            if text.strip():
                if len(text) > MAX_DIFF_CHARS:
                    text = text[:MAX_DIFF_CHARS] + "\n… [diff truncado]\n"
                return text

    # Não usar HEAD~1: empty commit re-trigger → skip falso
    log("sem base remota para diff da PR")
    return ""


def ensure_xg(explicit: str) -> str:
    if explicit:
        path = Path(explicit)
        if not path.is_file():
            raise FileNotFoundError(f"xg não encontrado: {explicit}")
        return str(path)
    # Sempre compilar do checkout da PR — o xg do PATH no runner pode estar desactualizado
    # (sem --cursor / agent_label).
    dest = Path(os.environ.get("RUNNER_TEMP") or tempfile.gettempdir()) / "xg"
    log(f"a compilar xg → {dest}")
    proc = run(
        ["go", "build", "-o", str(dest), "./cmd/xg"],
        cwd=SERVER_DIR,
        timeout=180,
    )
    if proc.returncode != 0:
        raise RuntimeError((proc.stderr or proc.stdout or "go build xg falhou").strip())
    dest.chmod(0o755)
    return str(dest)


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


def reset_worktree() -> None:
    run(["git", "checkout", "--", "."], cwd=REPO_ROOT)
    run(["git", "clean", "-fd"], cwd=REPO_ROOT)


def strip_ansi(text: str) -> str:
    return re.sub(r"\x1b\[[0-9;]*[A-Za-z]", "", text)


def agent_subprocess_env() -> dict[str, str]:
    """O agent corre com --trust; não herdar tokens do forge/CI."""
    env = os.environ.copy()
    for key in (
        "XGIT_TOKEN",
        "GITHUB_TOKEN",
        "GH_TOKEN",
        "XVPN_PUBLISH_TOKEN",
        "ACTIONS_RUNTIME_TOKEN",
    ):
        env.pop(key, None)
    return env


def run_agent(agent: str, prompt: str, model: str) -> str:
    argv = [
        agent,
        "-p",
        prompt,
        "--model",
        model,
        "--output-format",
        "text",
        # Sem --trust: o job só precisa de texto; reduz risco de execução arbitrária no runner.
    ]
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


def strip_review_header(text: str) -> str:
    """Remove títulos que o modelo repete (UI já mostra Cursor (modelo))."""
    lines = text.splitlines()
    out: list[str] = []
    skip_blank = True
    header_re = re.compile(
        r"(?i)^\s{0,3}#{1,3}\s*Review\s+Cursor(\s+CLI)?(\s*\([^)]*\))?\s*$"
    )
    for line in lines:
        if header_re.match(line):
            skip_blank = True
            continue
        if skip_blank and not line.strip():
            continue
        skip_blank = False
        out.append(line)
    return "\n".join(out).strip()


def truncate_runes(text: str, max_runes: int) -> str:
    chars = list(text)
    if len(chars) <= max_runes:
        return text
    suffix = "\n\n… [truncado]\n"
    keep = max(0, max_runes - len(list(suffix)))
    return "".join(chars[:keep]) + suffix


FINDING_SPLIT_RE = re.compile(r"(?m)^(?=###\s+Finding\b)")


def split_findings(text: str) -> list[str]:
    """Um comentário por finding. Fallback: body inteiro se não houver cabeçalhos."""
    text = strip_review_header(text.strip())
    if not text:
        return ["_Sem findings textuais._\n"]
    parts = [p.strip() for p in FINDING_SPLIT_RE.split(text) if p.strip()]
    findings: list[str] = []
    for part in parts:
        # Ignora preâmbulo antes do primeiro ### Finding
        if not re.match(r"(?i)^###\s+Finding\b", part):
            continue
        if not part.endswith("\n"):
            part += "\n"
        findings.append(truncate_runes(part, MAX_COMMENT_RUNES))
    if findings:
        return findings[:3]
    if not text.endswith("\n"):
        text += "\n"
    return [truncate_runes(text, MAX_COMMENT_RUNES)]


def format_comment(body: str, _model: str) -> str:
    # Compat: um único body (testes / dry paths). Preferir split_findings.
    parts = split_findings(body)
    return parts[0] if len(parts) == 1 else "\n---\n".join(parts)


def post_comment(xg: str, repo: str, pr: int, body: str, model: str) -> None:
    with tempfile.NamedTemporaryFile(
        "w", encoding="utf-8", suffix=".md", delete=False
    ) as tmp:
        tmp.write(body)
        path = tmp.name
    try:
        proc = run(
            [
                xg,
                "pr",
                "comment",
                str(pr),
                "--repo",
                repo,
                "--body-file",
                path,
                "--cursor",
                "--model",
                model,
            ],
            cwd=REPO_ROOT,
            timeout=60,
        )
        if proc.returncode != 0:
            raise RuntimeError((proc.stderr or proc.stdout or "xg pr comment falhou").strip())
        log(f"comentário publicado no PR #{pr} como Cursor ({model})")
    finally:
        Path(path).unlink(missing_ok=True)


def post_findings(xg: str, repo: str, pr: int, review: str, model: str) -> int:
    findings = split_findings(review)
    log(f"{len(findings)} finding(s) → {len(findings)} comentário(s)")
    errors = 0
    for i, body in enumerate(findings, start=1):
        try:
            post_comment(xg, repo, pr, body, model)
            log(f"finding {i}/{len(findings)} ok")
        except (OSError, RuntimeError) as exc:
            log(f"finding {i}/{len(findings)}: {exc}")
            errors += 1
    return errors


def main() -> int:
    parser = argparse.ArgumentParser(description="Review Cursor CLI → comentário XGIT")
    parser.add_argument("--repo", default=env("XGIT_REPO") or env("GITHUB_REPOSITORY") or "xcorp/xvpn")
    parser.add_argument("--xg", default="", help="path do binário xg")
    parser.add_argument("--model", default=env("CURSOR_MODEL") or DEFAULT_MODEL)
    parser.add_argument("--pr", default=env("PR_NUMBER") or env("GITHUB_PR_NUMBER"))
    parser.add_argument("--branch", default="")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args()

    if not env("CURSOR_API_KEY") and not args.dry_run:
        log("CURSOR_API_KEY ausente — skip.")
        return 0
    if not env("XGIT_TOKEN") and not args.dry_run:
        log("XGIT_TOKEN ausente — skip (não dá para comentar).")
        return 0

    branch = args.branch.strip() or current_branch()
    # branch pode ficar vazia em detached HEAD; ainda assim tentamos PR por SHA / ref

    try:
        xg = ensure_xg(args.xg)
    except (OSError, RuntimeError) as exc:
        log(f"xg: {exc}")
        return 1

    hinted = parse_pr_number(str(args.pr or ""))
    pr = resolve_pr(xg, args.repo, branch, hinted)
    if pr is None:
        log("PR não resolvido — skip.")
        return 0

    if not branch:
        branch = f"pr-{pr}"

    diff = git_diff()
    if not diff.strip():
        log("diff vazio — skip.")
        return 0

    prompt = PROMPT.format(branch=branch, pr=pr, model=args.model, diff=diff)
    if args.dry_run:
        log(f"dry-run PR #{pr} branch={branch} diff={len(diff)} chars")
        return 0

    agent_ok = False
    review = ""
    try:
        agent = ensure_agent()
        review = run_agent(agent, prompt, args.model)
        agent_ok = True
    except (OSError, RuntimeError, subprocess.TimeoutExpired) as exc:
        log(f"agent: {exc}")
    finally:
        reset_worktree()

    if not agent_ok or not review.strip():
        log("sem texto de review — não comento (job verde).")
        return 0

    try:
        n_err = post_findings(xg, args.repo, pr, review, args.model)
    except (OSError, RuntimeError) as exc:
        log(f"comentário: {exc}")
        return 1
    return 1 if n_err else 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except subprocess.TimeoutExpired:
        log("timeout — skip para não deixar o job vermelho.")
        reset_worktree()
        sys.exit(0)
