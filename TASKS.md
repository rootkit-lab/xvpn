# TASKS — XGIT Deploy keys (Settings E)

> Branch: `feat/xgit-deploy-keys`
> PR: _(abrir com ship-pr)_
> Fase: Settings — Fase E (Deploy keys)

## Objetivo

Chaves de deploy por repositório (distintas de ForgeSSHKey), com ACL só naquele bare e bloqueio de receive-pack se read_only.

## Checklist

- [x] Model `ProjectDeployKey` + AutoMigrate
- [x] API CRUD Settings → Deploy keys (maintainer+)
- [x] authorized_keys inclui deploy keys; git-shell ACL só aquele bare; read_only bloqueia receive-pack
- [x] UI sidebar Access → Deploy keys
- [x] Delete de projeto remove deploy keys
- [x] `docs/areas/xgit.md` gap
- [x] Testes
- [x] Sem segredos no Git

## Fora de escopo

- Rulesets, Actions permissions, Codespaces machine types
- Editar o plan file

## Critério de saída

- Adicionar chave read-only; clone OK, push negado
- Chave read/write permite push só naquele repo
- PR Conventional Commits
