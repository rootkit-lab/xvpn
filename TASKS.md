# TASKS — Actions: paginação da lista de runs (69.7)

> Branch: `feat/xgit-actions-pagination`
> PR: _(abrir com ship-pr)_
> Fase: ROADMAP **69.7** · PLAN §6.15 Actions

## Objetivo

A aba `/:org/:slug/actions` deixa de truncar em 80 runs. API e UI usam o contrato paginado da Fase 19.1 (`page` / `per_page` / `total`).

## Problema (produção `xcorp/xvpn`)

- `handleListCiJobs` faz `Limit(80)` sem `total` nem offset.
- `listCiJobs` no painel não passa `page`.
- Com ~150+ runs no repo, runs antigos somem da lista; filtros ajudam mas não substituem paginação.

## Checklist

- [x] API: `GET …/jobs` com `page`/`per_page` (default 25, máx. 100) + `total`; filtros atuais intactos
- [x] UI: `PaginationBar` em `xgit-actions-page.tsx`; `?page=` na URL; secção *Running now* no topo (fora da página ou sempre visível)
- [x] `api.listCiJobs` + tipos TypeScript
- [x] Testes Go (`pagination` + filtros + MR)
- [x] `docs/areas/xgit.md` gap atualizado
- [x] ROADMAP 69.7 `[x]`

## Fora de escopo

- Paginação no detalhe do job / logs
- Cursor-based (`after=`) estilo GraphQL GitHub
