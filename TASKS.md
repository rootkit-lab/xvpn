# TASKS — Fase Z: desbloquear CI (P0)

> Branch: `fix/xgit-ci-unblock`
> PR: _(abrir com ship-pr)_
> Fase: P0 — CI verde antes de merge release #20

## Objetivo

Corrigir jobs `changes`, `marketplace-*`, `server` (go vet) e `release-please` no runner `act` para o pipeline voltar a verde.

## Checklist

- [x] `paths-filter`: `base: main` no `ci.yml`
- [x] PyYAML via `apt` (PEP 668) em `ci.yml` e `marketplace-sync.yml`
- [x] `go vet`: `noopRunner` implementa `SetUserShell` + `AddUserToGroup`
- [x] `release-please`: `continue-on-error` + step informativo quando PR já existe
- [ ] Deploy `main` atual (Webhooks/Environments UI em produção)
- [ ] Smoke: re-run CI em `main` e PR #20 verde
- [x] Docs `xgit-runner.md` atualizado

## Fora de escopo

- Actions UX, Environments (já na main — só falta deploy)
- Editar o plan file
