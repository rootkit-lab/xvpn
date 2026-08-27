# Actualizar task

Sincroniza a issue XGIT **sem parar o teu fluxo**.

## Qual modo usar?

| Situação | Acção |
|----------|-------|
| Fez progresso / commit | `comment` |
| Usuário pediu **alteração** de plano/escopo/UI | `body` (reescrever) |
| Quer quick wins para continuar | `melhorar` |

## Comandos

```bash
# Progresso (rápido)
.cursor/skills/tasks/scripts/update-issue.sh comment N "## Progresso
- feito: …
- pendente: …"

# Mudança de escopo (editar template e reenviar body)
cp docs/templates/issue-body.md /tmp/issue-body.md   # editar
.cursor/skills/tasks/scripts/update-issue.sh body N /tmp/issue-body.md

# Quick wins — como melhorar?
.cursor/skills/tasks/scripts/update-issue.sh melhorar N "teste em VM" "doc runbook"
```

Board (opcional): `xg project item move 1 <item-id> --column "In Progress"`

## Agente

Quando o usuário pedir alteração **no chat**, actualizar a issue **antes** de codificar — skill **`tasks`**.
