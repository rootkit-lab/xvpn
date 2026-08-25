# TASKS — merge enfileira push (release-please)

> Branch: `fix/merge-enqueue-push-release-please`
> PR: _(abrir)_
> Fase: **69.4** (smoke)

## Objetivo

Após merge de PR, o forge deve enfileirar workflows `on.push` (ex. `release-please`), não só `pull_request`. ProjectEnv `GITHUB_*` já está via API; falta o evento push + dispatch manual.

## Checklist

- [x] No merge: `enqueueMatchingWorkflows` com `push` além de `mr`
- [x] `workflow_dispatch` em `release-please.yml`
- [ ] PR + land + deploy
- [ ] `xg actions run release-please` smoke
- [ ] ROADMAP 69.4 `[x]` se verde
