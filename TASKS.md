# TASKS — WebKit CPU xvpn-client

> Branch: `fix/xvpn-client-webkit-cpu`
> PR: https://xgit.corp.ihuull.com/xcorp/xvpn/pulls/59
> Fase: chore (client desktop)

## Objetivo

Reduzir consumo de CPU do processo WebKitGTK no xvpn-client (Linux), que ficava em ~90% com a janela aberta ou na bandeja.

## Contexto

WebKitGTK no Linux não dispara `document.visibilitychange` ao esconder a janela na bandeja. Animações CSS/SVG infinitas + `backdrop-filter` nos complications mantinham o compositor ativo 24/7.

## Checklist

- [x] Anéis SVG só giram em reconexão; sem `feGaussianBlur`
- [x] `power-safe--steady` / cronômetro isolado / polling pausado quando oculto
- [x] Evento Wails `xvpn:ui-visibility` (watcher Go `IsVisible`)
- [x] `watch-complication--flat` sem backdrop-filter na main page
- [x] Validado: ~5% CPU janela aberta, ~2% bandeja (antes ~91%)
- [x] `go test ./...` em `apps/xvpn-client`
- [ ] CI verde no XGIT

## Fora de escopo

- Mudanças no helper WireGuard ou no RootSec
- Otimização do painel web / xvpn-chat

## Critério de saída

- WebKit do xvpn-client &lt;10% com VPN conectada e janela aberta
- WebKit &lt;5% com janela oculta na bandeja por 5+ minutos

## Notas para o agente

- Build local: `cd apps/xvpn-client && task build`
- Binário de dev: `builds/linux/xvpn-client/xvpn-client` (RootSec)
