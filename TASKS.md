# TASKS — PR UX P2 (lista + draft + subscribe)

> Branch: `feat/xgit-pr-ux-471-p2`
> PR: _(abrir após ship-pr)_
> Fase: 47.1 P2

## Objetivo

Fechar gaps P2 da Fase 47.1: filtros na lista de PRs, draft, subscribe, `closes #n`.

## Checklist

- [x] Lista MR: filtros author/assignee/reviewer/label/sort + contagens + checks icon
- [x] Draft PR (create + ready for review + merge blocked)
- [x] Subscribe (`POST …/watch`)
- [x] Linked issues (`closes #n`) + auto-close no merge
- [x] docs/api.md + ROADMAP 47.1 P2
- [ ] ship-pr → land-pr → deploy

## Critério de saída

- `/pulls` com filtros GitHub-style e ícone de CI
- Draft na compare e no PR; subscribe na página do PR
- Merge fecha issues referenciadas com closes/fixes/resolves #n
