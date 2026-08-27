# Criar task (issue XGIT)

Planeia trabalho **antes** de codificar. **Nunca em `main`.**

## Passos (ordem fixa)

1. `git branch --show-current` — se `main`/`master`, **criar branch primeiro**
2. `xg issue list --repo xcorp/xvpn --state open` — evitar duplicados
3. Skill **xvpn-branch-task**
4. `xg issue create --repo xcorp/xvpn --title "<tipo>: <resumo>" --labels <tipo> --milestone 1 --body-file /tmp/issue-body.md`
5. Anotar número da issue (`#N`)
6. `git checkout main && git pull --ff-only`
7. `git checkout -b <prefixo>/<slug>`
8. `xg project item add --repo xcorp/xvpn 1 --issue N --column Todo`

**Não implementar** até issue criada e branch activa (salvo pedido explícito).

## Template do body (`/tmp/issue-body.md`)

```markdown
## Objetivo
…

## Escopo
- [ ] …

## Critério de aceite
…

## Branch
`<prefixo>/<slug>`

## ROADMAP
Fase X.Y (se aplicável)
```

## Prefixos válidos

`feat/` · `fix/` · `chore/` · `docs/` · `security/` · `refactor/` · `test/`

## Relacionados

- `/actualizar-task` — `xg issue comment`
- `/ship-pr` — `xg pr create` (body: `Closes #N`)
- `/encerrar-task` — `xg issue close`
