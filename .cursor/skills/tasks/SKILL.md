---
name: tasks
description: >-
  Cria, consulta ou sincroniza issue XGIT da tarefa actual (objectivo, escopo,
  riscos, wireframe, como melhorar). Use ao iniciar tarefa, quando o usuário
  pedir alteração de escopo/refinar/mudar plano, actualizar task, ou checklist
  da branch. Sempre actualizar a issue quando o pedido mudar o trabalho.
---

# Issues XGIT (tarefa ↔ PR)

Toda tarefa não-trivial tem **issue no XGIT** (`xcorp/xvpn`). A issue é o contrato vivo do PR.

Template canónico: [`docs/templates/issue-body.md`](../../../docs/templates/issue-body.md) · fluxo: [`docs/XGIT-WORKFLOW.md`](../../../docs/XGIT-WORKFLOW.md).

## Regra de ouro — sincronizar sempre

| Situação do usuário | Acção do agente (antes de codificar) |
|---------------------|--------------------------------------|
| "muda", "altera", "refina", "adiciona", "remove do escopo" | `xg issue edit N --body-file` com body actualizado |
| Progresso / commit entregue | `xg issue comment N` ou script `update-issue.sh comment` |
| Pedido vago — "como melhorar?" | `update-issue.sh melhorar N "…" "…"` com 1–3 quick wins |
| Nova tarefa | `xg issue create` com template completo |

**Nunca** deixe a issue desactualizada se o utilizador pediu mudança de plano. Actualize a issue, depois continue a implementar.

## Quando usar

1. Depois de `start-task` / `xvpn-branch-task`.
2. Quando o usuário pedir criar task, actualizar task, refinar escopo, ou checklist da PR.
3. **Imediatamente** quando o pedido alterar objectivo, escopo, riscos ou UI.
4. Antes de `ship-pr` — body da issue alinhado com o diff.

## O que o agente faz

1. Confirma branch ≠ `main`/`master`.
2. Identifica issue `#N` (branch, conversa, ou `xg issue list`).
3. Cria ou edita issue com **todas** as secções do template (wireframe = N/A se backend).
4. Secção **Como melhorar?** — **sempre** 1–3 bullets accionáveis para o utilizador continuar depressa.
5. PR com `Closes #N` · merge → `xg issue close N`.

## Template (resumo)

Ver ficheiro completo em `docs/templates/issue-body.md`. Secções obrigatórias:

| Secção | Quando |
|--------|--------|
| Objetivo | sempre |
| Contexto | sempre |
| Detalhes | ficheiros, decisões, comandos teste |
| Wireframe | UI/UX — ASCII ou mermaid; senão `_N/A — sem UI_` |
| Escopo | checkboxes executáveis |
| Fora de escopo | evitar scope creep |
| Riscos | tabela impacto/mitigação (mín. 1 linha) |
| Critério de aceite | mensurável |
| Como melhorar? | **sempre** 1–3 quick wins |

## Scripts

```bash
# Progresso rápido
.cursor/skills/tasks/scripts/update-issue.sh comment 12 "## Feito\n- …"

# Reescrever body (mudança de escopo)
cp docs/templates/issue-body.md /tmp/issue-body.md  # editar
.cursor/skills/tasks/scripts/update-issue.sh body 12 /tmp/issue-body.md

# Quick wins para continuar
.cursor/skills/tasks/scripts/update-issue.sh melhorar 12 "teste Windows VM" "Vitest polling"
```

## Relação com outros arquivos

| Recurso | Papel |
|---|---|
| Issue XGIT | Trabalho **desta branch/PR** (fonte da verdade operacional) |
| `ROADMAP.md` | Fases longo prazo |
| `PLAN.md` | Arquitectura |
| `docs/templates/issue-body.md` | Template copy-paste |
