# TASKS — XGIT Actions job viewer (C2)

> Branch: `feat/xgit-actions-job-viewer`
> PR: https://xgit.corp.ihuull.com/xcorp/xvpn/pulls/24
> Fase: Settings / Actions UX — Phase C2

## Objetivo

Lista de Actions filtrável + job viewer estilo GitHub (steps, logs live, fail-fast) para substituir a parede de runs e a página de job pouco útil.

## Contexto

- Runs/jobs CI já existem (`ci_handler`, páginas `xgit-actions-page` / `ci-job-page`).
- Logs act (`##[group]`, `⭐ Run`) precisam de parser em `server/internal/ci/`.
- Runner hoje sobrescreve o log inteiro; precisa append + `?since=` / SSE compatível com runners antigos.
- Fora deste PR: Danger zone, Deploy keys, Rulesets.

## Checklist

- [x] C2.1 — Lista: filtros (status / workflow / branch / event), "Running now", rows compactas, `?job=`, skeleton
- [x] C2.2 — Parser act → steps + API + UI sidebar/steps/log slice/`?job=` + graph deprioritized + link workflow blob
- [x] C2.3 — Append log no runner + GET log `?since=` e/ou SSE + UI live com fallback poll
- [x] C2.4 — Fail-fast panel (último step falho + ~30 linhas + Open in editor)
- [x] `docs/areas/xgit.md` — gap Actions UX
- [x] `go test` parser + API since/append
- [x] Sem Danger / Deploy keys / Rulesets
- [x] Sem segredos no Git

## Fora de escopo

- Danger zone, Deploy keys, Rulesets
- Editar o plan file
- Wait timer / protection rules de environments
- Reescrever o runner act completo
- Matrix UI rica / re-run failed jobs only / artifacts browser

## Critério de saída

- Lista filtra e separa runs em andamento; deep link `?job=` abre o job certo
- Detalhe mostra steps colapsáveis com fatia de log; annotations saltam para linha
- Runner pode append; UI atualiza log ao vivo (SSE ou poll)
- Job falho mostra painel fail-fast no topo
- PR aberta com título Conventional Commits

## Notas para o agente

- Skills: trabalho → `ship-pr` (`xg pr create`)
- Nunca commit em `main`. Não editar plan file.
