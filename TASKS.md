# TASKS — Fix resolveRev OID + smoke 69.4

> Branch: `fix/resolve-rev-full-sha`
> PR: _(abrir com ship-pr)_
> Fase: **69.4**

## Objetivo

Corrigir `resolveRev` para aceitar SHA completo (Discover/dispatch) e fechar smoke GraphQL + release-please (ROADMAP 69.4).

## Checklist

- [x] resolveRev: hex OID antes de ValidBranchName
- [ ] teste forge
- [ ] ship → land → deploy
- [ ] smoke GraphQL + `xg actions run release-please`
- [ ] ROADMAP 69.4 `[x]`
