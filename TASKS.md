# TASKS — Paridade PR GitHub no XGIT

> Branch: `feat/xgit-pr-github-parity`
> Fase: **47.2** (XGIT forge — fluxo de PR)
> Referência: GitHub Pull Requests (conversation, commits, checks, files changed)

## Objetivo

Alinhar o XGIT ao fluxo e terminologia do GitHub: **Pull Request (PR)**, não MR. PRs não devem abrir/fechar sozinhos quando Actions falham; checks consideram só o SHA atual; sidebar com reviewers, assignees, labels, projects, milestone e participants.

## Checklist

### Backend

- [x] Modelo `MergeRequest`: labels, assignees, reviewers, milestone
- [x] JSON enriquecido: participants, projects, `can_close`
- [x] Dedup: 409 se já existe PR aberto source→target
- [x] `mrChecksBlock`: só jobs do SHA atual + último run por workflow
- [x] Push em branch com PR aberto enfileira CI `pull_request`
- [x] Reutilizar PR aberto no editor web (não criar duplicata)
- [x] Terminologia em mensagens/audit: pull request, `#N`
- [ ] PATCH metadata na UI (handler pronto; falta formulário sidebar)

### Frontend

- [x] Página PR: abas Conversation, Commits, Checks, Files changed
- [x] Sidebar: Reviewers, Assignees, Labels, Projects, Milestone, Participants
- [x] Strip de checks + botões Squash and merge / Close pull request
- [x] Links `/pulls/` (legado `/mrs/` ainda resolve)
- [ ] Edição inline da sidebar (labels/assignees/reviewers/milestone)

### CLI `xg`

- [x] `pr list --state open|closed|merged|all`
- [x] `pr view <n>`
- [x] `pr create --body-file` (template markdown)
- [x] `pr close <n>`
- [x] `pr merge <n>` (já existia)

### Docs / QA

- [ ] Atualizar `docs/api.md` (campos PR + terminologia)
- [x] `go test ./server/...` verde
- [x] `npm run build` painel verde
- [ ] Deploy `xvpn-server` após merge
- [ ] Smoke: abrir PR, falhar CI, confirmar PR permanece open; merge bloqueado até checks OK

## PR

- **#5** — `feat/xgit-pr-github-parity` → `main`
- URL: https://xgit.corp.ihuull.com/xcorp/xvpn/pulls/5

## Critério de saída

1. `xg pr view` mostra metadata completa (reviewers, assignees, labels, milestone, participants).
2. Falha de Action **não** fecha PR; só bloqueia merge.
3. UI do PR espelha abas e sidebar do GitHub.
4. Terminologia visível ao usuário é **PR** / **Pull request**, não MR.

## Notas

- Rotas REST permanecem `/merge-requests` (compat); UI e CLI usam `pulls` / `pr`.
- Template de body: `## Summary` + `## Test plan` (mesmo padrão do `ship-pr`).
- **502 no clone do runner (Fase 69.2):** causa raiz confirmada em produção — `xvpn-runner` clonava `main` (shallow) e tentava `checkout` de SHA só na branch do PR → `git-upload-pack` 502 / `unadvertised object`. Fix: `--branch` a partir de `job.Ref`. Observabilidade: `forge.Serve` propaga `stderr` do `git-http-backend` (commit `d845b01`).
