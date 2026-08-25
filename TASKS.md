# TASKS — Default branch + settings estilo GitHub

> Branch: `feat/repo-default-branch-settings`
> PR: _(abrir com ship-pr)_
> Fase: XGIT parity / settings

## Objetivo

Fonte de verdade por repo para `default_branch` (como GitHub): DB + HEAD bare + API/CLI/UI; proteções amarradas ao nome/padrão da branch.

## Checklist

- [x] `Project.DefaultBranch` + `forge.Set/ReadDefaultBranch` (symbolic-ref HEAD)
- [x] `ghDefaultBranch`: setting → HEAD → heurística main/master
- [x] PATCH projeto + PATCH `/api/v3/repos/:owner/:repo` com `default_branch`
- [x] Ao mudar default: atualiza HEAD; garante branch na lista protegida
- [x] `xg pr create` / ship-pr / land-pr usam default do repo
- [x] UI Git: seletor Default branch + docs `docs/cli/xg.md`
- [x] Testes Go relevantes
- [ ] PR + land + deploy

## Fora de escopo

- Rulesets GitHub completos (bypass allowances, code owners, conversation resolution)
- Migração automática de repos legados para `main`

## Critério de saída

- `xg repo view` / compat REST devolvem `default_branch` do setting
- `xg pr create` sem `--base` abre PR contra o default (ex.: `master` em evilsuite)
- PATCH default_branch muda `git symbolic-ref HEAD` no bare
