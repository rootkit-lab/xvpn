# Encerrar task

Após merge do PR em `main`:

1. Confirmar PR merged (`xg pr list --state merged`)
2. `git checkout main && git pull --ff-only`
3. `xg issue close --repo xcorp/xvpn <N>`
4. Opcional: mover item no board — `xg project item move 1 <item-id> --column Done`

Se a issue cobria item do ROADMAP, confirmar checkbox `[x]` na PR merged.
