# Deploy do xvpn-server

Produção: dedicated `66.29.147.100` (`nc-ph-3726`, hub `10.66.66.1`). Skill: `.cursor/skills/deploy-xvpn-server/`.

## Pré-requisitos no host (modo `remote`)

| Ferramenta | Versão / nota |
|------------|----------------|
| Go | Conferir `server/go.mod` (hoje 1.25.x) |
| Node.js | 22.x (mesmo do CI) |
| `gcc`, `libc-dev` | cgo em `xvpn-server` e `xvpn-git-shell` |
| Git + SSH | Chave de `root` (ou usuário de deploy) com acesso a `git@xgit.corp.ihuull.com:xcorp/xvpn.git` |
| VPN | Para operar via hostname `xgit.corp` se o clone usar SSH interno |

**Bootstrap toolchain (uma vez no host):** Node 22 (`nodesource`), Go 1.25 em `/usr/local/go`, `gcc` + `libsqlite3-dev`. O script remoto usa `PATH=/usr/local/go/bin:…`.

Chaves **`.ppk` (PuTTY)** não funcionam com `ssh`/`scp` nativos — converta para OpenSSH:

```bash
puttygen chave.ppk -O private-openssh -o ~/.ssh/id_xvpn_deploy
chmod 600 ~/.ssh/id_xvpn_deploy
```

Isso melhora autenticação, **não** reduz o tamanho do binário.

## Bootstrap único (clone no VPS)

Na primeira vez com `--mode remote`, o script cria:

```text
/opt/xvpn/src/xvpn/   ← clone do monorepo (main)
```

Manual equivalente (requer chave SSH de `root` no VPS autorizada em `git@xgit`):

```bash
ssh root@66.29.147.100
mkdir -p /opt/xvpn/src
ssh-keyscan -H xgit.corp.ihuull.com >> ~/.ssh/known_hosts
git clone git@xgit.corp.ihuull.com:xcorp/xvpn.git /opt/xvpn/src/xvpn
```

Se o VPS ainda não tiver chave para o forge, use `--mode local` no laptop (build + `scp`) até configurar o deploy key no host.

Binários instalados continuam em `/opt/xvpn/bin/` (fora do clone).

## Uso recomendado

```bash
# Após merge que mexe em server/ ou server/web/
.cursor/skills/deploy-xvpn-server/scripts/deploy.sh --mode remote --only server
```

### Modos

| Modo | Quando usar |
|------|-------------|
| `remote` (default) | Build no VPS — **sem** upload de ~143 MB |
| `local` | Máquina de dev tem toolchain; upload só binários que mudaram (`scp -C` + skip por hash) |

### `--only auto`

Compara `git diff` vs `origin/main` (ou `--base`) e mapeia paths:

| Paths alterados | Componente |
|-----------------|------------|
| `server/web/`, `server/internal/`, `server/cmd/xvpn-server/`, `apps/xvpn-chat/frontend/` | `server` |
| `server/cmd/xvpn-user-provision/`, `server/internal/provision/` | `provision` |
| `server/cmd/xvpn-git-shell/`, `server/internal/gitssh/` | `git-shell` |
| `server/cmd/xvpn-runner/` | `runner` |

Se nada casar (ex.: deploy manual na `main` limpa), fallback: **`server`**.

## Rollback

Cada swap cria backup timestamped:

```text
/opt/xvpn/bin/xvpn-server.bak-20260825T234500Z
```

Restaurar:

```bash
ssh root@66.29.147.100
cp -a /opt/xvpn/bin/xvpn-server.bak-<TS> /opt/xvpn/bin/xvpn-server
systemctl restart xvpn-server
```

## Action `deploy-xvpn-server` (Fase 71.4)

O job corre no **container act** do `xvpn-runner`:

