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
- **Releases (Fase 69.4):** tags leves via endpoint autenticado (sem overwrite). Shim REST GitHub `/api/v3` (e `/repos/...`) cobre repo/refs/pulls/contents/tags/releases/labels para o `release-please`. **GraphQL ainda falta** para histórico completo do release-please.
- **Dispatch (Fase 69.5):** workflows com `on.workflow_dispatch` podem ser executados pelo botão Play da sidebar Actions; a execução permanece no runner `act` da malha.
- **Cliente oficial:** `xg` é o equivalente XGIT ao `gh`. Use-o para `auth status`, `repo view`, `pr list|create|merge`, `tag create` e `actions run`; `git` fica para histórico e transporte. O token é somente `XGIT_TOKEN` e nunca é persistido.
- **Autenticação:** `xg auth login` usa XAUTH no navegador, callback local e ticket de uso único; o JWE fica em `~/.config/xg/token` com modo `0600`. Actions cobertas: list, view, run, log, cancel, approve e rerun. Repositórios cobertos: list, view e clone.
- **Runner obrigatório:** Actions só executam com um `MeshServer` `role=runner` registrado, IP na malha, token emitido em Compute, Docker e `act` instalados e `xvpn-runner.service` ativo. Sem peer, jobs permanecem `pending`.

## Docs

- `PLAN.md` §6.15 · [`../api.md`](../api.md) · skill `new-intranet-app` para app novo · ROADMAP Fase 69.
