---
name: start-task
description: Cria uma branch de trabalho a partir da main actualizada, seguindo a convenção de nomenclatura do CONTRIBUTING.md (feat/, fix/, chore/, security/, docs/). Use sempre que uma nova tarefa não-trivial for iniciada neste projeto, antes de editar qualquer arquivo — nunca edite/commite directamente na main.
---

# Iniciar uma tarefa (start-task)

Este projeto segue [GitHub Flow](../../../CONTRIBUTING.md) com `main` protegida. Toda tarefa começa com **issue XGIT + branch** — nunca editando directo em `main`.

## Uso preferido (issue + branch)

Use a skill **`xvpn-branch-task`** ou o command `/criar-task` — cria issue no XGIT e branch na ordem correcta.

## Uso alternativo (só branch)

```bash
.cursor/skills/start-task/scripts/start-task.sh <tipo>/<descricao-curta>
```

Onde `<tipo>` é um de: `feat`, `fix`, `chore`, `security`, `docs` (ver `CONTRIBUTING.md`).

Exemplo:

```bash
.cursor/skills/start-task/scripts/start-task.sh feat/enrollment-endpoint
```

## O que o script faz

1. Verifica se há mudanças não commitadas na branch actual — se houver, aborta.
2. Muda para `main` e actualiza via `git pull --ff-only`.
3. Cria e troca para a nova branch a partir da `main` actualizada.

## Depois de criar a branch

1. Se ainda não existir issue: skill **`xvpn-branch-task`** ou **`tasks`** (`xg issue create`).
2. Trabalhe normalmente, commits pequenos em [Conventional Commits](https://www.conventionalcommits.org/).
3. Quando terminar, use **`ship-pr`** com body `Closes #N`.
