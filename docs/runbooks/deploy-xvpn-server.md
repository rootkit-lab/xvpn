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

O job corre no **container act**. O binario `ssh` **nao** vem na imagem por omissao — o workflow instala `openssh-client` (apt) antes do deploy remoto (issue #205).


Dispatch manual (XGIT Actions / `xg actions run`):

```bash
xg actions run deploy-xvpn-server --repo xcorp/xvpn --ref main --input only=server
```

O job corre no **container act**. O restart do `xvpn-server` no host **não** mata o job; o `xvpn-runner` faz retry do `POST …/finish` enquanto a API sobe.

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

SSH a partir do container act → hub: no peer single-node, `vars.XVPN_DEPLOY_HOST` vazio usa `root@127.0.0.1` (chave do user do runner em `authorized_keys` de root).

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
