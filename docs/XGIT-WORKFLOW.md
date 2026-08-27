# XGIT workflow — XVPN

Fluxo **PR review no XGIT** como único caminho para `main`. Forge: `xcorp/xvpn`.

Ver [AGENTS.md](../AGENTS.md).

## Setup (primeira vez)

```bash
xg auth login
xg auth status
git remote -v   # origin → git@xgit.corp.ihuull.com:xcorp/xvpn.git
```

## Ciclo por issue

```bash
/criar-task          # xg issue create + branch
# implementar + commits na branch
/actualizar-task     # xg issue comment (progresso)
/ship-pr             # git push + xg pr create (body: Closes #N)
# review + CI verde
/land-pr             # xg pr merge --squash --delete-branch
/encerrar-task       # xg issue close N
# deploy-xvpn-server se server/ alterado
```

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
