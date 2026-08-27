# TASKS — Fase 71.2 (imagem CI por repo + concorrência)

> Branch: `feat/ci-per-repo-containers`
> Issue: [#9](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/9)
> PR: _(pendente)_
> Fase: 71.2 — Imagem CI por repositório + workers paralelos

## Objetivo

Cada repositório XGIT com imagem CI própria no `registry.corp`; runner processa N jobs em paralelo.

## Checklist

- [x] `Project.act_platforms` + API PATCH/GET
- [x] Claim CI devolve `act_platforms`; claim atómico para workers
- [x] `xvpn-runner`: job platforms > env global; `XVPN_RUNNER_WORKERS`
- [x] `build-push-repo.sh` genérico + Dockerfile canário `sample-teste`
- [x] UI Settings → Actions
- [x] Testes Go + runbook + ROADMAP 71.2
- [x] Smoke VPS: imagem `xcorp/teste:ci-*` (push via `127.0.0.1:5000`) + `XVPN_RUNNER_WORKERS=2` + jobs paralelos nos logs

## Critério de saída

- Dois repos com `-P` distintos nos logs
- Dois jobs `running` em paralelo no mesmo peer
- PR mergeada + deploy runner
