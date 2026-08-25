# TASKS — Corrigir migração SQLite default_branch

> Branch: `fix/sqlite-default-branch-migrate`
> PR: _(abrir com ship-pr)_

## Objetivo

Restaurar `finishOpen` (AutoMigrate + migrações de coluna) no path SQLite gravável — regressão que deixou `projects.default_branch` ausente em produção.

## Checklist

- [x] `openSQLite(writable)` → `finishOpen` (não `finishOpenReadOnly`)
- [x] `HasColumn(..., "default_branch")` snake_case
- [x] Teste legado `TestOpen_AddsDefaultBranchToLegacyProjects`
- [ ] go test store; ship-pr → land → deploy
- [ ] Verificar coluna em prod após restart

## Critério de saída

Boot sem `no such column: default_branch`; `PRAGMA table_info(projects)` inclui `default_branch`.
