# TASKS — XGIT Rulesets MVP (Settings F)

> Branch: `feat/xgit-rulesets`
> PR: _(abrir com ship-pr)_
> Fase: Settings — Fase F (Rulesets MVP)

## Objetivo

`required_approvals` + `required_status_checks` em `ProtectedBranch`, enforçados no merge/`checks_block`, UI em Settings → Branches.

## Checklist

- [x] Campos em ProtectedBranch
- [x] PUT protected-branches aceita os campos
- [x] mrChecksBlock enforça approvals + status checks
- [x] UI Rules na GitCard / Settings → Branches
- [x] docs/areas/xgit.md
- [x] Testes
- [x] Sem segredos

## Fora de escopo

- Actions permissions, Codespaces machine types, bypass actors, CODEOWNERS
- Editar o plan file
