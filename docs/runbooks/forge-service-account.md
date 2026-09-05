# Runbook — Service Account no forge (ApiKey → bot)

Desbloqueia `XGIT_TOKEN=xvpn_…` para Actions/CI e bots (`xg` + git Smart HTTP). Issue [#186](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/186).

## Pré-requisitos

- Sessão JWE admin+ (`xg auth status` OK como humano)
- Decidir `forge_username` (3–32 chars, minúsculas; **não** `xbot`/`root`)
- Repos onde o bot precisa de acesso (ProjectMember)

## Criar SA + key

```bash
# 1) Service account com bot forge
curl -sS -X POST https://xgit.corp.ihuull.com/api/v1/service-accounts \
  -H "Authorization: Bearer $JWE" -H 'Content-Type: application/json' \
  -d '{"name":"ci-xvpn","forge_username":"ci-xvpn"}'
# → {"id":"sa-…","forge_username":"ci-xvpn","forge_user_id":N,…}

# 2) Key (secret só nesta resposta)
curl -sS -X POST https://xgit.corp.ihuull.com/api/v1/service-accounts/sa-…/keys \
  -H "Authorization: Bearer $JWE" -H 'Content-Type: application/json' \
  -d '{"scopes":["forge","git"]}'
# → {"secret":"xvpn_…",…}

# 3) Adicionar o bot como membro do repo (UI xgit ou API de members)
# Developer+ para push; Reporter para só leitura.

# 4) Guardar o secret no ProjectEnv / runner (nunca no Git)
# XGIT_TOKEN=xvpn_…
```

## Smoke

```bash
export XGIT_TOKEN='xvpn_…'
xg auth status          # "api key · sa-…"
xg repo view --repo xcorp/xvpn
git ls-remote "https://ci-xvpn:${XGIT_TOKEN}@xgit.corp.ihuull.com/xcorp/xvpn.git"
```

## Notas

- Sem `forge_username` a key só serve `/api/v1` (plataforma).
- Paths fora do forge (`/api/me/devices`, social, admin) → `403` com ApiKey.
- Login no painel com `RoleBot` continua bloqueado; password do bot é aleatória e descartada.
- Revogar: `DELETE /api/v1/service-accounts/:id/keys/:keyId` ou desactivar a SA.
