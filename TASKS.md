# TASKS — Edição da sidebar do PR

> Branch: `feat/pr-sidebar-edit`
> PR: [#7](https://xgit.corp.ihuull.com/xcorp/xvpn/pulls/7)
> Fase: **47.2** (paridade PR GitHub — remanescente)

## Objetivo

Permitir editar reviewers, assignees, labels e milestone na sidebar do pull request (como no GitHub), via PATCH já existente.

## Contexto

Backend `handlePatchMergeRequest` já aceita `labels` / `assignees` / `reviewers` / `milestone_number`. A UI só mostrava valores. `Save(&mr)` no PATCH pode falhar com campos JSON nil — usar `Updates` seletivo.

## Checklist

- [x] Sidebar editável (reviewers, assignees, labels, milestone) quando `can_edit` e PR open
- [x] PATCH usa `Updates` (não `Save` completo) para metadata
- [x] `docs/api.md` — campos PATCH do PR
- [x] Testes Go relevantes passam
- [x] Build do painel OK

## Fora de escopo

- Projects (só link de leitura; vínculo via work-projects)
- Participants (derivado)
- Edição de título/descrição (já existe)

## Critério de saída

1. Em PR aberto com `can_edit`, alterar assignee/label/reviewer/milestone e recarregar → valores persistidos.
2. `xg pr view` / GET MR refletem a metadata.
