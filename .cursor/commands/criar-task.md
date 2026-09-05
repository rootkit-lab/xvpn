# Criar task (issue XGIT)

> **Preferir `/tarefa`** (despacha faixa + dedup + issue + branch). Este stub descreve o passo a passo manual.


Planeia trabalho **antes** de codificar. **Nunca em `main`.**

Template completo: [`docs/templates/issue-body.md`](../../docs/templates/issue-body.md)

## Passos (ordem fixa)

1. `git branch --show-current` — se `main`/`master`, parar
2. `xg issue list --repo xcorp/xvpn --state open` — dedup
3. Copiar template → `/tmp/issue-body.md` e preencher **todas** as secções
4. `xg issue create --repo xcorp/xvpn --title "<tipo>: <resumo>" --labels <tipo> --milestone 1 --assignee rootkit --body-file /tmp/issue-body.md`
5. `git checkout main && git pull --ff-only && git checkout -b <prefixo>/<slug>`
6. `xg project item add --repo xcorp/xvpn 1 --issue N --column Todo`
7. Ao **começar a implementar**: `update-issue.sh start N --assign rootkit`

**Não implementar** até issue + branch activas. **Comentar na issue** durante o trabalho (skill `tasks`).

## Checklist do body

- [ ] Objetivo (1 frase)
- [ ] Detalhes (ficheiros, decisões)
- [ ] Wireframe (ASCII/mermaid ou `_N/A — sem UI_`)
- [ ] Escopo com checkboxes
- [ ] Riscos (tabela)
- [ ] Critério de aceite
- [ ] **Como melhorar?** (1–3 quick wins)

## Prefixos

`feat/` · `fix/` · `chore/` · `docs/` · `security/` · `refactor/` · `test/`

## Relacionados

- `/actualizar-task` — progresso ou mudança de escopo
- `/refinar-task` — reescrever body após alteração do usuário
- `/ship-pr` · `/encerrar-task`
