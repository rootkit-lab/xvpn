# Anotar progresso

> Detalhe tecnico -> `xg pr comment` (#206). Issue: checklist + nota curta.

# /anotar — progresso na issue

Comentar o andamento na issue da branch (obrigatório por sessão de trabalho).

```bash
xg issue comment N --body "o que foi feito / próximo passo"
# ou board + comentário:
.cursor/skills/tasks/scripts/update-issue.sh comment N "…"
```

Início da implementação: `update-issue.sh start N --assign rootkit` (board In Progress).

## Commits pequenos e quando travar

- **1 commit por item do checklist** da issue/PR — não fugir do escopo.
- Travou muito num item? Pedir review, avaliar **sub-issue/sub-branch** a partir da branch atual (`xg issue create --parent N` + `xg tarefa branch`), `push`, e continuar aqui.

Não implementar sem comentar. Ver skill **tasks**.
