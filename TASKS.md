# TASKS — XGIT Danger zone (Settings D)

> Branch: `feat/xgit-danger-zone`
> PR: https://xgit.corp.ihuull.com/xcorp/xvpn/pulls/25
> Fase: Settings — Fase D (Danger zone)

## Objetivo

Archive, delete (com confirmação de slug) e transfer de repositório no XGIT, com UI Danger zone em Settings → General (só owner/admin forge).

## Contexto

- `Project.ArchivedAt` já existe; listas filtram `archived_at IS NULL`.
- Bare em `/opt/xvpn/data/git/<org>/<slug>.git`; path canónico `<org>/<slug>`.
- Sem rename de slug neste PR.

## Checklist

- [x] PATCH archive/unarchive (`archived` bool → `ArchivedAt`)
- [x] `DELETE /api/projects/:org/:slug` com `{confirm: slug}`; bare + members/envs/hooks em transação; audit
- [x] `POST …/transfer` `{org}` — organization_id + move bare; maintainer+ origem e destino
- [x] UI Settings → General: card vermelho Danger (archive / transfer / delete)
- [x] `docs/areas/xgit.md` — gap Danger zone
- [x] Testes Go (archive, delete, transfer)
- [x] Sem rename de slug; sem Deploy keys / Rulesets / Actions permissions
- [x] Sem segredos no Git

## Fora de escopo

- Rename de slug
- Deploy keys, Rulesets, Actions fork PRs, Codespaces machine types
- Editar o plan file

## Critério de saída

- Admin forge arquiva/desarquiva; listagens ocultam arquivados
- Delete exige slug e remove bare + metadados; audit `project.delete`
- Transfer muda org e path bare; conflito de slug → 409
- PR aberta com título Conventional Commits

## Notas para o agente

- Skills: `ship-pr` → merge admin → `start-task` Fase E
- Nunca commit em `main`. Não editar plan file.
