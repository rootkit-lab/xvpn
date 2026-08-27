---
name: tasks
description: >-
  Cria ou consulta issue XGIT amarrando a tarefa actual a branch/PR (objectivo,
  escopo, critério). Use ao iniciar tarefa não-trivial, após start-task, ou
  quando o usuário pedir checklist da branch. Substituiu TASKS.md local.
---

# Issues XGIT (tarefa ↔ PR)

Toda tarefa não-trivial neste repo tem uma **issue no XGIT** (`xcorp/xvpn`). A issue é o contrato do PR: o que fazer, o que não fazer, e quando fechar.

Ver [docs/XGIT-WORKFLOW.md](../../../docs/XGIT-WORKFLOW.md).

## Quando usar

1. Depois de `start-task` ou skill `xvpn-branch-task` (issue + branch).
2. Quando o usuário pedir "criar task", "checklist da PR", ou "continuar a tarefa".
3. Antes de `ship-pr` — confira se o body da issue bate com o diff.

## O que o agente faz

1. Confirma que **não** está em `main`/`master`.
2. Lista issues abertas: `xg issue list --repo xcorp/xvpn --state open`
3. Se não existir issue, cria com `xg issue create` (ver template abaixo).
4. Após abrir o PR (`ship-pr`), inclui `Closes #N` no body.
5. Progresso via `xg issue comment N --body "…"`.
6. Ao concluir: `land-pr` → `xg issue close N` → mover board para Done.

Não invente trabalho fora do pedido do usuário. Se a tarefa mudar de rumo, edite a issue (`xg issue edit`) antes de continuar.

## Template do body da issue

```markdown
## Objetivo

Uma frase: o que este PR entrega e por quê.

## Contexto

Bullet curto (arquitetura / invariante). Link para `PLAN.md` §… ou `docs/areas/…` se existir.

## Escopo

- [ ] …
- [ ] Testes Go/UI relevantes passam
- [ ] `PLAN.md` / `ROADMAP.md` / docs da área actualizados (se arquitetura)
- [ ] Sem segredos no Git (chave SSH, token BitLaunch, `.env`)

## Fora de escopo

- …

## Critério de aceite

Como validar no VPS ou no painel (1–3 bullets).

## Branch

`<tipo>/<slug>`

## Notas para o agente

- Skills: `xvpn-branch-task` → trabalho → `ship-pr` → `land-pr` → `deploy-xvpn-server` se server/
- Nunca commit em `main`. Nunca `git commit --no-verify` sem confirmação.
```

## Relação com outros arquivos

| Recurso | Papel |
|---|---|
| Issue XGIT | Trabalho **desta branch/PR** |
| `ROADMAP.md` | Fases do produto (longo prazo) |
| `PLAN.md` | Decisões de arquitetura |
| `docs/areas/*` | Runbook/doc por área (compute, xgit, …) |
