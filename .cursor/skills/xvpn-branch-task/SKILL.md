---
name: xvpn-branch-task
description: >-
  Planeia trabalho antes de codificar: dedup issues XGIT, cria issue + branch,
  nunca trabalhar em main. Use quando o usuário pedir criar task, nova branch,
  ou "criar task".
---

# XVPN — issue XGIT + branch

Cria issue no XGIT + branch **antes** de qualquer código. **Proibido trabalhar em `main`.**

Forge: `xcorp/xvpn` · board **Backlog** (#1) · milestone **2026-Q3** (#1).

## Regra absoluta

| Proibido | Obrigatório |
|----------|-------------|
| Commit em `main` / `master` | Branch `feat/*`, `fix/*`, `chore/*`, `security/*`, `docs/*` |
| Código sem issue | `xg issue create` com body (objectivo, escopo, critério) |
| Progresso só local | `xg issue comment` após cada entrega |

## Fluxo (sempre nesta ordem)

1. **Verificar branch:** `git branch --show-current` — se `main`, parar.
2. `xg issue list --repo xcorp/xvpn --state open` — dedup por título.
3. Escrever body em ficheiro temp; `xg issue create --repo xcorp/xvpn --title "<tipo>: …" --labels <tipo> --milestone 1 --body-file …`
4. `git checkout main && git pull --ff-only && git checkout -b <prefixo>/<slug>`
5. `xg project item add --repo xcorp/xvpn 1 --issue <N> --column Todo`
6. Só então implementar.

## Durante implementação

- `xg issue comment <N> --body "…"` para feito/erros.
- `ship-pr` (com `Closes #N`) → `land-pr` → `encerrar-task` (`xg issue close`).

## Validação padrão

- Go: `gofmt`, `go test ./...` nos pacotes alterados
- Frontend: eslint/prettier quando aplicável
- ROADMAP.md: marcar checkboxes na mesma PR se a issue cobrir fase listada

## Referência

- [docs/XGIT-WORKFLOW.md](../../docs/XGIT-WORKFLOW.md)
