# Área — XCONTAINERS

Instâncias Docker no host de produção com FQDN público `https://<nome>.container.ihuull.com`.
**Não** é Compute/Servers (VPS) nem XCODESPACES (IDE).

## Modelo

| Campo | Nota |
|---|---|
| `name` | slug `[a-z][a-z0-9-]{1,30}[a-z0-9]` → FQDN |
| `image` | allowlist: `ubuntu:24.04`, `ubuntu:22.04`, `nginx:alpine` |
| `host_port` | `127.0.0.1:20000–20063` → container `:80` |
| `network` | `public` (HTTPS internet) ou `vpn` (futuro) |

## Superfícies

| Superfície | Path / host |
|---|---|
| Console | `xadmin.corp` → `/admin/xcontainers` (produto `containers`) |
| API | `/api/xcontainers` (JWE; dono ou viewer+/admin) |
| CLI | repo separado `xa` (`xa container list\|create\|delete`) |
| DNS público | Cloudflare `A *.container` → `66.29.147.100` (DNS only) |
| Nginx | site `xvpn-containers` + snippets `/etc/nginx/xvpn-containers.d/<nome>.conf` via `xc-apply` |

## Invariantes

- Publish só loopback; **sem** porta nova no ufw (só 22/80/443/51820).
- Nginx HTTP/HTTPS dos containers: **sempre** `listen 66.29.147.100:…`, nunca `0.0.0.0` — senão o reload falha e o SNI não actualiza.
- Sem `docker.sock` / `--privileged` / `--network=host` no container.
- Sem K8s / Compose multi-serviço neste MVP (Fase 72).
- Multi-serviço de plataforma = Serviços gerenciados (`svc-*.corp`), não XCONTAINERS.
- Portas extras HTTP: convenção futura `nome-3000.container.ihuull.com` (um rótulo).

## Helper

`xvpn-user-provision xc-apply` (JSON stdin). PID do `xvpn-server` **não** fala com Docker.

## Relacionado

- Compute: [`compute.md`](./compute.md)
- Redes: [`networks.md`](./networks.md)
- Runbook DNS: [`../runbooks/cloudflare-dns.md`](../runbooks/cloudflare-dns.md)
