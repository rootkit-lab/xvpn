# XGIT workflow — XVPN

Fluxo **PR review no XGIT** como único caminho para `main`. Forge: `xcorp/xvpn`.

Ver [AGENTS.md](../AGENTS.md).

## Setup (primeira vez)

```bash
xg auth login
xg auth status
git remote -v   # origin → git@xgit.corp.ihuull.com:xcorp/xvpn.git
```

## Ciclo por issue — porcelain (preferido, discussion-first gated)

Núcleo em Go (`xg tarefa` / `xg entregar`, origem `rootkit-lab/x-cli`). Comandos pt-BR são casca de julgamento. Para feature/mudança relevante, valida em **discussion** antes da issue; trivial (`docs`/`chore`/`fix` 1 ficheiro) pula direto.

```bash
/tarefa <o que fazer>   # decide faixa + dedup (issues abertas+fechadas E discussions)
                        #   xg tarefa buscar → { issues, discussions }
/discutir <tema>        # (normal/cuidadosa) valida em discussion: parecer Cursor + poll
                        #   xg tarefa discutir nova|parecer
                        # validado → xg tarefa nova --from-discussion N --parecer-file … (parecer inline + label)
                        #          → xg tarefa branch <tipo>/<slug>
# implementar: commits pequenos (1 por item do checklist); travou → sub-issue/sub-branch
/anotar                 # progresso na issue (obrigatório por sessão)
/replanear              # mudou escopo → reescrever body ANTES de codificar
/entregar "<tipo>: título" "Closes #N …" --resultado-file /tmp/resultado.md
                        # push + PR + espera CI + squash-merge + resultado na issue + fecha + sync main + board Done
# wiki: xg wiki edit … se a mudança afectar docs
# deploy-xvpn-server se server/ alterado
```

```mermaid
flowchart TD
  start["/tarefa"] --> faixa{Faixa}
  faixa -->|trivial| fast["issue leve + branch + /entregar"]
  faixa -->|"feature/relevante"| busca["xg tarefa buscar (issues + discussions)"]
  busca -->|issue aberta| reusar["Reusar issue"]
  busca -->|"discussion"| parecer["parecer Cursor"]
  busca -->|"nada"| novaDisc["discutir nova + parecer + poll"]
  parecer --> valida["Validacao (poll)"]
  novaDisc --> valida
  valida --> issue["xg tarefa nova --from-discussion + parecer inline + label"]
  issue --> branch["branch + PR: commits pequenos"]
  branch --> entregar["/entregar --resultado (resultado na issue + close)"]
  entregar --> wiki["wiki se necessario"]
  wiki --> release["milestone fechado -> release-please corta a tag/release"]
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

### Milestone ↔ tag/release

O milestone **agrupa** o trabalho de um ciclo; fechá-lo **não** corta a tag/release automaticamente. A release é cortada pelo `release-please` a partir dos Conventional Commits mergeados (uma PR de release por componente — server/client/chat). Fluxo: skill `release-status` (o que está pendente), `/publicar` (mergear a PR de release → tag → assets via `xg release`), `xg tag`/`xg release` para operações manuais.

## Planeamento longo prazo

- **ROADMAP.md** — fases do produto (checkboxes de arquitectura)
- **Issues XGIT** — trabalho executável (branch → PR → merge)
- Ao fechar issue que cobre item do ROADMAP, marcar `[x]` no ROADMAP na mesma PR

## Bootstrap inicial

```bash
scripts/bootstrap-xvpn-forge.sh
```

Idempotente — cria milestone, board e issues âncora do backlog actual.
