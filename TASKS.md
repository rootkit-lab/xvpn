# TASKS — Fase 70 (distribuição MVP)

> Branch: `chore/phase-70-roadmap-close`
> PR: _(abrir após ship-pr)_
> Fase: 70 — Distribuição e fechamento MVP

## Objetivo

Fechar 70.1 (releases no XGIT com assets + marketplace) e preparar checklist 70.2–70.3 no ROADMAP.

## Contexto

- Fase 47.1 concluída na `main`; deploy feito.
- Tag `xvpn-server-v0.1.3` faltava no forge (PR #35) — criada retroativamente.
- `release-client` / `release-chat` precisam de `workflow_dispatch` com input `tag` (API forge).

## Checklist

- [x] Fase 47.1 — merge box marcada `[x]` no ROADMAP
- [x] Deploy `xvpn-server` (PR UX 47.1)
- [x] Tag `xvpn-server-v0.1.3` no forge
- [ ] `release-client` job #291 — assets `.deb` + NSIS na release `xvpn-client-v0.1.7`
- [ ] `release-chat` job #292 — assets na release `xvpn-chat-v0.1.5`
- [ ] Marketplace sync confirma client/chat visíveis
- [ ] ROADMAP 70.1 `[x]` + backlog legado alinhado
- [ ] ship-pr → land-pr

## Fora de escopo

- 70.2 Windows E2E (precisa VM/hardware)
- 70.3 cancelar VPS `.72` no provedor (ação manual BitLaunch)
- Fase 71 (checks por job)

## Critério de saída

- Releases `xvpn-client-v0.1.7` e `xvpn-chat-v0.1.5` no xgit.corp com `.deb`/`.exe`
- `/my/marketplace` e Apps do cliente listam os apps
- ROADMAP 70.1 marcado concluído

## Notas para o agente

- `xg actions run` local não aceita `--input`; usar API `POST …/actions/:workflow/dispatch` com `{inputs:{tag:…}}`.
- Skills: `marketplace-publish`, `release-status`.
