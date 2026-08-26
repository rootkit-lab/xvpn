# TASKS — marketplace proteger xvpn-client

> Branch: `fix/marketplace-protect-xvpn-client`
> PR: _(abrir com ship-pr)_
> Fase: 70 / marketplace

## Objetivo

Impedir que o sync arquive o `xvpn-client` (porta de entrada) e permitir sync parcial quando só uma plataforma de release falha.

## Checklist

- [x] `archiveMissingMarketplaceApps` nunca arquiva `xvpn-client`
- [x] `marketplace-sync-payload.py` omite asset ausente sem pular o app
- [x] Testes Go atualizados
- [ ] Testes Go passam
- [ ] Sem segredos no Git

## Fora de escopo

- Upload de assets no forge
- Markdown / Actions / Releases UI

## Critério de saída

Membro em `marketplace.ihuull.com` sem VPN pode ver/baixar `xvpn-client` após sync com assets disponíveis.
