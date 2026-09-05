# Container registry (`registry.corp`)

Imagens Docker no estilo GHCR. **Não** é Harbor. Hostname de protocolo — sem app desktop, sem `aud` de marketplace.

## Bind

- Disco: `/opt/xvpn/data/registry` (nó **data**, `10.66.66.2`)
- Container: `registry:2` no data (`-p 10.66.66.2:5000:5000`)
- Nginx no **control**: `listen 10.66.66.1:443` → `proxy_pass http://10.66.66.2:5000`
- DNS: A `registry.corp.ihuull.com` → `10.66.66.1` (dnsmasq). Sem A público.

## Apply (nó data + proxy no control)

Ver [`data-node-cutover.md`](./data-node-cutover.md). Resumo:

```sh
# data / single-node
docker run -d --name xvpn-registry --restart unless-stopped \
  -e REGISTRY_HTTP_RELATIVEURLS=true \
  -p 10.66.66.2:5000:5000 \
  -v /opt/xvpn/data/registry:/var/lib/registry registry:2

# control — corp.conf bloco registry.corp
# proxy_pass http://10.66.66.2:5000;
# + X-Forwarded-Proto $scheme no location /v2/
nginx -t && systemctl reload nginx
```

Auth: `docker login registry.corp.ihuull.com` com usuário + JWE. Scope `repository:<org>/<slug>:pull|push` amarra na ACL do Project (`canSeeProject` / developer+).

## Listagem na UI (`/packages`)

Imagens pushed para `registry.corp` aparecem no XGIT com `kind: container`:

- `GET /api/xgit/packages` — home; merge catálogo Docker + packages Forge (SQLite)
- `GET /api/projects/:org/:slug/packages` — aba Packages do repo

Leitura interna: `GET http://127.0.0.1:5000/v2/_catalog` e `/v2/<org>/<slug>/tags/list` (override `XVPN_REGISTRY_INTERNAL_URL`). Se o registry estiver down, a API devolve só os packages Forge.

Exemplo pull: `docker pull registry.corp.ihuull.com/wiz/xkingchess-io:latest`

O Nginx valida via `auth_request` (`/api/registry/auth`) e **não** repassa `Authorization` ao `registry:2` local — o backend não entende JWE; repassar o header causa `401` no push/pull.

**Location / scheme (#185):** o bloco `/v2/` deve enviar `X-Forwarded-Proto $scheme` (e o `registry:2` com `REGISTRY_HTTP_RELATIVEURLS=true`). Sem isso o `Location` do upload sai em `http://…`; o cliente segue sem credenciais e o push falha com `unauthorized` mesmo com token válido.

## Imagem CI (Fase 71.1)

Runtime bakeado para o `act`: `registry.corp.ihuull.com/xcorp/xvpn:ci-<tag>`. Build/push e `XVPN_ACT_PLATFORMS` no runner: [`xgit-runner.md`](./xgit-runner.md#ci-base-image-fase-711).

## Imagem DX XCODESPACES (issue #79)

Runtime do IDE (`openvscode` + Go/Node/extensões) — **distinto** da imagem CI `ci-*`:

| Tag | Uso |
|-----|-----|
| `registry.corp.ihuull.com/xcorp/xvpn:ci-<tag>` | Runner `act` (Fase 71.1) |
| `registry.corp.ihuull.com/xcorp/xvpn:codespace-<tag>` | XCODESPACES DX |
| `ihuull/codespace:<tag>` | Tag **local** no host (DefaultCodespaceImage) |

```bash
# no host do control/runner (VPN + docker login)
./server/deploy/codespace/build-push.sh 1.98.2
# ou Action: xg actions run codespace-image
```

Allowlist do helper: só `…/xcorp/xvpn:codespace-*` (nunca `ci-*`). Após push: **Recreate** do codespace. Detalhe: [`codespaces.md`](./codespaces.md).

