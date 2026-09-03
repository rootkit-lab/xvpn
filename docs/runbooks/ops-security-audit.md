# Operação contínua — auditoria e waitlist (Fase 70.3)

Produção = **só** o dedicated `66.29.147.100` (`nc-ph-3726`, Namecheap Phoenix). O DigitalOcean `206.189.224.72` está **descontinuado** (Fase 68); não use esse IP em skills, deploy ou SSH.

## Auditoria de segurança periódica

Skill: [`.cursor/skills/vps-security-audit/`](../../.cursor/skills/vps-security-audit/SKILL.md)

```bash
# default = root@66.29.147.100 (VPN SSH recomendada)
.cursor/skills/vps-security-audit/scripts/audit.sh

# host explícito
.cursor/skills/vps-security-audit/scripts/audit.sh root@66.29.147.100
```

### Cadência

| Quando | Acção |
|--------|--------|
| Mensal (mínimo) | Correr `audit.sh` e colar resumo na issue/ops ou chat Sistema |
| Após mudança de firewall / Samba / Nginx / bind | Correr na mesma sessão |
| Após deploy que toque rede (`deploy-xvpn-server` só binário **não** exige; ufw/sshd **sim**) | Correr |

### Checklist (confirmar na saída)

- [ ] `passwordauthentication` = `no`
- [ ] `permitrootlogin` = `prohibit-password` (ou `no`)
- [ ] `ufw` ativo; público só `22/tcp`, `80/tcp`, `443/tcp`, `51820/udp`
- [ ] Samba `445` / XDriver só em `10.66.66.1` ou `127.0.0.1` — nunca `0.0.0.0` nem IP público
- [ ] `smb.conf`: `interfaces = 10.66.66.1/24 127.0.0.1/8` + `bind interfaces only = yes`
- [ ] `xvpn-server` em `127.0.0.1:8080` e `10.66.66.1:8080` (não `0.0.0.0`)
- [ ] `dnsmasq` `:53` só em `10.66.66.1` (não público)
- [ ] UFW: `53/udp` + `53/tcp` **só** `in on wg0` (nunca `Anywhere`); peers devem conseguir `dig @10.66.66.1 corp.ihuull.com`
- [ ] Mongo `:27017` só loopback se existir (nunca público)
- [ ] `ip_forward=1`; fail2ban activo
- [ ] Nenhuma porta não listada em [`PLAN.md` §5](../../PLAN.md)

Invariantes: [`AGENTS.md`](../../AGENTS.md) · [`SECURITY.md`](../../SECURITY.md).

### Achados — auditoria 2026-08-27 (`.100`)

Corrido via skill após alinhar default ao `.100`. Resumo:

| Check | Resultado |
|-------|-----------|
| `ufw` activo; público `22/80/443/51820` | OK |
| `smbd` `10.66.66.1:445` + `127.0.0.1:445`; `bind interfaces only` | OK |
| `xvpn-server` `127.0.0.1` + `10.66.66.1:8080` | OK |
| dnsmasq `:53` em `10.66.66.1` / loopback | OK |
| UFW `53/udp`+`53/tcp` só `in on wg0` | **corrigido 2026-09-01** (#95) — faltava; peers tinham `dig @10.66.66.1` em timeout |
| `ip_forward=1`; fail2ban | OK |
| `passwordauthentication` / `permitrootlogin` | **corrigido 2026-08-27:** `PasswordAuthentication no`; `PermitRootLogin prohibit-password` (`sshd -T` = `without-password`); drop-in `50-cloud-init.conf` deixou de forçar `yes` |
| `nmbd` UDP `137`/`138` em `0.0.0.0` | NetBIOS broadcast (legado Samba) — avaliar disable se não usado |
| `rpcbind` / `rpc.statd` em `0.0.0.0:111` | residual NFS single-node — avaliar fechar se NFS já não serve peers |

Não corrigir NFS/NetBIOS sem decisão explícita. SSH endurecido em 2026-08-27 (backup `sshd_config.bak-*` / `50-cloud-init.conf.bak-*` em `/etc/ssh/`).

## Cancelar VPS legado `206.189.224.72`

Stack já cortado no cutover (2026-08-23). Verificar se o droplet ainda existe / está a facturar no DigitalOcean.

### Verificação rápida (da workstation)

```bash
ping -c 1 -W 2 206.189.224.72   # deve falhar se destruído/powered-off
timeout 5 bash -c 'echo >/dev/tcp/206.189.224.72/22' || echo 'SSH .72 inacessível'
```

Estado verificado **2026-08-27**: ICMP e TCP/22 no `.72` **sem resposta** (host offline ou destruído). Produção `.100` responde.

### No painel DigitalOcean (acção humana)

1. Droplets → filtrar IP `206.189.224.72` (ou hostname antigo do control).
2. Confirmar que **não** é `66.29.147.100` (dedicated Namecheap `nc-ph-3726` — outro provedor).
3. Se o droplet ainda existir: **Destroy** (ou Power off + Destroy) e confirmar que a facturação parou.
4. Remover volumes/snapshots órfãos associados a esse droplet.
5. Se já não existir: marcar este item como feito — só documentar.

Não há API DO neste monorepo; cancelamento é manual no console do provedor.

Inventário Compute no painel (`xadmin` → Servers): se ainda listar o host `.72` como `control`, arquivar/remover o `MeshServer` legado e alinhar papéis ao single-node dedicated (ver [#118](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/118)).

## Waitlist e usuários (painel)

Fluxo operacional em uso:

| Passo | Onde |
|-------|------|
| Visitante pede acesso | Landing pública → `POST /api/waitlist` (rate limit por IP) |
| Admin revê fila | xadmin → **Waitlist** (`/admin/waitlist` — `waitlist-page.tsx`) |
| Provisionar | Convidar / criar user a partir da entrada (role + produtos) |
| Gestão contínua | **Users** no xadmin (`core`) |

API: [`docs/api.md`](../api.md) § Waitlist. Escrita waitlist/config exige produto `core` (ou super_admin).

Smoke sugerido após deploy grande:

1. Entrada de teste na waitlist (landing).
2. No painel: listar → provisionar → confirmar login JWE.
3. Remover/arquivar a entrada de teste.

## Relação com outros runbooks

| Doc | Papel |
|-----|--------|
| [`single-node-migration.md`](./single-node-migration.md) | Cutover 68 (histórico) |
| [`deploy-xvpn-server.md`](./deploy-xvpn-server.md) | Troca de binários |
| [`../areas/compute.md`](../areas/compute.md) | Malha / VPS |
| Skill `vps-security-audit` | Execução dos checks |
