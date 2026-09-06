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

# GraphQL / release-please (#187)
curl -sS -X POST "$XGIT_URL/api/graphql" \
  -H "Authorization: Bearer $XGIT_TOKEN" -H 'Content-Type: application/json' \
  -d '{"query":"query { repository(owner:\"xcorp\", name:\"xvpn\") { name } }"}'

# Self-update local (mesmo script da CI)
bash .github/scripts/ci-self-update-xg.sh
```

## CI

Workflows `release-client` e `cursor-review` usam a composite [`.github/actions/setup-xg`](../../.github/actions/setup-xg/action.yml) (script [`.github/scripts/ci-self-update-xg.sh`](../../.github/scripts/ci-self-update-xg.sh)):

1. `git ls-remote` → SHA de HEAD de `rootkit-lab/x-cli`
2. Cache hit em `$XCLI_CACHE_DIR` / `$XDG_CACHE_HOME/x-cli/bin/xg-<sha12>` → só instala
3. Senão: reutiliza `src/` (fetch/reset) ou shallow clone, build, grava bin no cache
4. Sem `XGIT_TOKEN`, mantém o `xg` assado na imagem `ci-*`
5. Com `XGIT_TOKEN`, regista um **git credential helper** para `https://xgit.corp.ihuull.com/` (`XCLI_GIT_USER` + `XGIT_TOKEN`) para o resto do job — necessário para `git push` (ex. `assign-agent`). O remote do workspace permanece sem secret no URL; o helper só responde a `get`.

> **Nota (#194 E2E):** `rejectSecretPush` faz `git grep` de `-----BEGIN … PRIVATE KEY-----` na tree do tip. Needles sem os hífens PEM faziam match em `server/internal/forge/secrets.go` e **apagavam** o ref depois do `unpack ok` — `xg pr create` via HTTPS falhava com `branch inexistente`. Corrigido em `privateKeyNeedles`.

O remote URL do cache **não** fica com a ApiKey (scrub após fetch). Manter últimos `XCLI_CACHE_KEEP` (default 5) bins.

```yaml
- uses: actions/setup-go@v5
  with:
    go-version-file: server/go.mod
- uses: ./.github/actions/setup-xg
  with:
    token: ${{ secrets.XGIT_TOKEN }}
```

Em runners com disco efémero, pode-se ainda empacotar `~/.cache/x-cli` com `actions/cache` (chave `x-cli-${{ runner.os }}`) — opcional; o script já beneficia de runners persistentes.

## Rotação de ApiKey

UI: xadmin → IAM → **Service accounts** (`/admin/iam/service-accounts`) — listar, create/rotate (secret uma vez), revoke. Ou via API:

```bash
# Listar (sem secret)
curl -sS "https://xgit.corp.ihuull.com/api/v1/service-accounts/sa-…/keys" \
  -H "Authorization: Bearer $JWE"

# Rodar a key activa (scopes iguais; secret novo só nesta resposta)
curl -sS -X POST "https://xgit.corp.ihuull.com/api/v1/service-accounts/sa-…/keys/ak-…/rotate" \
  -H "Authorization: Bearer $JWE" -H 'Content-Type: application/json' \
  -d '{}'
# → {"id":"ak-…","secret":"xvpn_…","revoked_key_id":"ak-…",…}

# Actualizar ProjectEnv (nunca commit)
# XGIT_TOKEN=<novo secret>
```

Opcional: `"expires_at":"2027-01-01T00:00:00Z"` no body do rotate. Key já revogada → `409`.

## Notas

- Sem `forge_username` a key só serve `/api/v1` (plataforma).
- Paths fora do forge (`/api/me/devices`, social, admin) → `403` com ApiKey.
- Login no painel com `RoleBot` continua bloqueado; password do bot é aleatória e descartada.
- Revogar: `DELETE /api/v1/service-accounts/:id/keys/:keyId` ou desactivar a SA.

## Assign → bot (`assign-agent`)

O hook de assign a um `RoleBot` cria `IssueAgentRun` e pode enfileirar o workflow `assign-agent` (secret `CURSOR_API_KEY` + `XGIT_TOKEN`). Ver `docs/areas/xgit-agents.md` § Assign → execute. Codespace headless (ProjectEnv `ASSIGN_AGENT_PREFER_CODESPACE`) reusa bootstrap do swarm; fallback = runner.
