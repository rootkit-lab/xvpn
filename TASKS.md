# TASKS — Fase 70 (distribuição MVP)

> Branch: `feat/xg-release-cli`
> PR: _(abrir após ship-pr)_
> Fase: 70 — Distribuição e fechamento MVP

## Objetivo

`xg release view|create|upload` no CLI; workflows de release publicam assets sem `gh`. Depois: fechar 70.1 (assets + marketplace).

## Contexto

- Fase 47.1 fechada; deploy server feito.
- Tag `xvpn-server-v0.1.3` retroativa no forge.
- Runner: overlay tag + `--artifact-server-path` (PRs #52–#53).
- Publish falhou com `gh: command not found` → migrar para `xg release`.

## Checklist

- [x] Fase 47.1 merge box `[x]`
- [x] Tag `xvpn-server-v0.1.3` no forge
- [x] `xg release view|create|upload` (`server/cmd/xg/release.go`)
- [x] Workflows `release-client` / `release-chat` usam `xg release`
- [x] PLAN §13.9 + `docs/cli/xg.md` + ROADMAP 70.1
- [ ] ship-pr → land-pr
- [ ] Re-disparar `release-client` / `release-chat` (tags `0.1.7` / `0.1.5`)
- [ ] Confirmar assets na release + marketplace sync
- [ ] ROADMAP 70.1 `[x]`

## Fora de escopo

- 70.2 Windows E2E; 70.3 cancelar VPS `.72`; Fase 71

## Critério de saída

- Releases no xgit.corp com `.deb`/`.exe`; client/chat no marketplace
- Nenhum `gh release` nos workflows de publish

## Notas

- Dispatch: `POST …/actions/:workflow/dispatch` com `{inputs:{tag:…}}` (CLI local sem `--input` ainda).
- `release-please` continua REST/GraphQL compat — não trocar.
