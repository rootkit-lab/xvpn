---
name: xgit-github-graphql
description: >-
  Implementa e valida o shim GraphQL GitHub no XGIT (Fase 69.4 P0) para
  release-please/Octokit. Use quando o usuário falar de GraphQL, GITHUB_GRAPHQL_URL,
  release-please no forge, Octokit no xgit, ou fechar ROADMAP 69.4.
---

# XGIT GraphQL (release-please) — prioridade máxima

Fecha a **Fase 69.4**. REST `/api/v3` e GraphQL `POST /api/graphql` existem no código
(`github_compat.go`, `github_graphql.go`). Falta **smoke** `release-please` no runner
antes de marcar ROADMAP `[x]`.

Docs: `TASKS.md` · `PLAN.md` §13.7 · `docs/api.md` · `docs/runbooks/xgit-runner.md`

## Ordem (código feito; falta smoke)

1. Endpoint + auth — `POST /api/graphql` e `/graphql`
2. `repository` + `defaultBranchRef`
3. `ref` → `Commit.history` + `associatedPullRequests`
4. `pullRequests(baseRefName, states, orderBy)`
5. Releases/tags GraphQL (tags leves)
6. Docs runner ProjectEnv
7. **Próximo:** smoke `release-please.yml` via `act` + ProjectEnv
8. Só então: ROADMAP 69.4 → `[x]`

## Referência

Queries de `googleapis/release-please`: `pullRequestsSince`, `mergedPullRequests`, `releases`.

## Smoke (após deploy)

```bash
curl -sS -X POST "https://xgit.corp.ihuull.com/api/graphql" \
  -H "Authorization: Bearer $XGIT_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"query":"query { repository(owner:\"xcorp\", name:\"xvpn\") { defaultBranchRef { name } } }"}'
```

```text
GITHUB_API_URL=https://xgit.corp.ihuull.com/api/v3
GITHUB_GRAPHQL_URL=https://xgit.corp.ihuull.com/api/graphql
GITHUB_TOKEN=<JWE forge>
```

## Fora de escopo

- Schema GraphQL completo · upload de assets · cancelar `.72` / 68.5
