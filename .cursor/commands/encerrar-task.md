# Encerrar task

> **Preferir `/entregar`** (fecha a issue + move board ao mergear). Este stub fecha a issue manualmente.


Após merge do PR em `main`:

1. Confirmar PR merged (`xg pr list --state merged`)
2. `git checkout main && git pull --ff-only`
3. **Comentário final** + board Done:
   ```bash
   .cursor/skills/tasks/scripts/update-issue.sh done N --close
   ```
   (equivale a comment + `xg project item move 1 <item-id> --column Done` + `xg issue close`)
4. Se a issue cobria item do ROADMAP, confirmar checkbox `[x]` na PR merged.

**Não** fechar issue sem mover o card para **Done** no project Backlog (#1).
