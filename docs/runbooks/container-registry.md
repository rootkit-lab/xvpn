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
# data
docker run -d --name xvpn-registry --restart unless-stopped \
  -p 10.66.66.2:5000:5000 \
  -v /opt/xvpn/data/registry:/var/lib/registry registry:2

# control — corp.conf bloco registry.corp
# proxy_pass http://10.66.66.2:5000;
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

## Imagem CI (Fase 71.1)

Runtime bakeado para o `act`: `registry.corp.ihuull.com/xcorp/xvpn:ci-<tag>`. Build/push e `XVPN_ACT_PLATFORMS` no runner: [`xgit-runner.md`](./xgit-runner.md#ci-base-image-fase-711).
