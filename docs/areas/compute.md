# Área — Compute (malha)

Control-plane e nós de workload da VPN. **Não** é o forge (código mora no XGIT).

## Nós

| Host | IP público | Papel | Notas |
|---|---|---|---|
| `control` | `66.29.147.100` | `control` + `runner` | Single-node: `xvpn-server`, Nginx, WireGuard `10.66.66.1`, git, Docker, runner |
| cripto-prod | `65.38.120.203` | `external` | Inventário só — sem enroll |

O mesh `data` no inventário (hostname `data`) reflete o cutover single-node — serviços rodam no mesmo host, não num segundo VPS.

## Cadastro

- **BitLaunch:** Compute → Novo VPS (API + cloud-init).
- **Manual:** Compute → Cadastrar VPS existente → `POST /api/servers/register`. Devolve `enroll_token` + script bootstrap. Chave SSH **nunca** no servidor/API.
- Enroll: chave WireGuard gerada **no host**; só a pública em `POST /api/servers/enroll` (`xvpn.ihuull.com`).

## Invariantes

- Peer mesh em `10.66.66.0/24` (infra). Devices em `users` (`10.66.80.0/24`). Sem `10.10` / `10.136`.
- Mongo/git/Docker: bind **só `wg0`** (ou loopback), nunca `0.0.0.0`/`eth0`.
- Hostnames `*.corp` → `10.66.66.1` no single-node.
- Token BitLaunch só no VPS (Compute → Configurações).

## UI / API

- `/admin/servers`, `/admin/compute/settings`
- Escopo produto: `compute`
- Docs API: [`../api.md`](../api.md)

## Relacionado

- Serviços gerenciados (`managed`) instalam software **em cima** de um `MeshServer` — não substituem Compute.
- Código da plataforma: XGIT `xcorp/xvpn` — ver [`xgit.md`](./xgit.md).
