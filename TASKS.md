# TASKS — xg pr comment / reply / edit + land-pr

> Branch: `feat/xg-pr-comment-reply-edit`
> PR: _(abrir com ship-pr)_

## Objetivo

Permitir responder e editar conversas de PR via CLI (`xg`), e fazer o `land-pr` exigir descrição + instruir revisão da conversation (UI ou CLI) — fluxo Autopilot/EvilSuite no XGIT.

## Checklist

- [x] `xg pr edit|comment|reply|reviews`
- [x] `land-pr.sh` exige descrição; lista reviews; bloqueia `request_changes`
- [x] Docs `docs/cli/xg.md` + skill land-pr
- [ ] `go build` / install-xg; ship → land → (sem deploy de server se só CLI+skills)

## Critério de saída

`xg pr --help` lista os comandos; `land-pr` aborta sem descrição.
