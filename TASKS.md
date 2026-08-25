# TASKS — Settings do repo em subpáginas (GitHub-like)

> Branch: `feat/repo-settings-subpages`
> PR: _(abrir com ship-pr)_

## Objetivo

Trocar a lista única em `/…/settings` por subpáginas com sidebar (como GitHub), e mapear gaps vs Settings do GitHub.

## Checklist

- [x] Layout settings com NavLink + Outlet
- [x] Rotas: general, collaborators, branches, actions, pages, security, secrets (+ placeholders webhooks/environments)
- [x] Cards existentes repartidos; Pages com API atual; secrets fora do rótulo “Codespaces”
- [x] Gap documentado em `docs/areas/xgit.md`
- [x] tsc / smoke rotas
- [ ] ship-pr → land → deploy

## Gap vs GitHub (próximas tarefas)

| Área GitHub | XGIT agora | Próximo |
|---|---|---|
| General (nome, visibility) | Settings → General | Danger zone (archive/delete/transfer) |
| Collaborators | Settings → Collaborators | Teams / outside collaborators fine |
| Branches (default + protection) | Settings → Branches | Rulesets UI completa |
| Actions | Link + runners em General | Permissions / fork PRs / artifact retention |
| Secrets and variables | Settings → Secrets | Environment secrets (com Environments) |
| Pages | Settings → Pages (publish docs/public) | Custom domain / build status |
| Security | Aba Security + link em Settings | Dependabot config UI |
| Webhooks | Placeholder | API + entrega + secrets |
| Environments | Placeholder | CRUD + protection rules |
| Deploy keys | — | SSH deploy keys por repo |
| Codespaces | (secrets eram mislabeled) | Machine / image / prebuilds se produto |

## Critério de saída

`/org/slug/settings` → `…/settings/general`; cada item da sidebar é uma página.
