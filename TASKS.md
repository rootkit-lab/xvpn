# TASKS — Deploy seletivo + remote build (69.8)

> Branch: `chore/deploy-selective-remote`
> PR: https://xgit.corp.ihuull.com/xcorp/xvpn/pulls/31
> Fase: ROADMAP **69.8**

## Objetivo

O script `deploy-xvpn-server` deixa de enviar sempre ~170 MB: build remoto no VPS (default), deploy seletivo por componente e skip por hash no modo local.

## Checklist

- [x] `deploy.sh`: `--mode remote|local`, `--only auto|server|…`, `--force`, `--base`
- [x] Modo remote: `git pull` em `/opt/xvpn/src/xvpn`, build no VPS, restart seletivo
- [x] Modo local: `scp -C`, skip SHA-256, só componentes alterados
- [x] `ssh-keyscan` antes do clone remoto; runbook documenta deploy key no VPS
- [x] Skill + `docs/runbooks/deploy-xvpn-server.md` + `server/README.md`
- [x] ROADMAP 69.8 `[x]`
- [ ] PR mergeada

## Fora de escopo

- Workflow `workflow_dispatch` de deploy no CI
- Renomear `xvpn-runner` → `xgit-runner`

## Critério de saída

`deploy.sh --mode remote --only server` documentado e testado; modo local validado em produção (paginação 69.7 deployada).
