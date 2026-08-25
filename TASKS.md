# TASKS — XGIT Webhooks (Settings)

> Branch: `feat/xgit-webhooks`
> PR: _(abrir com ship-pr)_
> Fase: Settings P1 — Webhooks

## Objetivo

CRUD de webhooks por repo + entrega HTTP (HMAC) + UI Settings → Webhooks.

## Checklist

- [x] Model `ProjectWebhook` + `WebhookDelivery` + AutoMigrate
- [x] API `/hooks` (maintainer+)
- [x] Dispatch em push / PR / release
- [x] UI Settings (lista, criar, deliveries)
- [x] Testes Go (CRUD + HMAC; loopback só em teste)
- [x] docs/api.md + docs/areas/xgit.md
- [ ] Sem segredos no Git

## Critério de saída

`go test` nos pacotes webhook/api; criar hook na UI e ver delivery após push/PR.

## Fora de escopo

Environments, Danger zone, Deploy keys, Rulesets.
