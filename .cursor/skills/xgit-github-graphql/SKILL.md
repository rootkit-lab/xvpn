---
name: xgit-github-graphql
description: >-
  Shim GraphQL GitHub no XGIT (Fase 69.4 feita) para release-please/Octokit.
  Use quando o usuário falar de GraphQL, GITHUB_GRAPHQL_URL, release-please no
  forge, ou Octokit no xgit.
---

# XGIT GraphQL (release-please) — feito

**Fase 69.4 `[x]`** no ROADMAP. REST `/api/v3` e GraphQL `POST /api/graphql`
existem (`github_compat.go`, `github_graphql.go`). Smoke no runner: `xg actions
run release-please` abriu PR `autorelease: pending` (#20).

Docs: `docs/XGIT-WORKFLOW.md` · `PLAN.md` §13.7 · `docs/api.md` ·
`docs/runbooks/xgit-runner.md`

## Entregue

1. Endpoint + auth — `POST /api/graphql` e `/graphql`
2. `repository` + `defaultBranchRef`
3. `ref` → `Commit.history` + `associatedPullRequests`
4. `pullRequests(baseRefName, states, orderBy)`
5. Releases/tags GraphQL (tags leves)
6. Docs runner ProjectEnv
7. Smoke `release-please.yml` via `act` + ProjectEnv

## Diagnóstico (se release-please não abrir PR)

Runner ProjectEnv:

```text
GITHUB_API_URL=https://xgit.corp.ihuull.com/api/v3
GITHUB_GRAPHQL_URL=https://xgit.corp.ihuull.com/api/graphql
GITHUB_TOKEN=<JWE forge>
```

```bash
curl -sS -X POST "https://xgit.corp.ihuull.com/api/graphql" \
  -H "Authorization: Bearer $XGIT_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"query":"query { repository(owner:\"xcorp\", name:\"xvpn\") { defaultBranchRef { name } } }"}'
```

## Fora de escopo

- Schema GraphQL completo · upload de assets
