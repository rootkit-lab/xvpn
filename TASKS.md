# TASKS — Fase 70 (distribuição MVP)

> Branch: `chore/phase-70-docs-tag-fix`
> PR: _(abrir após ship-pr)_
> Fase: 70 — Distribuição e fechamento MVP

## Objetivo

Fechar **70.1** e seguir para **70.2** (Windows E2E).

## Contexto

- PRs **#52–#57** mergeadas: `xg release`, workflows sem `gh`.
- Releases: #335 client, #337 chat — assets no XGIT.
- ProjectEnv no forge: `XVPN_PUBLISH_TOKEN` + `XVPN_SYNC_URL`.
- Sync manual → `updated: [xchat, xvpn-client]`.
- Fix CI: `env.XVPN_SYNC_URL`, `XGIT_TOKEN` no payload, runner `--env` para publish token.

## Checklist 70.1

- [x] Tags server/client/chat no forge
- [x] Assets `.deb`/`.exe` publicados (#335, #337)
- [x] ProjectEnv marketplace no xcorp/xvpn
- [x] POST `/api/marketplace/sync` — catálogo atualizado
- [x] ROADMAP 70.1 `[x]`
- [ ] ship-pr (docs + tag fix + CI sync fix) → land-pr
- [ ] deploy runner (fix `--env` publish token) + smoke `marketplace-sync`

## Próximo: 70.2

Windows E2E real — enrollment, kill switch, NSIS, helper como Service.

## Critério de saída desta branch

- PR mergeada; runner redeployado; `marketplace-sync` no CI com payload > 0 apps