1. Instala `openssh-client` se `ssh` não existir na imagem (issue #205 / job #1751).
2. Autentica com ProjectEnv secret **`XVPN_DEPLOY_SSH_KEY`** (issue #208 / job #1791).
3. SSH para o hub e corre `deploy.sh --mode remote` no host (sobrevive ao restart do `xvpn-server`).

Dispatch manual (XGIT Actions / `xg actions run`):

```bash
xg actions run deploy-xvpn-server --repo xcorp/xvpn --ref main --input only=server
```

O restart do `xvpn-server` no host **não** mata o job; o `xvpn-runner` faz retry do `POST …/finish` enquanto a API sobe.

### ProjectEnv (obrigatório para a Action)

| Kind | Nome | Notas |
|------|------|--------|
| **secret** | `XVPN_DEPLOY_SSH_KEY` | Chave privada OpenSSH autorizada no host de deploy (`authorized_keys` de root ou user). O runner injecta via `act --secret`. Sem isto o job falha com mensagem clara (não `Permission denied` opaco). |
| **var** (opcional) | `XVPN_DEPLOY_HOST` | Default = `root@66.29.147.100` (**igual** a `deploy.sh`). |

**Porque `root@127.0.0.1` falha a partir do act:** o container act **não** monta `~/.ssh` do host e **não** partilha network namespace (`--network host`) por omissão. `ssh root@127.0.0.1` dentro do act aponta para o **loopback do container**, sem IdentityFile — daí `Permission denied (publickey)` mesmo com a chave do user do runner no `authorized_keys` de root no host. Deploy manual no host (`deploy.sh --mode remote`) continua a usar as chaves locais e funciona.

Ops: colar a chave privada no ProjectEnv do project `xcorp/xvpn` (Settings → Secrets). Não commit keys no repo.

O workflow `codespace-image` usa o **mesmo** secret/var (build DX via SSH no hub).

### Bootstrap one-shot no VPS (Nginx + dir)

```bash
ssh root@66.29.147.100
install -d -m 0755 /var/www/xvpn-maintenance
printf '%s\n' '{"active":false}' > /var/www/xvpn-maintenance/maintenance.json
install -m 0644 /opt/xvpn/src/xvpn/server/deploy/nginx/snippets/xvpn-maintenance.conf \
  /etc/nginx/snippets/xvpn-maintenance.conf
# Actualizar sites (xvpn.conf + corp) a partir do repo e:
nginx -t && systemctl reload nginx
```

### Manutenção (UX)

Antes do `systemctl restart xvpn-server`, o deploy grava  
`/var/www/xvpn-maintenance/maintenance.json` com `active:true`.  
Frontends (`MaintenanceBanner`) fazem poll a `/maintenance.json` (Nginx) e a `/api/status`.  
Após health OK, `active:false`. Se a API não voltar, a flag **fica** activa — limpar à mão:

```bash
printf '%s\n' '{"active":false}' > /var/www/xvpn-maintenance/maintenance.json
```

## Health check pós-deploy

O script verifica (quando `server` foi tocado):

- `systemctl is-active xvpn-server` (e `xvpn-runner` se aplicável)
- `curl http://127.0.0.1:8080/api/status` → 200
- `curl https://xvpn.ihuull.com/api/status` → 200
- Samba só em `10.66.66.1:445` e `127.0.0.1:445`
- Mongo (`27017`) e DNS (`:53`) **não** em `0.0.0.0`

## Troubleshooting

| Sintoma | Causa provável |
|---------|----------------|
| `git pull` falha no VPS | VPN off, chave SSH sem acesso ao XGIT, ou `known_hosts` sem o host — o script roda `ssh-keyscan` antes do clone; root no VPS precisa de chave `git@xgit` (ver abaixo) |
| `go build` cgo falha | Falta `gcc` / `libsqlite3-dev` |
| `npm ci` falha | Node desatualizado — usar 22.x |
| Deploy lento em `--mode local` | Normal no primeiro upload; use `--mode remote` |
| Segundo deploy local instantâneo | Hash igual — esperado; use `--force` para reenviar |
| Action: `Permission denied (publickey)` | Secret `XVPN_DEPLOY_SSH_KEY` ausente/errado, ou host inacessível a partir da rede do act — ver § Action |
| Action: `ERROR: secrets.XVPN_DEPLOY_SSH_KEY is empty` | Ops: definir secret no ProjectEnv; var `XVPN_DEPLOY_HOST` opcional |
| Action: `ssh: command not found` | Imagem act sem cliente — o workflow deve instalar `openssh-client` (#205) |
