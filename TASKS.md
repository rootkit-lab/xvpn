# TASKS — Fase 71.1 (imagem CI registry.corp)

> Branch: `feat/ci-runner-image`
> Issue: [#8](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/8)
> PR: _(pendente)_
> Fase: 71.1 — Imagem CI + act

## Objetivo

Primeira imagem em `registry.corp` para o `act` parar de baixar/reinstalar toolchain a cada job.

## Contexto

- Fase 60 entregou `registry:2` em `registry.corp.ihuull.com`
- Hoje cada job CI roda `apt-get`, `setup-go`, `setup-node`, instala `task`/`wails3` (~2 min)
- Imagem `xcorp/xvpn:ci-<tag>` bakeia o runtime; runner mapeia via `XVPN_ACT_PLATFORMS`

## Checklist

- [x] `server/deploy/ci/Dockerfile` (Go + Node 22 + deps GTK + python3-yaml + task/wails3)
- [x] `server/deploy/ci/build-push.sh`
- [x] `xvpn-runner`: ler `XVPN_ACT_PLATFORMS`, passar `-P` ao act + testes
- [x] `.github/workflows/ci.yml`: remover steps redundantes
- [x] Runbooks + PLAN + ROADMAP 71.1
- [x] Build + push: `registry.corp.ihuull.com/xcorp/xvpn:ci-2026-08-27` (VPN + docker login)
- [x] `/etc/xvpn/xvpn-runner.env` no VPS: `XVPN_ACT_PLATFORMS=ubuntu-latest=…`
- [x] Deploy `xvpn-runner` + smoke (log com `-P ubuntu-latest=registry.corp…`)

## Fora de escopo (71.1)

- DinD / `docker build` dentro do container act
- Checks por job (71.0)
- Reutilizar `ihuull/codespace`

## Critério de saída

- `docker pull` da tag na VPN
- Runner usa imagem corp; CI monorepo não reinstala toolchain a cada job
- Job `server` ou `client-linux` visivelmente mais rápido

## Ordem de deploy (importante)

1. Build/push imagem + `XVPN_ACT_PLATFORMS` no runner
2. Merge PR (código + ci.yml enxuto)
3. Deploy `xvpn-runner` + smoke em branch de teste

## Notas para o agente

- Auth pull da base: `docker login registry.corp` **persistente no host** (não por job)
- Scope registry: `repository:xcorp/xvpn` (mesmo project do monorepo)
