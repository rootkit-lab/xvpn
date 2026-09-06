# XGIT — Bots, Actions e criação de issue via Cursor (design)

Status: **iterativo** (Fase 9 do épico [#183](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/183); Action `issue-draft` em [#192](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/192)).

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
| Issue draft | job `issue-draft` → `.github/scripts/cursor-issue-draft.py` → `xg tarefa nova` | sim |
| Wikis | `xg wiki` (edição) | parcial |
| Board | `xg project item add/move` (Todo/In Progress/Done) | sim |

Feed de atividade de agentes: [`server/web/src/pages/xgit-agents-page.tsx`](../../server/web/src/pages/xgit-agents-page.tsx).

## Criação inteligente de issue (Cursor + Action)

1. Gatilho: chat local, **`workflow_dispatch` / `repository_dispatch` (`issue_draft`)** em `issue-draft.yml`, ou hook futuro.
2. Agente Cursor (CLI `agent` no runner — mesmo padrão do `cursor-review`; skill SDK para integrações fora do forge) redige o **body** em `docs/templates/issue-body.md`.
3. Dedup: `xg tarefa buscar` antes de criar (abort se houver abertas semelhantes, salvo `--force`).
4. Cria via `xg tarefa nova --body-file` (`.github/scripts/cursor-issue-draft.py`) → board Todo.

Reaproveitar: `xgit-agents-page.tsx` (feed), jobs `cursor-review` / `issue-draft`, `agent_label`.

## Assign → execute (RoleBot)

Epic [#194](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/194) — sub-issues #195–#199.

Quando um humano **assign** uma issue a um utilizador `RoleBot` (SA forge com `forge_username`, ex. `ci-xvpn`) que é **ProjectMember**:

1. `applyIssueAssigned` move o card (comportamento antigo) e chama `maybeStartIssueAgentRuns`.
2. Cria `store.IssueAgentRun` (`iar-…`) com idempotency `iar:<project>:<issue>:<bot>` (não confundir com `AgentSwarmRun`).
3. Se `ProjectEnv` `ASSIGN_AGENT_PREFER_CODESPACE=true`, tenta codespace remoto + bootstrap headless (`agent-runner`); senão (ou se falhar) enfileira workflow **`assign-agent`** (`workflow_dispatch` / `repository_dispatch` `assign_agent`).
4. Worker (`.github/scripts/cursor-assign-agent.py`): `CURSOR_API_KEY` + `XGIT_TOKEN` → Cursor CLI `agent -p --force --trust` → branch `feat/<N>-…` → **`git push` via Basic** (`setup-xg` credential helper + fallback `https://<bot>:<token>@host/…`) → `xg pr create` com `Closes #<N>` → comentários com `--cursor` (`agent_label`) → `PATCH /agent-runs/:id`.
5. UI: Agents page aba **Runs**; issue sidebar mostra `agent_runs`; API `GET/PATCH …/agent-runs` + `POST …/retry`.

Gates: só `RoleBot` + membership; humanos continuam só a mover o board. Sem `CURSOR_API_KEY` o job fica **verde** e o run passa a `skipped`. Model default `composer-2.5` (override `ASSIGN_AGENT_MODEL`).

> **Smoke (#203):** assign `ci-xvpn` → `IssueAgentRun` + `git push` após fix #260 (`rejectSecretPush` / `privateKeyNeedles`); deploy servidor `a2d029d`.

Runbooks: [`forge-service-account.md`](../runbooks/forge-service-account.md), [`xgit-runner.md`](../runbooks/xgit-runner.md), [`codespaces.md`](../runbooks/codespaces.md).


## Higiene de progresso (#206)

- **Detalhe tecnico / Progress walls** -> `xg pr comment` (MR) assim que existir PR.
- **Issue** fica limpa: checklist `- [ ]` -> `- [x]` no body + comentario curto (resumo + link do PR).
- O worker `cursor-assign-agent.py` ja faz isto: progresso no PR, checklist na issue, e falha se o dirty tree tiver secrets/paths proibidos.
- Antes do PR: nota curta na issue (sem wall de logs).

## Próximos passos (iterativo)

- [x] Endpoint de token de **service account** no forge (pré-req de bots em Actions **e** do self-update permanente do `xg` — #184 / #186).
- [x] Bot mínimo: comentar em issue nova com checklist de dedup/wireframe (`xbot` via `applyIssueOpened`, #188).
- [x] Action `issue-draft` (Cursor CLI `agent` no runner → `xg tarefa nova`; #192). Cloud Agents não clonam o XGIT — mesmo padrão do `cursor-review`.
- [x] Assign RoleBot → `IssueAgentRun` + Action `assign-agent` / codespace headless (#194–#199).
- [x] Espelho `server/cmd/xg` removido (#184): `cursor-pr-review.py`/`release-client.yml` usam o `xg` assado na imagem de CI (`registry.corp/xcorp/xvpn:ci-*`).
- [x] Ops: SA `ci-xvpn` + `XGIT_TOKEN` ApiKey + self-update (`.github/scripts/ci-self-update-xg.sh`, #187).
