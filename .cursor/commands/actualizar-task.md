# Actualizar task

> **Preferir `/anotar`** (progresso) ou `/replanear` (mudança de escopo).


Sincroniza a issue XGIT **sem parar o teu fluxo**. A issue é a **fonte segura** do que foi feito — o agente **deve** comentar.

## Qual modo usar?

| Situação | Acção |
|----------|-------|
| Vai começar a codificar | `start` → board **In Progress** |
| Fez progresso / commit | `comment` (**obrigatório** por sessão) |
| Usuário pediu **alteração** de plano/escopo/UI | `body` (reescrever) |
| Entrega completa / merge | `done --close` → board **Done** |
| Quer quick wins para continuar | `melhorar` |

## Comandos

```bash
# Início
.cursor/skills/tasks/scripts/update-issue.sh start N --assign rootkit

# Progresso
.cursor/skills/tasks/scripts/update-issue.sh comment N "## Progress (preferir PR comment; issue so nota curta #206)
- feito: …
- pendente: …"

# Mudança de escopo
cp docs/templates/issue-body.md /tmp/issue-body.md   # editar
.cursor/skills/tasks/scripts/update-issue.sh body N /tmp/issue-body.md

# Fecho
.cursor/skills/tasks/scripts/update-issue.sh done N --close

# Board / assign manual
.cursor/skills/tasks/scripts/update-issue.sh board N "In Progress"
.cursor/skills/tasks/scripts/update-issue.sh assign N rootkit
```

## Agente

- **Proibido** walls de Progress na issue (#206); detalhe no PR, checklist/nota curta na issue.
- **In Progress** ao implementar; **Done** só após aceite.
- Mudança de plano no chat → `body` **antes** de codificar.
