# TASKS — Release checkout tag no forge (sem github.com)

> Branch: `fix/release-checkout-forge-tag`
> PR: _(ship-pr)_
> Fase: marketplace / XGIT releases

## Objetivo

Job `#233` falhou: `checkout@v4` com `ref`+`token` configura auth só para `github.com` e tenta fetch lá. No XGIT o runner já clonou o forge — usar checkout plain + `git fetch` da tag no `origin` local.

## Checklist

- [x] release-client / release-chat: checkout plain + step “Checkout release tag”
- [ ] Land + redispatch `release-client --input tag=xvpn-client-v0.1.7`
