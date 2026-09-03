---
name: vps-security-audit
description: >-
  Executa uma auditoria rápida de segurança e rede no dedicated de produção do XVPN
  (66.29.147.100, nc-ph-3726) — SSH, firewall (ufw), ip_forward, portas escutando e escopo
  Samba/WireGuard. Use quando o usuário pedir para checar a segurança do
  servidor, antes/depois de mudanças de firewall ou rede, ou periodicamente
  (runbook docs/runbooks/ops-security-audit.md, Fase 70.3).
---

# Auditoria de segurança do host de produção (XVPN)

Roda checks read-only contra o servidor de produção para detectar regressões.
Host canónico: **`66.29.147.100`** (`nc-ph-3726`, **dedicated** bare metal, single-node). O legado `206.189.224.72` **não** é produção. Esperado: `systemd-detect-virt=none`.

Cadência e checklist completo: [`docs/runbooks/ops-security-audit.md`](../../../docs/runbooks/ops-security-audit.md).

## Uso

```bash
.cursor/skills/vps-security-audit/scripts/audit.sh [usuario@host]
```

Se `usuario@host` não for informado, usa `root@66.29.147.100`.

## O que o script verifica

1. Configuração efetiva do SSH (`sshd -T`) — `passwordauthentication`, `permitrootlogin`, `kbdinteractiveauthentication`.
2. Status do `ufw` (deve estar ativo, com regras restritas ao registrado em `PLAN.md` §5).
3. `net.ipv4.ip_forward` (deve ser `1`).
4. Todas as portas TCP/UDP escutando (`ss -tulnp`) — comparar com `PLAN.md` §5.
5. Bind do Samba (`bind interfaces only`, `interfaces`) — restrito a `10.66.66.1/24` + loopback.
6. Status WireGuard (`wg show`) — peers e handshake.
7. fail2ban activo.

## Como interpretar o resultado

- [ ] `passwordauthentication` = `no`
- [ ] `permitrootlogin` = `prohibit-password` (ou `no`)
- [ ] `ufw` ativo, com **apenas** as portas públicas esperadas (`22/tcp`, `80/tcp`, `443/tcp`, `51820/udp`)
- [ ] Nenhuma porta Samba (`139`, `445`) ou serviço de ficheiros vinculada a `0.0.0.0` ou aos IPs públicos `66.29.147.100` / `66.29.147.124` — só `10.66.66.1` / `127.0.0.1`
- [ ] `smb.conf`: `interfaces = 10.66.66.1/24 127.0.0.1/8` e `bind interfaces only = yes` (**não** `interfaces = wg0 lo`)
- [ ] `xvpn-server` / dnsmasq / Mongo sem bind público indevido
- [ ] Nenhum serviço inesperado em porta não documentada em `PLAN.md` §5

Se algum item falhar, reporte ao usuário qual invariante de `SECURITY.md` foi violada antes de corrigir.
