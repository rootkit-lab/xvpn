# TASKS — PR UX Compare + commits + Markdown

> Branch: `feat/xgit-pr-ux-471`
> PR: https://xgit.corp.ihuull.com/xcorp/xvpn/pulls/48
> Fase: 47.1 P0

## Objetivo

Fechar gaps P0 da Fase 47.1: fluxo Compare → Create PR, página `/commit/:sha` com links clicáveis, descrição Markdown com autolinks.

## Contexto

- Backend parcial: `forge.CompareCommits` / `DiffUnified` em `server/internal/forge/compare.go`.
- Esqueleto Fase 47 já na main; form de PR ainda embutido na lista.
- ROADMAP 47.1 P0; P1/P2 ficam fora.

## Checklist

- [x] APIs `GET …/compare`, `GET …/commits/:sha`, branches recentes; create MR com labels/assignees
- [x] Página `/commit/:sha` + links na aba Commits do PR e em `/commits`
- [x] Página `/compare`; New PR na lista; remover form do rodapé
- [x] Markdown + autolink `#n` e short SHA na Conversation
- [x] Testes Go/unitários; ROADMAP 47.1 P0 `[x]`
- [x] Sem segredos no Git

## Fora de escopo

- Timeline rica / force-push Compare (P1)
- Files changed por arquivo, draft, filtros avançados da lista (P1/P2)
- Autolink inteligente issue-vs-PR (`#n` → issues só)

## Critério de saída

- New pull request abre Compare com preview (commits + diff + mergeable)
- SHA/mensagem abrem `/commit/:sha`
- Descrição renderiza Markdown com `#n` e short SHA clicáveis

## Notas para o agente

- Skills: `start-task` → trabalho → `ship-pr` → `land-pr`
- Nunca commit em `main`.
