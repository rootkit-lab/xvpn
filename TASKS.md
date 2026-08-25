# TASKS — XGIT Environments (Settings)

> Branch: `feat/xgit-environments`
> PR: _(abrir com ship-pr)_
> Fase: Settings P1 — Environments

## Objetivo

CRUD de environments por repo + secrets/variáveis por environment (GitHub-like Settings → Environments).

## Contexto

- `ProjectEnvironment` (nome único por repo); `ProjectEnv.EnvironmentID` NULL = secrets de Actions no nível do repositório.
- Claim CI continua entregando só secrets de repo; secrets de env exigem `environment:` no job (quando o runner passar a honrar).

## Checklist

- [x] Model `ProjectEnvironment` + `ProjectEnv.EnvironmentID` + AutoMigrate
- [x] API environments CRUD (maintainer+)
- [x] GET/PUT `/actions/envs?environment=NAME` (repo-level sem query)
- [x] UI Settings → Environments + clarificar Secrets (Repository)
- [x] Testes Go (CRUD + secrets com environment_id)
- [x] docs/api.md + docs/areas/xgit.md
- [x] Sem segredos no Git

## Fora de escopo

- Wait timer / protection rules pesadas
- Codespaces machine types
- Deploy keys, Danger zone, Rulesets
- Runner aplicando `jobs.*.environment` (só documentado)

## Critério de saída

`go test` nos pacotes store/api focados; criar environment na UI, gravar secret scoped, listar repo-level sem misturar.
