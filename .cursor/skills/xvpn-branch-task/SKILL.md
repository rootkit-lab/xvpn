---
name: xvpn-branch-task
description: >-
  Planeia trabalho antes de codificar: dedup issues, cria issue rica (wireframe,
  riscos, escopo, como melhorar) + branch. Sincroniza issue quando o usuário
  pedir alterações. Use para criar task, nova branch, refinar escopo, ou
  "actualizar issue".
---

# XVPN — issue XGIT + branch

Cria issue **completa** + branch **antes** de código. **Proibido `main`.**

Forge: `xcorp/xvpn` · board **Backlog** (#1) · milestone **2026-Q3** (#1).

Template: [`docs/templates/issue-body.md`](../../docs/templates/issue-body.md)

## Regra absoluta

| Proibido | Obrigatório |
|----------|-------------|
| Commit em `main` | Branch `feat/*`, `fix/*`, … |
| Código sem issue | Issue com template completo |
| Mudança de plano só no chat | `xg issue edit` **antes** de continuar a codificar |
| Issue sem "Como melhorar?" | 1–3 quick wins em **toda** issue |

## Criar (ordem fixa)

1. `git branch --show-current` — se `main`, parar.
2. `xg issue list --repo xcorp/xvpn --state open` — dedup.
3. Preencher [`docs/templates/issue-body.md`](../../docs/templates/issue-body.md) → `/tmp/issue-body.md`.
   - UI: wireframe ASCII (rápido) ou mermaid (fluxo).
   - Backend/ops: `Wireframe` → `_N/A — sem UI_`.
   - Riscos: tabela com pelo menos 1 linha.
   - **Como melhorar?**: 1–3 itens para o utilizador escolher e continuar.
4. `xg issue create --repo xcorp/xvpn --title "<tipo>: …" --labels <tipo> --milestone 1 --body-file /tmp/issue-body.md`
5. `git checkout main && git pull --ff-only && git checkout -b <prefixo>/<slug>`
6. `xg project item add --repo xcorp/xvpn 1 --issue <N> --column Todo`

## Quando o usuário pedir alterações

**Não espere** `/actualizar-task` — faça proactivamente:

1. Ler issue actual: `xg issue view N` (ou UI).
2. Editar `/tmp/issue-body.md` com escopo/riscos/wireframe actualizados.
3. `update-issue.sh body N /tmp/issue-body.md` ou `xg issue edit N --body-file …`
4. Comment curto: `update-issue.sh comment N "Escopo actualizado: …"`
5. Só então implementar.

## Durante implementação

- Entrega parcial → `update-issue.sh comment N "…"`
- Novo quick win identificado → `update-issue.sh melhorar N "…"`
- Board: `xg project item move 1 <id> --column "In Progress"`

## Fecho

`ship-pr` (`Closes #N`) → `land-pr` → `encerrar-task`

## Referência

- [docs/XGIT-WORKFLOW.md](../../docs/XGIT-WORKFLOW.md)
- Skill **`tasks`** — sincronização detalhada
