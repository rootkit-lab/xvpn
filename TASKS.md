# TASKS — CI path filters + docs paridade GitHub

> Branch: `chore/ci-path-filters`
> PR: https://xgit.corp.ihuull.com/xcorp/xvpn/pulls/47
> Fase: chore / ROADMAP 47.1 + 71 (docs)

## Objetivo

Acelerar o ciclo de PR com path filters no `ci.yml` e documentar gaps reais de paridade GitHub (PR UX + Actions checks) em ROADMAP/PLAN — sem implementar a UI/forge completa nesta branch.

## Contexto

- Só `client-*` tinha filtro; `chat-linux` (Wails/GTK) rodava em todo PR.
- XGIT exige check por nome de **workflow** (`ci`); jobs skipped OK.
- Fase 47 / 69 marcadas `[x]` mas faltam Compare/commit detail e checks por job.

## Checklist

- [x] Job `changes` com outputs `client`/`chat`/`server`/`web`/`marketplace` (+ `HEAD~1` na main; `ci.yml` → all)
- [x] `if:` em todos os jobs; Windows cross-compile só push `main` + client
- [x] ROADMAP: Fase 47.1 (PR UX residual) + Fase 71 (Actions checks)
- [x] PLAN.md + `docs/areas/xgit.md` alinhados
- [x] Comentário no topo do `ci.yml` atualizado
- [x] Sem segredos no Git

## Fora de escopo

- UI Compare / commit detail / Markdown autolink (Fase 47.1 — PRs futuras)
- Checks por job no forge / Check Runs API (Fase 71)
- Agregador `ci-ok` (desnecessário com required = workflow)

## Critério de saída

- Diff só em `server/internal/**` não dispara `chat-linux` / `web` / client.
- ROADMAP tem 47.1 e 71 abertos; PLAN e xgit.md apontam os gaps.

## Notas para o agente

- Skills: `start-task` → trabalho → `ship-pr` → `land-pr`
- Nunca commit em `main`.
