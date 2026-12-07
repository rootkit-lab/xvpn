# XEC2 KVM / libvirt spike (single-node)

Spike operacional do driver libvirt no dedicated de produção **`nc-ph-3726`** (`66.29.147.100`) — issue [#120](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/120), épico [#119](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/119).

> **Produção viva.** Este runbook privilegia comandos **read-only**. Não reload de serviços, não `virsh destroy`/`undefine` em guests que não sejam lab explícito, zero downtime na plataforma.

Código: `server/internal/provision/xec2.go` (`RenderDomainXML`, `XEC2Driver` + `XEC2Runner` mockável).

## Diagnósticos read-only

Correr **só** leitura no host (SSH como root/ops). Não alteram estado:

```bash
# Confirmar bare metal (esperado: none)
systemd-detect-virt

# Capacidade do nó (vCPU / memória)
virsh nodeinfo
virsh nodecpumap
virsh freecell --human 2>/dev/null || true

# Domínios existentes (não cria nada)
virsh list --all
virsh net-list --all

# Capabilities KVM
virsh capabilities | head -n 40
ls -la /dev/kvm
```

Interpretação rápida:

| Saída | Significado |
|---|---|
| `systemd-detect-virt` → `none` | Host bare metal (OK para KVM nested guests) |
| `/dev/kvm` presente | VT-x utilizável |
| `virsh list --all` vazio / só lab | Sem guest de produto a interferir com a plataforma |

## Modelo de isolamento (single-node)

```
nc-ph-3726 (Ubuntu LTS, bare metal)
├── wan0 66.29.147.100   ← plataforma (DNS / WG / Nginx) — NÃO bridge guests aqui
├── wan0 66.29.147.124   ← lab/isolamento opcional (fora do contrato XEC2 MVP)
├── wg0  10.66.66.1      ← intranet *.corp + peers users
└── libvirt
    ├── network default (NAT)  ← default do driver XEC2
    ├── user networking        ← alternativa sem bridge
    └── bridge virbr0          ← só rede isolada/lab, nunca wan0 bridged sem firewall
```

### Rede

| Modo | Uso | Notas |
|---|---|---|
| `network=default` | Default do spike / MVP | NAT libvirt; guest sem IP público |
| `user` | QEMU user networking | Sem bridge; bom para smoke |
| `bridge` | Lab avançado | Só `virbr0` / rede isolada — **nunca** bridge em `wan0` sem decisão + `PLAN.md` §5 |

### Acesso remoto ao guest

| Canal | Onde escuta | Regra |
|---|---|---|
| **VNC** | `127.0.0.1` (loopback do host) | Nunca `0.0.0.0`. Túnel SSH/VPN ou proxy `*.corp` (noVNC + ws-token). Em VPN preferir preset **Fast (VPN)** (Tight/JPEG). Encoding negociado pelo cliente — não Spice. |
| **RDP** (Windows) | Só via VPN (`wg0` / users) | Sem porta RDP no firewall público (`PLAN.md` §5). **Mais rápido** que VNC para uso diário após password Administrator; VNC fica para OOBE/console. |
| **SSH** (Linux) | Preferir via VPN / NAT | Sem shell na `22` pública do **host** a partir do guest (filtro / path separado). |

O XML gerado por `RenderDomainXML` força:

- `<graphics … listen='127.0.0.1'>` + `<listen type='address' address='127.0.0.1'/>`
- disco `virtio` (`vda`) + NIC `virtio`
- `cpu mode='host-passthrough'`
- machine `q35`, boot `hd`

## Create / destroy (lab only — não produção automática)

Só depois dos diagnósticos read-only e com nome de lab dedicado (ex. `xec2-lab01`). **Não** executar no fluxo de agente sem confirmação humana explícita no host de produção.

Fluxo conceptual (espelha `XEC2Driver`):

1. Disco qcow2 em `/var/lib/libvirt/images/<name>.qcow2`
2. `RenderDomainXML` → ficheiro XML
3. `virsh define <xml>` + `virsh start <name>`
4. Tear-down: `virsh destroy <name>` (se running) + `virsh undefine <name>` (disco fica)

Validação de nome: `^[a-z][a-z0-9-]{1,30}[a-z0-9]$` (`xec2NameRe`) — bloqueia injection em argv do `virsh`.

## Testes locais (sem tocar no host)

```bash
cd server && go test -v ./internal/provision -run TestXEC2
```

## Security groups (nft enforcement)

Após [#125](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/125) (modelo/API) e [#154](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/154) (runtime):

| Peça | Path / comando |
|---|---|
| Render + apply | `server/internal/provision/xec2_sg.go` → `/etc/xvpn/xec2-sg.nft` |
| Privileged apply | `xvpn-user-provision xec2-sg-apply` (JSON stdin) |
| Quando aplica | boot do `xvpn-server`; start/stop/terminate; `POST /api/v1/xec2/instances/:id/security-group`; add rule |

Modelo nft: tabela `inet xvpn-xec2-sg`, hook `forward` priority 5, **só** tráfego `ip saddr/daddr 10.66.96.0/24` (pool XEC2). Ingress default-deny por guest; egress allow-all se o SG não tiver regras egress. **Nunca** regras em `eth0`/`wan0`.

Diagnóstico read-only:

```bash
nft list table inet xvpn-xec2-sg
ls -la /etc/xvpn/xec2-sg.nft
```

Rollback de emergência (só lab / com confirmação):

```bash
nft delete table inet xvpn-xec2-sg
```



## Egress NAT (internet dos guests)

Rede libvirt `xec2` usa `forward mode='route'` (IP no overlay para RDP/SSH via `wg0`). Sem MASQUERADE, guests ficam sem internet (Windows: "No Internet" / `ERR_TIMED_OUT`).

| Peça | Path / comando |
|---|---|
| nft | `/etc/xvpn/xec2-egress.nft` → table `ip xvpn-xec2-nat` |
| Apply | `xvpn-user-provision xec2-egress-apply` (boot do `xvpn-server`) |
| Regra | `ip saddr 10.66.96.0/24 oifname "wan0" masquerade` |
| **Não** | DNAT / port-forward / ufw ALLOW de portas guest na WAN |

Diagnóstico:

```bash
nft list table ip xvpn-xec2-nat
# No guest (Windows CMD / PowerShell):
ping 1.1.1.1
conntrack -L | grep 10.66.96 | head
```


## Relacionado

- Área compute: [`../areas/compute.md`](../areas/compute.md)
- Épico XEC2: [#119](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/119)
- Spike: [#120](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/120)
- Discussion: [#1](https://xgit.corp.ihuull.com/xcorp/xvpn/discussions/1)
