# TASKS — Descontinuar landpages + fechar Fase 68

> Branch: `chore/decommission-landpages-close-68`
> PR: https://xgit.corp.ihuull.com/xcorp/xvpn/pulls/36
> Fase: ROADMAP **68.4–68.5** + **67.6**; abre **Fase 70**

## Objetivo

Remover `landpages-ops` / `ldpops.appapisip.com` do plano operacional (sem migração). Documentar single-node como estado final; cancelar VPS legado `.72`. Mongo (67.4) permanece futuro.

## Checklist

- [x] ROADMAP: 68.4/68.5 `[x]`; 67.6 `[x]`; Fase 70 (v0.8) definida
- [x] `AGENTS.md`, `PLAN.md` §5/§6.16, runbooks, `compute.md`, skills
- [ ] PR mergeada
- [ ] Operacional: cancelar VPS `206.189.224.72` no provedor (fora do repo)

## Critério de saída

Docs sem dependência de landpages; Fase 68 fechada no ROADMAP; ciclo v0.8 (Fase 70) com checklist explícito.
