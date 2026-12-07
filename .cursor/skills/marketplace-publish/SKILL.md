---
name: marketplace-publish
description: Explica e executa a publicação de um app do catálogo (xvpn-chat, xvpn-client). Use quando o usuário não vê o chat/app no marketplace, Apps do cliente desktop, ou /my/marketplace — o sync ignora source:build sem release no XGIT.
---

# Publicar no marketplace

O painel e o cliente desktop leem `GET /api/marketplace/apps`. O sync (`marketplace-sync.yml` / `release-chat.yml` / `release-client.yml`) **pula** apps `source: build` se a URL da release 404 (sem `.deb`/`.exe`). Por isso o **XVPN Chat some do catálogo até existir tag `xvpn-chat-v*`** com assets no **XGIT**.

Não invente linha no banco. Não espere o feat na `main` sozinho popular o Apps.

## Checklist

1. `release-status` — PR `chore(main): release xvpn-chat|xvpn-client X.Y.Z` com label `autorelease: pending`.
2. Land essa PR (`land-pr`) **depois** dos feats que devem entrar na versão (a primeira release acumula tudo desde `0.0.0`).
3. A tag dispara `release-chat.yml` / `release-client.yml` → release no **XGIT** (`xg release upload` no job publish) + `POST /api/marketplace/sync`.
   Se a tag veio do release-please (`GITHUB_TOKEN` / forge), o `on: push: tags` **não roda**. Dispare via forge:

   ```bash
   xg actions run release-client --input tag=xvpn-client-v0.1.7
   xg actions run release-chat --input tag=xvpn-chat-v0.1.5
   # (também válido: xg actions run --input tag=… release-client)
   ```

   Sem `.deb`/`.exe` na release do XGIT o sync **pula** o app — foi o caso da `xvpn-client-v0.1.7` (só notes, sem assets).
4. Confirme: o app aparece em `/my/marketplace` e no Apps do `xvpn-client` (filtrado pela plataforma do SO).

## URLs

`apps/*/marketplace.yaml` aponta para:

`https://xgit.corp.ihuull.com/api/v3/repos/xcorp/xvpn/releases/download/<tag>/<arquivo>`

Não use `github.com`. O script `marketplace-sync-payload.py` envia `Authorization: Bearer` (`GITHUB_TOKEN` / `XGIT_TOKEN` / `XVPN_PUBLISH_TOKEN`) ao hashear esses URLs.

## Se o catálogo ainda estiver vazio

- Tag existe mas sync falhou → `xg actions run marketplace-sync` (ou `workflow_dispatch` em `marketplace-sync.yml`).
- Sem PR de release → o `release-please` ainda não viu um `feat`/`fix` naquele pacote; não crie a tag na mão.
- Cliente desktop só lista assets da plataforma atual (Linux não mostra `.exe`).
