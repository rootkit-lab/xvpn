---
name: land-pr
description: Espera o CI, resolve o bloqueio de merge e faz squash-merge da PR na main no XGIT (xg). Use quando o usuário disser continuar, mergear, land, ou depois de ship-pr.
---

# Land PR (squash na main)

Fecha o ciclo `start-task` → `ship-pr`. A `main` exige squash; não use bypass de proteção sem o usuário pedir.

**Forge = XGIT** (`xg pr merge`). Preferir `xg` sobre `gh`. Se o `release-please` não abrir PRs de release no xgit, o bloqueio típico é GraphQL 69.4 (skill `xgit-github-graphql`).

## Uso

```bash
.cursor/skills/land-pr/scripts/land-pr.sh [número]
```

Sem número, detecta o PR da branch atual (`xg pr view` / equivalente).

## O que o script faz

1. Estado compacto: mergeable + URL — sem payloads enormes de checks.
2. Aguarda CI / checks da PR.
3. Squash-merge e apaga a branch remota quando suportado.
4. `git checkout main && git pull --ff-only` e apaga a branch local (`-D`).

## Depois do merge (painel / servidor)

Se a PR alterou `server/` ou `server/web/`, rode a skill `deploy-xvpn-server`.
Se a PR for `chore(main): release xvpn-chat|xvpn-client|xvpn-server`, rode `marketplace-publish` / `release-status` — o catálogo **não** atualiza só com merge de feat.
