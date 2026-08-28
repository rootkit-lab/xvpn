# Área — XCONTAINERS

Instâncias Docker no host de produção com FQDN público `https://<nome>.container.ihuull.com`.
**Não** é Compute/Servers (VPS) nem XCODESPACES (IDE).

## Modelo

| Campo | Nota |
|---|---|
| `name` | slug `[a-z][a-z0-9-]{1,30}[a-z0-9]` → FQDN |
| `image` | allowlist: `ubuntu:24.04`, `ubuntu:22.04`, `nginx:alpine` |
| `host_port` | `127.0.0.1:20000–20095` → container `:80` |
| `extra_ports` | até 2; allowlist 3000/3001/5000/8000/8080/8443 → `nome-PORT.container` |
| `ttyd_port` | `127.0.0.1:20100–20163` → console `xc-nome.corp` (VPN) |
| `network` | `public` (HTTPS internet) ou `vpn` (futuro) |

## Quotas

| Teto | Valor |
|---|---|
| Por utilizador (default) | `3` (`MaxXContainersPerUser`) |
| Por utilizador `super_admin` | `50` (`MaxXContainersPerUserSuper`) |
| Global no host | `64` (`MaxXContainersTotal`) |

HTTP primary e extras partilham o pool `20000–20095` (96 slots). ttyd tem 64 slots (`20100–20163`). Create devolve `409` com `used`/`limit` quando o teto é atingido.

## Superfícies

| Superfície | Path / host |
|---|---|
| Console painel | `xadmin.corp` → `/admin/xcontainers` (Instâncias) + `/admin/xcontainers/settings` |
| Console shell | `https://xc-<nome>.corp.ihuull.com` (ttyd; só overlay) |
| API | `/api/xcontainers` (+ `…/ports`, `…/env`, `…/deploy`) |
| Settings API | `GET /api/xcontainers/settings` · `POST …/settings/service-token` |
| CLI | repo separado `xa` |
| DNS público | Cloudflare `A *.container` → `66.29.147.100` (DNS only) |
| Nginx | `xvpn-containers` + `xvpn-containers.d/` + `xvpn-containers-ttyd.d/` |

## Settings vs runtime

| Camada | Onde | Exemplo |
|---|---|---|
| Política do produto | `/admin/xcontainers/settings` · singleton `XContainerSettings` | quotas (display), allowlist imagens/portas, service token LLM |
| Runtime da instância | lista/detalhe · `XContainer` | `Env`, portas extra, deploy forge, start/stop |

Service token Bearer autentica `/api/services/llm/*` para apps em `*.container` (ex. intel-feed). Catálogo/keys LLM ficam em **Core → Models** (não no XC). Alias legado: `POST /api/config/xcodespaces/service-token` → mesmo handler.

## Invariantes

- Publish só loopback; **sem** porta nova no ufw (só 22/80/443/51820).
- Nginx HTTP/HTTPS dos containers: **sempre** `listen 66.29.147.100:…`, nunca `0.0.0.0` — senão o reload falha e o SNI não actualiza.
- ttyd: **sempre** `listen 10.66.66.1:443` + allow overlay; binário `/opt/xvpn/bin/ttyd`.
- Sem HTTP na `:80`: Nginx `error_page 502/503/504` → `/var/www/xcontainers-default/index.html`.
- Deploy forge: `static` (git archive → `nginx:alpine`) ou `image` (`registry.corp…/org/slug:tag`).
  Pull no host: tenta `registry.corp`; se 401, fallback `127.0.0.1:5000` (registry:2 local, publish sem JWE).
- Env: até 32 vars; `docker run -e`. API `PUT /api/xcontainers/:name/env` (opcional `mem_limit`).
- Rede Docker **`xvpn-apps`**: contentores e sidecars no host (ex. Mongo `mongo:7`) partilham DNS embutido do Docker — a bridge default **não** alcança `10.66.66.1` (dnsmasq/wg0) nem hairpin em `172.17.0.1`.
- `--add-host=host.docker.internal:host-gateway` para serviços publicados no host.
- Nginx dos FQDN públicos: headers `Upgrade` / `Connection "upgrade"` (WebSocket / Socket.IO).
- Sem `docker.sock` / `--privileged` / `--network=host` no container.
- Sem K8s / Compose multi-serviço neste MVP (Fase 72).
- Multi-serviço de plataforma = Serviços gerenciados (`svc-*.corp`), não XCONTAINERS.

## Helper

`xvpn-user-provision xc-apply` (JSON stdin). PID do `xvpn-server` **não** fala com Docker.

## Relacionado

- Compute: [`compute.md`](./compute.md)
- Redes: [`networks.md`](./networks.md)
- Runbook DNS: [`../runbooks/cloudflare-dns.md`](../runbooks/cloudflare-dns.md)
