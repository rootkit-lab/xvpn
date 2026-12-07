# Object store — artefactos de implant (#87)

Slice mínimo content-addressed no `xvpn-server` para harvest (cookies,
creds, wallets, outlook). **Não** é S3 completo (isso é [#69](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/69)).

## Paths

| Método | Path | Auth |
|--------|------|------|
| `POST` | `/api/v1/objects?prefix=es-ck` | JWE viewer+ **ou** ApiKey scope `objects` / `*` |
| `GET` | `/api/v1/objects/{sha256}` | idem |
| `GET` | `/api/v1/objects/{sha256}?meta=1` | idem (JSON metadata) |
| `DELETE` | `/api/v1/objects/{sha256}` | JWE admin+ **ou** ApiKey `objects` / `*` |

Upload: body **raw** (`Content-Type` preservado) ou `multipart/form-data` com campo `file` / `blob`. Prefix também via header `X-Object-Prefix` ou form `prefix`.

Tags opcionais: `hub_id`, `client_id` (query, form ou `X-Hub-Id` / `X-Client-Id`).

Resposta upload:

```json
{
  "sha256": "…",
  "size": 1234,
  "prefix": "es-ck",
  "content_type": "application/json",
  "url": "/api/v1/objects/…",
  "rel_path": "blobs/ab/ab…",
  "hub_id": "lab1",
  "created_at": "…",
  "deduped": false
}
```

Mesmo conteúdo → `200` + `deduped: true` (sem segundo blob em disco).

## Prefixos permitidos

`es-ck` · `es-bc` · `es-wh` · `es-ol`

## Env (prod / lab)

| Variável | Default | Notas |
|----------|---------|-------|
| `XVPN_OBJECTS_DIR` | `/opt/xvpn/data/objects` | Dentro de `ReadWritePaths=/opt/xvpn/data` |
| `XVPN_OBJECTS_PREFIX_QUOTA_BYTES` | `10737418240` (10 GiB) | Soft quota **por prefixo**; excedente → `413` + `code: quota_exceeded` |

Limite por objecto: **64 MiB** (`objectstore.MaxObjectSize`).

Lab local: `XVPN_OBJECTS_DIR=./var/objects` (gitignored).

## Auth para collectors

1. Admin cria ServiceAccount (`POST /api/v1/service-accounts`).
2. Emite ApiKey com scope `objects` (`POST …/keys`).
3. Collector usa `Authorization: Bearer xvpn_…` (ou `X-Api-Key`).

Sem token → **401** (sem fallback silencioso).

## Como o `es-ck-collector` consome

```
DLL / guest ──(JSON profile)──► collector
collector ──POST /api/v1/objects?prefix=es-ck──► xvpn-server
collector ──Mongo: {sha256,size,prefix,guest_fp}── (sem cookie values)
UI restore ──GET /api/v1/objects/{sha}──► bytes
```

Base URL tipica (VPN / corp): `https://xvpn.ihuull.com` ou o host interno do control-plane. Token **só no collector** (XC env), nunca no guest.

## Disco

Layout: `blobs/<2 hex>/<sha256>` + `tmp/` — mesmo padrão do marketplace, **raiz distinta** (`XVPN_OBJECTS_DIR`).

DELETE remove meta + blob (GC explícito; refcount automático fica para follow-up).

## Fora de escopo nesta issue

XDriver browse · MinIO/S3 · integração DLL no lab `es-browser-cookies` (issues filhas).
