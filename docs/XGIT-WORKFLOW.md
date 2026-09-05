# XGIT workflow — XVPN

Fluxo **PR review no XGIT** como único caminho para `main`. Forge: `xcorp/xvpn`.

Ver [AGENTS.md](../AGENTS.md).

## Setup (primeira vez)

```bash
xg auth login
xg auth status
git remote -v   # origin → git@xgit.corp.ihuull.com:xcorp/xvpn.git
```

## Ciclo por issue — porcelain (preferido)

Núcleo em Go (`xg tarefa` / `xg entregar`, origem `rootkit-lab/x-cli`). Comandos pt-BR são casca de julgamento.

```bash
/tarefa <o que fazer>   # decide faixa + dedup (abertas+fechadas) + issue + branch
                        #   xg tarefa buscar | xg tarefa nova | xg tarefa branch [| init .tarefa/]
# implementar + commits na branch
/anotar                 # progresso na issue (obrigatório por sessão)
/replanear              # mudou escopo → reescrever body ANTES de codificar
/entregar "<tipo>: título" "Closes #N …"
                        # push + PR + espera CI + squash-merge + fecha issue + sync main + board Done
# deploy-xvpn-server se server/ alterado
```

## Ciclo por issue — manual (stubs)

```bash
/criar-task          # xg issue create (template rico) + branch
/actualizar-task     # progresso rápido (comment)
/refinar-task        # mudança de escopo → reescrever body
/ship-pr             # git push + xg pr create (body: Closes #N)
/land-pr             # xg pr merge --squash --delete-branch
/encerrar-task       # xg issue close N
```

## Template de issues

Modelo completo: [`docs/templates/issue-body.md`](templates/issue-body.md)

Secções: Objetivo · Contexto · Detalhes · **Wireframe** (ASCII/mermaid ou N/A) · Escopo · Fora de escopo · **Riscos** · Critério de aceite · **Como melhorar?** (1–3 quick wins).

Script rápido: `.cursor/skills/tasks/scripts/update-issue.sh` (`comment` | `body` | `melhorar`).

**Regra:** quando o pedido mudar o plano, actualizar a issue (`/refinar-task` ou `update-issue.sh body`) **antes** de codificar.

O board **Backlog** (`xcorp/xvpn` project 1) move cartões sozinho: issue nova → Todo; assign / branch `feat/<N>-slug` / PR ligado → In Progress; close ou merge com `Closes #N` → Done. Aba Workflows no project. `xg project item add` após criar a issue é opcional (auto-add).

## Comandos xg úteis

| Comando | Descrição |
|---------|-----------|
| `xg issue list --repo xcorp/xvpn` | Issues abertas |
| `xg issue create --title "feat: …" --labels feat --milestone 1 --body-file /tmp/body.md` | Nova issue |
| `xg issue comment N --body "…"` | Actualizar progresso |
| `xg pr create --title "feat(scope): …" --body "Closes #N"` | Abrir PR |
| `xg pr merge N --squash --delete-branch` | Merge |
| `xg issue close N` | Fechar issue |
| `xg project view 1 --repo xcorp/xvpn` | Board Backlog |

## Labels (via `--labels` na issue)

| Label | Uso |
|-------|-----|
| `feat` | Feature |
| `fix` | Correção |
| `chore` | Manutenção |
| `docs` | Documentação |
| `security` | Segurança |
| `ops` | Deploy / infra |

Milestone activo: **2026-Q3** (número 1).

## Milestones e board

- Milestone trimestral por repo (`2026-Q3`, …)
- Board **Backlog** (kanban): Todo · In Progress · Done
- Issues ligadas ao board via `xg project item add 1 --issue N --column "…"`

## Planeamento longo prazo

- **ROADMAP.md** — fases do produto (checkboxes de arquitectura)
- **Issues XGIT** — trabalho executável (branch → PR → merge)
- Ao fechar issue que cobre item do ROADMAP, marcar `[x]` no ROADMAP na mesma PR

## Bootstrap inicial

```bash
scripts/bootstrap-xvpn-forge.sh
```

Idempotente — cria milestone, board e issues âncora do backlog actual.
