# TASKS — Release assets XGIT + marketplace

> Branch: `feat/xgit-release-assets-marketplace`
> PR: [#41](https://xgit.corp.ihuull.com/xcorp/xvpn/pulls/41)
> Fase: marketplace / XGIT releases

## Objetivo

Publicar binários como assets de release no XGIT (não GitHub.com) e apontar `marketplace.yaml` / sync para essas URLs, com `workflow_dispatch` inputs propagados até o `act`.

## Contexto

- release-please cria tag + notes sem upload de binários.
- `gh release upload` no runner precisa de `POST /api/v3/.../releases/:id/assets` no forge.
- Sync hasheia URLs autenticadas (`GITHUB_TOKEN` / `XGIT_TOKEN`).

## Checklist

- [x] `ProjectReleaseAsset` + AutoMigrate + índice único release_id+name
- [x] Upload/download GH-compat + path nativo de download
- [x] `marketplace.yaml` client/chat → `xgit.corp` (não github.com)
- [x] `marketplace-sync-payload.py` Bearer no `sha256_url`
- [x] `release-client.yml` / `release-chat.yml` comentários forge + token no sync
- [x] Dispatch `inputs` → `CiJob.InputsJSON` → claim → `act --input`
- [x] `xg actions run … --input k=v [--ref]`
- [x] Docs skill `marketplace-publish` + `docs/marketplace.md`
- [x] Testes Go relevantes passam
- [x] Sem segredos no Git

## Fora de escopo

- Deploy do binário no VPS
- Mudança do anti-SSRF genérico (só short-circuit local para URLs XGIT)

## Critério de saída

- `gh release upload` / GET download no forge devolve bytes
- `xg actions run release-client --input tag=…` enfileira com inputs no claim
- Manifestos sem `github.com` nas URLs de asset

## Notas para o agente

- Não commit — parent faz ship
- Skills: `ship-pr` → `land-pr` → `deploy-xvpn-server` se server/
