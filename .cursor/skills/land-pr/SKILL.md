---
name: land-pr
description: Espera o CI, resolve o bloqueio de merge e faz squash-merge da PR na main no XGIT (xg). Use quando o usuário disser continuar, mergear, land, ou depois de ship-pr.
---

# Land PR (squash na main)

Fecha o ciclo `start-task` → `ship-pr`. A `main` exige squash; não use bypass de proteção sem o usuário pedir.

**Forge = XGIT** (`xg pr merge`). Preferir `xg` sobre `gh`. Se o `release-please` não abrir PRs de release, checar runner + ProjectEnv (`GITHUB_GRAPHQL_URL`) — skill `xgit-github-graphql` (69.4 feito).

## Uso

```bash
.cursor/skills/land-pr/scripts/land-pr.sh [número]
```

Sem número, detecta o PR da branch atual (`xg pr view` / equivalente).

## O que o script faz

1. Estado compacto: mergeable + URL — sem payloads enormes de checks.
2. **Exige descrição** não vazia (`xg pr edit` / UI se faltar).
3. Lista a **Conversation** (`xg pr reviews`) e instrui responder via `xg pr comment` / `xg pr reply` ou na UI do xgit antes do merge. Bloqueia se houver `request_changes` aberto.
4. Aguarda CI / checks da PR.
5. Squash-merge e apaga a branch remota quando suportado.
6. `git checkout <default_branch> && git pull --ff-only` e apaga a branch local (`-D`).

## Conversas (CLI)

```bash
xg pr reviews 12
xg pr comment 12 --body "feito: …"
xg pr reply 12 --to 34 --body "corrigido em …"
xg pr edit 12 --body-file /tmp/body.md
```

## Depois do merge

1. **`encerrar-task`** — `xg issue close N` (issue referenciada no body `Closes #N`).
2. Mover item no board Backlog para Done (opcional).

### Painel / servidor

Se a PR alterou `server/` ou `server/web/`, rode a skill `deploy-xvpn-server`.
Se a PR for `chore(main): release xvpn-chat|xvpn-client|xvpn-server`, rode `marketplace-publish` / `release-status` — o catálogo **não** atualiza só com merge de feat.
