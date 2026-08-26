# TASKS — Fix checkout token em release-* no XGIT

> Branch: `fix/release-workflows-xgit-token`
> PR: _(abrir com ship-pr)_
> Fase: marketplace / XGIT releases

## Objetivo

Job `#227` (`release-client` dispatch) falhou com `Input required and not supplied: token` no `actions/checkout@v4` porque o act no forge não popula `github.token` quando `GITHUB_TOKEN` é JWE (só `--env`); `XGIT_TOKEN` é o secret disponível.

## Checklist

- [x] `token: ${{ secrets.XGIT_TOKEN }}` em checkouts de `release-client.yml` / `release-chat.yml`
- [x] `GH_TOKEN` no publish usa `XGIT_TOKEN || GITHUB_TOKEN`
- [x] `xg actions run WF --input` aceita flags depois do workflow
- [ ] Land + redispatch `release-client` com tag `xvpn-client-v0.1.7`

## Critério de saída

- Dispatch no XGIT passa do checkout; assets na release do forge; sync marketplace vê o client.
