# TASKS — fix act GITHUB_REPOSITORY + GET /user

> Branch: `fix/github-compat-user`
> PR: https://xgit.corp.ihuull.com/xcorp/xvpn/pulls/19
> Fase: 69.4 — smoke release-please

## Objetivo

Corrigir o smoke do `release-please`: o `act` parseia o remote HTTPS como `owner=https:` e chama `GET /api/v3/repos/https:` → 404. Passar `GITHUB_REPOSITORY` (e instance) explicitamente; expor `GET /api/v3/user` para Octokit.

## Contexto

- Log do servidor: `GET /api/v3/repos/https:` (404 `não encontrado`).
- Clone da action em github.com já funciona com `XGIT_TOKEN`.
- GraphQL `repository.defaultBranchRef` OK.

## Checklist

- [ ] Runner passa `--env GITHUB_REPOSITORY=<slug>` e `--github-instance` a partir do host do forge
- [ ] `GET /api/v3/user` (e alias) devolve o caller autenticado
- [ ] Testes Go do runner + compat
- [ ] Docs do runbook atualizados
- [ ] Deploy runner + smoke `xg actions run release-please` sem erro de API
- [ ] Sem segredos no Git

## Fora de escopo

- Expandir schema GraphQL; upload de assets; Settings Webhooks; cancelar `.72`

## Critério de saída

- Job `release-please` success **ou** “no release created” sem `não encontrado` / 404 de API.
- ROADMAP 69.4 `[x]` após smoke (commit separado de docs se necessário).

## Notas para o agente

- Skills: `ship-pr` → `land-pr` → deploy runner → re-smoke → marcar ROADMAP.
