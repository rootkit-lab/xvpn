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
- Escopo produto no xadmin: `forge`.
- **Actions (Fase 69):** workflows = `.github/workflows/*.yml`; execução com `act` no peer `runner` (não GitHub-hosted, não `.sh`). Origem canónica: `xcorp/xvpn` no forge.
- **Releases (Fase 69.4) — feito:** tags + REST `/api/v3` + GraphQL + Git Data API; smoke `release-please` no runner OK (PR `autorelease: pending`). ProjectEnv: `GITHUB_API_URL`, `GITHUB_GRAPHQL_URL`, `XGIT_TOKEN`. Ver `docs/runbooks/xgit-runner.md`.
- **Dispatch (Fase 69.5):** workflows com `on.workflow_dispatch` podem ser executados pelo botão Play da sidebar Actions; a execução permanece no runner `act` da malha.
- **Cliente oficial:** `xg` é o equivalente XGIT ao `gh`. Use-o para `auth status`, `repo view`, `pr list|create|merge`, `tag create` e `actions list|view|run|log|cancel|approve|rerun`; `git` fica para histórico e transporte. Token em `~/.config/xg/token` (`0600`); `XGIT_TOKEN` é override de automação. `xg pr create` sem `--base` usa `default_branch` do projeto.
- **Default branch:** setting por repo (`PATCH` projeto ou `/api/v3/repos/...`); sincroniza `HEAD` do bare; UI em **Settings → Branches**. Proteções = padrões de nome (`main`, `master`, `release/*`), não literal global.
- **Settings do repo (UI):** sidebar com subpáginas (`/…/settings/general|collaborators|branches|actions|pages|secrets|security|webhooks|…`). `/settings` redireciona para `general`. **Webhooks:** CRUD + entregas (`X-XGIT-Event` / HMAC). **Environments:** CRUD + secrets por ambiente (`ProjectEnv.environment_id`); claim CI entrega só repo-level salvo `CiJob.Environment` (act ainda não preenche). Gap vs GitHub (próximo): deploy keys, rulesets avançados, danger zone (transfer/delete/archive), Actions permissions fine-grained, Codespaces machine types.
- **Autenticação:** `xg auth login` usa XAUTH no navegador, callback local e ticket de uso único. Referência: [`docs/cli/xg.md`](../cli/xg.md).
- **Runner obrigatório:** Actions só executam com um `MeshServer` `role=runner` registrado, IP na malha, token emitido em Compute, Docker e `act` instalados e `xvpn-runner.service` ativo. Sem peer, jobs permanecem `pending`.

## Docs

- `PLAN.md` §6.15 · [`../api.md`](../api.md) · [`../cli/xg.md`](../cli/xg.md) · skill `new-intranet-app` para app novo · ROADMAP Fase 69.
