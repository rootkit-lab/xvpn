# Área — Compute (malha)

Control-plane e nós de workload da VPN. **Não** é o forge (código mora no XGIT).

## Nós

| Host | IP público | Papel | Notas |
|---|---|---|---|
| `control` (`nc-ph-3726`) | `66.29.147.100` | `control` + `runner` | **Dedicated** Namecheap Phoenix (bare metal). Single-node: `xvpn-server`, Nginx, WireGuard `10.66.66.1`, git, Docker, runner |
| cripto-prod | `65.38.120.203` | `external` | Inventário só — sem enroll |

O mesh `data` no inventário (hostname `data`) reflete o cutover single-node — serviços rodam no **mesmo** dedicated, não num segundo host.

### Classificação do host de produção (#118)

| Campo | Valor |
|---|---|
| Tipo | **Dedicated / bare metal** (`systemd-detect-virt=none`) |
| Hostname | `nc-ph-3726` |
| Hardware | Supermicro `SYS-5039MC-H12TRF`, Xeon E-2236 (6c/12t), ~62 GiB RAM, 2× Samsung MZ7LH960 |
| Local | Phoenix, AZ (Namecheap) |
| IP canónico | `66.29.147.100` — DNS A, WG endpoint, Nginx de plataforma |
| IP secundário | `66.29.147.124` em `wan0` — lab/isolamento (ex. guest KVM); **não** é o endpoint da plataforma |
| BitLaunch | Conta no painel pode mostrar `used=0` enquanto o metal está online — inventário API ≠ existência do hardware |

## Cadastro

- **BitLaunch:** Compute → Novo VPS (API + cloud-init) — para **novos** VPS quando a conta estiver activa.
- **Manual:** Compute → Cadastrar host existente → `POST /api/servers/register`. Devolve `enroll_token` + script bootstrap. Chave SSH **nunca** no servidor/API.
- Enroll: chave WireGuard gerada **no host**; só a pública em `POST /api/servers/enroll` (`xvpn.ihuull.com`).

## Invariantes

- Peer mesh em `10.66.66.0/24` (infra). Devices em `users` (`10.66.80.0/24`). Sem `10.10` / `10.136`.
- Mongo/git/Docker: bind **só `wg0`** (ou loopback), nunca `0.0.0.0`/`eth0`/`wan0`.
- Hostnames `*.corp` → `10.66.66.1` no single-node.
- Token BitLaunch só no host (Compute → Configurações), nunca no Git.

## Lab Windows (KVM) — spike (#118 → #1)

O dedicated tem VT-x, RAM e disco folgados. É viável **um** guest Windows via **KVM/libvirt** para E2E do cliente ([#1](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/1)), sem depender do laptop do operador.

```
nc-ph-3726 (Ubuntu bare metal)
├── wan0 .100  ← plataforma (DNS / WG / Nginx)
├── wan0 .124  ← opcional: NAT/1:1 do guest lab
├── wg0 10.66.66.1
└── libvirt
    └── win-lab  → peer WG em users ou rede de lab
```

**Regras (não negociáveis neste spike):**

- Sem VNC/RDP/libvirt na internet pública; sem porta nova no `PLAN.md` §5 sem decisão.
- Preferir rede user/`wg0` ou NAT para `.124`; **não** bridge bridged em `wan0` sem firewall explícito.
- Teto: **1** guest lab; idle-stop; chave privada WG só **dentro** do guest.
- Não confundir com XCODESPACES (Docker): Windows lab = KVM, não container.
- **Consola Windows:** VNC no browser (noVNC, corp + ws-token) serve OOBE/recuperação; em VPN o default **Fast (VPN)** baixa qualidade JPEG. **RDP** (após password Administrator) continua o caminho preferido no dia a dia — menos latência/bandwidth que framebuffer VNC.

Runbook operacional do spike libvirt (diagnósticos read-only, isolamento NAT/VNC loopback, create/destroy lab): [`../runbooks/xec2-kvm-spike.md`](../runbooks/xec2-kvm-spike.md) · driver Go `server/internal/provision/xec2.go` (#120).

## UI / API

- `/admin/servers`, `/admin/compute/settings`
- Escopo produto: `compute`
- Docs API: [`../api.md`](../api.md)

## Relacionado

- Serviços gerenciados (`managed`) instalam software **em cima** de um `MeshServer` — não substituem Compute.
- Código da plataforma: XGIT `xcorp/xvpn` — ver [`xgit.md`](./xgit.md).
