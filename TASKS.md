# TASKS — PR UX P1 (diff por arquivo + merge box)

> Branch: `feat/xgit-pr-ux-471-p1`
> PR: _(abrir após ship-pr)_
> Fase: 47.1 P1

## Objetivo

Paridade GitHub residual no PR: stats de diff, Files por arquivo, merge box, timeline na Conversation, Write/Preview no review.

## Contexto

- P0 mergeado (#48): Compare, commit page, Markdown autolinks.
- Backend: `forge.DiffDetailed` + `mergeable` no GET MR.

## Checklist

- [x] `GET …/merge-requests/:iid/diff` → `{diff, files[], additions, deletions}`
- [x] `mergeable` no GET MR (`clean` / `conflict` / `unknown`)
- [x] UI: Files tab por arquivo; stats no header/sidebar
- [x] UI: merge box (checks + conflitos + squash)
- [x] UI: timeline commits + reviews na Conversation
- [x] UI: Write/Preview no comentário de review
- [x] Testes `forge/diff_detail_test.go`; docs `api.md`; ROADMAP 47.1 P1
- [ ] ship-pr → land-pr → deploy

## Fora de escopo

- Comentário inline no diff (XCHAT)
- Force-push events na timeline
- Draft PR, filtros avançados (P2)

## Critério de saída

- Aba Files lista arquivos com `+N −M` por path e patch individual
- Header/sidebar mostram totais; merge box reflete checks e conflitos
- Review com abas Write/Preview

## Notas para o agente

- Skills: `ship-pr` → `land-pr` → `deploy-xvpn-server`
- Nunca commit em `main`.
