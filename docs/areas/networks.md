# Redes overlay

Um `wg0` no hub (`51820/udp`). Várias faixas. Sem segundo listen público.

| Rede | Kind | CIDR | Quem |
|---|---|---|---|
| `infra` | infra | `10.66.66.0/24` | hub `.1` (`66.29.147.100`), malha/runner, VIP `.254` |
| `users` | users | `10.66.80.0/24` | devices no enroll legado (`exit=true`) |
| custom / **cliente** | custom | fatias `/26` (ou `/24`–`/28`) de `10.66.80.0/20` | **um CIDR por `Client`** (tenancy #48/#50); times/labs no xadmin |

UI: `xadmin.corp` → **Redes** (`/admin/networks`). Produto `core`. Compute cadastra **hosts**; o peer mesh entra em `infra`. Clientes comerciais: back office **CLIENTES** (#54).

## Semântica

- Mesma rede: L3 entre membros (devices do **mesmo** cliente falam entre si).
- Entre redes: FORWARD **nega**, salvo `NetworkRule` allow. Membership só dá rota (`AllowedIPs`); não abre portas. **Cross-cliente = drop** (uma `/26` por cliente).
- Seed legado: `users` → `infra` TCP 443/53, UDP 53, TCP 445 (`samba`). **Não** 27017.
- **Rede de cliente** (ao criar `Client`): → `infra` TCP 443/53/8080 (e UDP 53); `infra` → cliente (ops / `super_admin`). **Sem** regra `445` — Samba/XDriver ficam só em `users`/`infra` legadas (decisão #48/#56).
- Device enroll legado → `users`. Device de cliente → rede `/26` do `Client`. Mesh enroll → `infra` + `AllowedIPs` = CIDR infra (sem `0.0.0.0/0`).
- Seed no boot **move** device de usuário que ainda estiver em `10.66.66.x` para `users`. Cliente precisa reconectar/re-enroll. Mudar a rede de um device exige re-emissão de config (`ClientAllowedIPs`).

## Alocação por cliente

- Prefixo padrão **/26** no pool `10.66.81.0`–`10.66.95.192` (~60 clientes). Alocador: `NextClientCIDR` (`server/internal/store/overlay.go`).
- Densidade maior: `NextClientCIDRDense` (`/28`, ~240) — mesmo pool; não misturar com fatias `/26` já alocadas (overlap).
- Ao criar `Client` (`POST /api/admin/clients`): `EnsureClientOverlayNetwork` + `overlay-apply`. Slug da rede `cli-<slug>`.
- Enroll usa `HomeNetworkForUser` (rede do cliente se houver membership com `NetworkID`).
- Após rehome: o cliente deve chamar `POST /api/me/devices/:id/config` (ou re-enroll) — a chave privada nunca sai do device; só `AllowedIPs`/IP mudam.

## Apply

`xvpn-user-provision overlay-apply` grava `/etc/xvpn/overlay.nft` (`nft -f`). NAT de exit só para redes com `exit=true` (`oif != wg0`). Chains entre CIDRs distintos terminam em `drop` — isolamento cross-cliente por construção.

## Single-node

Produção é um host (`66.29.147.100`). O registro mesh `data` no xadmin é legado do cutover — git, registry e runner rodam localmente; não há segundo VPS na malha.
