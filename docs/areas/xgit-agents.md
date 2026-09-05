# XGIT — Bots, Actions e criação de issue via Cursor (design)

Status: **design** (Fase 9 do épico [#183](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/183)). Construir iterativo.

Objetivo: que o mesmo núcleo `xg` (+ MCP `x-cli`) que humanos usam também alimente **bots** e **Actions** do XGIT participando de issues, discussions, PRs e wikis — com identidade clara de agente.

## Princípios

- **Um núcleo, várias identidades.** Bots e Actions chamam `xg` como qualquer cliente; o que muda é o token e o `agent_label`.
- **Identidade de agente sempre visível.** Comentários de agente carregam `agent_label` `Cursor (<modelo>)` (ver [`server/internal/api/agent_label.go`](../../server/internal/api/agent_label.go); UI: `via <username>`). Nunca impersonar humano.
- **Menor privilégio.** Token do slug do membro/bot; nunca cross-repo. Segredos só em env do runner/VPS, nunca no Git.

## Autenticação de bot/Action

- `xg` já aceita `XGIT_TOKEN` (override de automação) além do JWE local.
- **Service account forge (#186):** `POST /api/v1/service-accounts` com `forge_username` cria um `User` `RoleBot` ligado; `POST …/keys` com `scopes: ["forge","git"]` devolve `xvpn_…` (uma vez). Usar como `XGIT_TOKEN` / `xg auth login --token`.
- O bot precisa de **ProjectMember** nos repos (least-privilege). Git: `https://<forge_username>:<secret>@xgit.corp.ihuull.com/<org>/<slug>.git`.
- Nas Actions, o token entra como secret (`secrets.XGIT_TOKEN` / ProjectEnv). Sem `forge_username` a key continua só para `/api/v1` (plataforma).
- **Rotação (#190):** `GET /api/v1/service-accounts/:id/keys` + `POST …/keys/:keyId/rotate` (secret novo uma vez; antiga `disabled`). Runbook: `docs/runbooks/forge-service-account.md`.
- Runbook curto: [`docs/runbooks/forge-service-account.md`](../runbooks/forge-service-account.md).

## Superfícies de participação

| Superfície | Como | Já existe |
|-----------|------|-----------|
| Issues | `xg issue comment --cursor --model …` | sim |
| Discussions | `xg discussion comment --cursor` | sim |
| PRs (review) | job `cursor-review` → `.github/scripts/cursor-pr-review.py` compila `xg` e comenta | sim |
| Wikis | `xg wiki` (edição) | parcial |
| Board | `xg project item add/move` (Todo/In Progress/Done) | sim |

Feed de atividade de agentes: [`server/web/src/pages/xgit-agents-page.tsx`](../../server/web/src/pages/xgit-agents-page.tsx).

## Criação inteligente de issue (Cursor SDK)

Fluxo desenhado:

1. Gatilho (chat, Action, ou hook) com o pedido em linguagem natural.
2. Agente Cursor (skill [`~/.cursor/skills-cursor/sdk`]) redige o **body** seguindo `docs/templates/issue-body.md` (Objetivo/Contexto/Wireframe/Escopo/Riscos/Aceite/Como melhorar).
3. Dedup obrigatório: `xg tarefa buscar` (abertas+fechadas) antes de criar.
4. Cria via `xg tarefa nova --body-file` (ou `xg issue create`), adiciona ao board Todo.

Reaproveitar: `xgit-agents-page.tsx` (feed), job `cursor-review` (padrão de invocar `agent` + `xg` no runner), `agent_label` para atribuição.

## Próximos passos (iterativo)

- [x] Endpoint de token de **service account** no forge (pré-req de bots em Actions **e** do self-update permanente do `xg` — #184 / #186).
- [x] Bot mínimo: comentar em issue nova com checklist de dedup/wireframe (`xbot` via `applyIssueOpened`, #188).
- [ ] Action `issue-draft` chamando Cursor SDK → `xg tarefa nova`.
- [x] Espelho `server/cmd/xg` removido (#184): `cursor-pr-review.py`/`release-client.yml` usam o `xg` assado na imagem de CI (`registry.corp/xcorp/xvpn:ci-*`).
- [x] Ops: SA `ci-xvpn` + `XGIT_TOKEN` ApiKey + self-update (`.github/scripts/ci-self-update-xg.sh`, #187).
