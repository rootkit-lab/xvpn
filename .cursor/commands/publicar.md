# /publicar — release / marketplace

Publicar uma versão (server/client/chat) ou app do marketplace.

## Ver o que está pendente

```bash
# PRs de release do release-please (por componente)
# skill: release-status
```

## Publicar

- Release: mergear a PR de release do componente → tag → assets (`xg release`). Skill **release-status**.
- App do marketplace (xvpn-chat, xvpn-client): skill **marketplace-publish** (sync ignora `source:build` sem release no XGIT).

Skills: **release-status** · **marketplace-publish**. Não confundir com `/entregar` (que é merge de PR de código).
