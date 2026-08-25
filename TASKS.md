# TASKS — GraphQL GitHub para release-please (prioridade máxima)

> Branch: `feat/xgit-github-graphql`
> PR: _(abrir com ship-pr)_
> Fase: **69.4** (fechar — GraphQL)

## Objetivo

Expor `POST /api/graphql` (e `GITHUB_GRAPHQL_URL`) no XGIT com o **subconjunto** que o `release-please` / Octokit usam para classificar commits e PRs. Sem isso o release-please **não** fecha o ciclo de release no forge.

## Prioridade

**Máxima** — acima de 68.5 (cancelar `.72`), marketplace polish e features novas. REST `/api/v3` já existe; GraphQL é o bloqueio restante da 69.4.

## Ordem de implementação (obrigatória)

1. **Endpoint + auth** — `POST /api/graphql` e alias `/graphql`; Bearer JWE; erros no formato GitHub (`errors[]`).
2. **`repository(owner, name)`** — shell mínimo + `defaultBranchRef`.
3. **`ref.history` + `associatedPullRequests`** — query `pullRequestsSince` (commits na branch alvo + PRs mergeadas ligadas ao SHA).
4. **`pullRequests(baseRefName, states)`** — query `mergedPullRequests` (lista PRs mergeadas com labels/files).
5. **`releases` / `refs/tags` via GraphQL** — o que o release-please usa para “última release”.
6. **Wire runner** — ProjectEnv `GITHUB_GRAPHQL_URL` + doc no runbook; smoke `release-please` no `act`.
7. **Marcar 69.4 `[x]`** no ROADMAP só após smoke verde.

## Checklist

- [x] `POST /api/graphql` (+ `/graphql`) com auth forge
- [x] Query `repository` + `ref` + `Commit.history` + `associatedPullRequests`
- [x] Query `pullRequests` filtrada (MERGED/OPEN/CLOSED)
- [x] Releases/tags no GraphQL (mínimo para “since last release”)
- [x] Testes Go com payloads iguais aos do `googleapis/release-please`
- [x] Runbook + `GITHUB_GRAPHQL_URL` no runner (docs)
- [ ] ROADMAP 69.4 → `[x]`; PLAN §13.7 atualizado (só após smoke)
- [ ] Smoke: workflow `release-please` via `act` no xgit

## Fora de escopo

- GraphQL completo do GitHub (só o que o release-please chama)
- Upload de assets de release (marketplace continua nos workflows de release)
- Cancelar VPS `.72` / landpages (68.5)

## Critério de saída

1. `curl -H "Authorization: Bearer $JWE" -d '{"query":"..."}' https://xgit.corp/.../graphql` devolve history + associated PRs.
2. `release-please` no runner com `GITHUB_API_URL` + `GITHUB_GRAPHQL_URL` abre/atualiza PR `autorelease: pending` no xgit.
3. ROADMAP 69.4 marcado `[x]`.
