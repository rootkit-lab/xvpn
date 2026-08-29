# Área — XGIT (forge)

Repos e CI da intranet. Host app: `xgit.corp.ihuull.com`. Console (todos os repos): `xadmin.corp` → XGIT.

## O que é / o que não é

| É | Não é |
|---|---|
| Código, PRs, Issues, Actions, Packages | Cadastro de VPS / inventário de IP |
| ACL org/time/`ProjectMember` | Papel IAM de plataforma (`User.Role`) |
| Clone só na VPN | GitLab CE / A público |

## Repos de produto (org `xcorp`)

| Slug | Conteúdo |
|---|---|
| `xvpn` | Monorepo da plataforma (`server/`, `shared/`, painel xadmin, API codespace). Seed Fase 66 |
| `xvpn-client` | Cliente desktop VPN (`apps/xvpn-client`) |
| `xchat` | Messenger desktop (`apps/xvpn-chat`) |
| `hello-*` / `teste` | Exemplos / canário |

xadmin, xgit (app), xcodespaces, marketplace, xgroup, xdriver são **produtos/hosts** — não exigem um `.git` cada um. O código do control-plane vive em `xcorp/xvpn`.

## Invariantes

- Path canónico `<org>/<slug>`. Sem path plano.
- Bare em `/opt/xvpn/data/git/<org>/<slug>.git` no nó **data** (NFS montado no control para o `xvpn-server`).
- **Permissões compartilhadas:** push SSH roda como usuário Unix `git`; push HTTP/smart roda como `xvpn`. Ambos estão no grupo `xvpn`. Cada bare repo usa `core.sharedRepository=group` + setgid (`2775`) para que novos `objects/**` nasçam group-writable. Sem isso, pushes alternados falham com `Permission denied` em `objects/`. Repositórios novos: `InitBare` aplica automaticamente. Existentes: `server/deploy/fix-git-shared-repos.sh` no VPS (ou `chmod -R g+ws` + `git config core.sharedRepository group` por repo).
- Escopo produto no xadmin: `forge`.
- **Actions (Fase 69):** workflows = `.github/workflows/*.yml`; execução com `act` no peer `runner` (não GitHub-hosted, não `.sh`). Origem canónica: `xcorp/xvpn` no forge.
- **Releases (Fase 69.4) — feito:** tags + REST `/api/v3` + GraphQL + Git Data API; smoke `release-please` no runner OK (PR `autorelease: pending`). ProjectEnv: `GITHUB_API_URL`, `GITHUB_GRAPHQL_URL`, `XGIT_TOKEN`. Ver `docs/runbooks/xgit-runner.md`.
- **Dispatch (Fase 69.5):** workflows com `on.workflow_dispatch` podem ser executados pelo botão Play da sidebar Actions; a execução permanece no runner `act` da malha.
- **Cliente oficial:** `xg` é o equivalente XGIT ao `gh`. Use-o para `auth status`, `repo view`, `pr list|create|merge`, `tag create` e `actions list|view|run|log|cancel|approve|rerun`; `git` fica para histórico e transporte. Token em `~/.config/xg/token` (`0600`); `XGIT_TOKEN` é override de automação. `xg pr create` sem `--base` usa `default_branch` do projeto.
- **Default branch:** setting por repo (`PATCH` projeto ou `/api/v3/repos/...`); sincroniza `HEAD` do bare; UI em **Settings → Branches**. Proteções = padrões de nome (`main`, `master`, `release/*`), não literal global. **Rules (MVP):** `required_approvals` e `required_status_checks` (nome de **workflow** — ex. `ci` — ou **job GHA** — ex. `server`, `web`) em `ProtectedBranch`; enforçados em `checks_block` / merge (admin override permanece). Status por job persistido em `CiJob.jobs_json` no finish do runner; skipped conta como sucesso para required job. Path filters no monorepo (`ci.yml` job `changes`) aceleram PRs sem bloquear merge quando só jobs skipped falham.
- **Settings do repo (UI):** sidebar com subpáginas (`/…/settings/general|collaborators|deploy-keys|branches|actions|pages|secrets|security|webhooks|…`). `/settings` redireciona para `general`. **Webhooks:** CRUD + entregas (`X-XGIT-Event` / HMAC). **Environments:** CRUD + secrets por ambiente (`ProjectEnv.environment_id`); claim CI entrega só repo-level salvo `CiJob.Environment` (act ainda não preenche). **Danger zone (Settings → General):** archive (`PATCH` `archived`), delete (`DELETE` + `{confirm: slug}` — bare + members/envs/hooks) e transfer (`POST …/transfer` `{org}` — move bare). Só admin forge na UI; transfer exige maintainer+ origem e destino. Sem rename de slug. **Deploy keys:** `ProjectDeployKey` (não `ForgeSSHKey`); `command=xvpn-git-shell deploy-<id>` no authorized_keys; ACL só naquele bare; `read_only` bloqueia receive-pack. **Actions permissions:** `Project.actions_fork_prs` (default off) — sem membership developer+, open de PR não enfileira workflows. **Codespaces:** imagem/CPU fixos (`ihuull/codespace:1.98.2`, ~1,5 GiB / 1 vCPU — ver `docs/runbooks/codespaces.md`); sem picker de machine type na UI (gap residual vs GitHub). Gap vs GitHub (próximo): rulesets avançados (bypass actors, CODEOWNERS), forks first-class, machine types; PR UX residual Compare/commit = **ROADMAP Fase 47.1**.
- **Autenticação:** `xg auth login` usa XAUTH no navegador, callback local e ticket de uso único. Alternativa headless: `xg auth login --token` / `--token-file` (JWE ou ApiKey `xvpn_…` de ServiceAccount). Referência: [`docs/cli/xg.md`](../cli/xg.md).
- **Runner obrigatório:** Actions só executam com um `MeshServer` `role=runner` registrado, IP na malha, token emitido em Compute, Docker e `act` instalados e `xvpn-runner.service` ativo. Sem peer, jobs permanecem `pending`. **Imagem CI (71.1):** fallback global `XVPN_ACT_PLATFORMS=ubuntu-latest=registry.corp…/xcorp/xvpn:ci-<tag>`. **Por repo (71.2):** `Project.act_platforms` (Settings → Actions) sobrepõe o fallback; `XVPN_RUNNER_WORKERS` para jobs paralelos — runbook [`../runbooks/xgit-runner.md`](../runbooks/xgit-runner.md#ci-base-image-fase-711). **Resiliência (71.3):** reaper `XVPN_CI_STALE_AFTER` (default `30m`); `POST /api/ci/runners/reconcile`; `concurrency: cancel-in-progress` no enqueue; deploy stop gracioso do runner.
- **Actions UX (C2):** lista paginada (`page`/`per_page`/`total`, default 25) com filtros (status / workflow / branch / event), secção *Running now* (fetch `status=in_progress` separado) e `PaginationBar`; job viewer com steps parseados do log act (`##[group]` / `⭐ Run`), fatia de log por step, `?job=`, annotations com jump-to-line, graph colapsado, link do workflow no SHA do run; logs live via `POST …/log?append=1` + `GET …/log?since=` (SSE/`stream=1` opcional); painel fail-fast no topo de jobs `failed`. Aba **Checks** do PR lista jobs GHA individuais (Fase 71.0). Gap residual vs GitHub: matrix UI rica, re-run failed jobs only, permissions fine-grained, Check Runs API.

## Docs

- `PLAN.md` §6.15 · [`../api.md`](../api.md) · [`../cli/xg.md`](../cli/xg.md) · skill `new-intranet-app` para app novo · ROADMAP Fases 47.1, 69, 71.
