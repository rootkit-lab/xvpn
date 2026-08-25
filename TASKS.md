# TASKS — Runner: XGIT_TOKEN vs act clone + release-please smoke

> Branch: `fix/runner-forge-token-act-clone`
> Fase: **69.4**

## Objetivo

Permitir `release-please` no `act`: não usar JWE como `GITHUB_TOKEN` no clone de actions; workflow usa `XGIT_TOKEN`.

## Checklist

- [x] runner remapeia JWE GITHUB_TOKEN → env + XGIT_TOKEN secret
- [x] release-please.yml usa secrets.XGIT_TOKEN
- [x] deploy.sh inclui xvpn-runner
- [ ] ship → land → deploy → smoke job success
- [ ] ROADMAP 69.4 [x]
