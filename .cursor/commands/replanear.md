# /replanear — mudou o escopo

Quando o pedido muda **objectivo, escopo, UI, riscos ou critérios**, reescrever o body da issue **antes** de codificar.

```bash
# reescrever body completo
cp docs/templates/issue-body.md /tmp/issue-body.md   # editar
xg issue edit N --body-file /tmp/issue-body.md

# secção "Como melhorar?" (1–3 quick wins)
.cursor/skills/tasks/scripts/update-issue.sh melhorar N "quick win 1" "quick win 2"
```

Não deixar divergência entre chat, código e issue. Ver skills **tarefa** / **tasks**.
