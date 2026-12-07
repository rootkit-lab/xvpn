# Intranet — dnsmasq em `wg0:53` e certificado `*.corp`

Aplicar **depois** do runbook Cloudflare (`docs/runbooks/cloudflare-dns.md`) e da tabela `PLAN.md` §5. Produção: `206.189.224.72`. Passos read-only primeiro (`ss -tulnp`, `ufw status`, `ip -br addr`).

## 1. dnsmasq só na wg0

```bash
# no VPS — read-only
ss -tulnp | grep -E ':53|:443'
ip -br addr show wg0
```

Pacote `dnsmasq`. Conf de referência no repo: `server/deploy/dnsmasq/dnsmasq.conf` → `/etc/dnsmasq.d/xvpn-corp.conf`.

No `/etc/dnsmasq.conf` do Ubuntu, garanta que **não** há `listen-address=0.0.0.0` nem bind em `eth0`. O snippet do repo já tem `bind-interfaces` + `listen-address=10.66.66.1` + `except-interface=eth0`.

```bash
dnsmasq --test
systemctl enable --now dnsmasq
ss -tulnp | grep ':53'
# esperado: 10.66.66.1:53  — NUNCA 0.0.0.0:53 nem o IP público
```

Não abra 53 no ufw **público** (`Anywhere` / `wan0`). Peers na VPN precisam de regra **só em `wg0`**, no mesmo padrão de Samba/API:

```bash
ufw allow in on wg0 to any port 53 proto udp comment 'dnsmasq-wg0-only'
ufw allow in on wg0 to any port 53 proto tcp comment 'dnsmasq-tcp-wg0-only'
ufw status | grep '53/'
# esperado: 53/udp on wg0 + 53/tcp on wg0 — nunca 53 em Anywhere
```

Sem isto, `dig @10.66.66.1` a partir do peer dá timeout e o kernel regista `[UFW BLOCK] … DPT=53` em `wg0`. O helper ainda grava `/etc/hosts` (`# xvpn-intranet`), por isso alguns `*.corp` abrem mesmo com DNS bloqueado — mas qualquer resolução que caia no dnsmasq do túnel falha.

## 2. Certificado DNS-01

```bash
# Token Cloudflare com permissão de zona DNS (só no VPS, chmod 600).
# Nunca commitar.
certbot certonly --dns-cloudflare \
  --dns-cloudflare-credentials /root/.secrets/cloudflare.ini \
  -d 'corp.ihuull.com' -d '*.corp.ihuull.com'
```

O wildcard precisa do DNS-01. HTTP-01 não funciona sem A público (e A público para `corp` é proibido).

## 3. Nginx `*.corp`

Cópia: `server/deploy/nginx/corp.conf` → `/etc/nginx/sites-available/xvpn-corp.conf`, `ln -s` em `sites-enabled`.

```bash
nginx -t && systemctl reload nginx
ss -tulnp | grep nginx
# 10.66.66.1:443 além do 0.0.0.0:443 público (xvpn / landing)
```

## 4. Validação

Fora da VPN: `dig +short xchat.corp.ihuull.com @1.1.1.1` → vazio/NXDOMAIN.

Dentro do túnel: `dig +short xchat.corp.ihuull.com @10.66.66.1` → `10.66.66.1`.

`curl -kI https://xchat.corp.ihuull.com` a partir de um peer deve responder; a partir da internet (sem VPN) o TCP em `10.66.66.1` não é roteável.

## 5. DNS no peer

O enrollment devolve `dns: ["10.66.66.1"]` e `intranet_hosts`. O helper:

- `resolvectl dns xvpn0 10.66.66.1` + `domain ~corp.ihuull.com ~.` + `dnsovertls no`
- grava o bloco `# xvpn-intranet` em `/etc/hosts` (Chrome DoH)

## 6. Painel `/admin/dns`

Fonte da verdade da zona. Depois do deploy do `xvpn-server` + `xvpn-user-provision` com o subcomando `dns-apply`:

1. Abra `https://xadmin.corp.ihuull.com/admin/dns`
2. Confira bind `10.66.66.1:53` e a consulta de `corp.ihuull.com`
3. Ajuste forwarders se precisar (só IPv4 públicos)
4. Crie A extras (`app.corp.ihuull.com` → `10.66.66.x`)
5. **Aplicar no dnsmasq** — grava `/etc/dnsmasq.d/xvpn-corp.conf` e `/etc/xvpn/dnsmasq-records.hosts` (nunca `.hosts` dentro de `/etc/dnsmasq.d/` — o start do Ubuntu lê tudo como config). O A do demo (`demo-*.corp`) fica em `/etc/xvpn/demo.hosts` (`addn-hosts=`), não em `host-record=` — SIGHUP relê hosts, não os `.conf`.

Sem apply, o snippet estático deste runbook continua valendo. Depois do primeiro apply, o painel passa a ser a fonte.

Não abra 53 no ufw público; mantenha só `in on wg0` (secção 1).
