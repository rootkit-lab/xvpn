# Restore de backup off-site / full-env (#19 + Fase 44)

O `server/deploy/backup.sh` copia no **mesmo disco**. Off-site e full-env usam restic (+ rclone para Drive/WebDAV) e kinds locais (`xdriver`, `shared`, `host`), configurados em `xadmin.corp` → **Configurações → Backups** — **só `super_admin`**. Credenciais nunca entram no Git.

## O que o job inclui

Opt-in na UI: Mongo (`mongodump`), marketplace, forge git, mídia social, **host** (`/etc/nginx`, `/etc/samba`, `/etc/dnsmasq.d`, units/deploy em `/opt/xvpn/deploy`). **Nunca** a chave privada WireGuard do hub (`/etc/wireguard` fora da allowlist).

| Kind | Destino | Mongo |
|------|---------|-------|
| `sftp`/`b2`/`s3`/`webdav`/`drive` | restic/rclone | conforme setting |
| `xdriver` | staging sob `XVPN_BACKUP_DIR/xdriver/` | **nunca** |
| `shared` | `/srv/xvpn/shared/backups/<nome>/` (guest Samba) | só se `copy_shared_mongo` |
| `host` | staging `…/host/<nome>/` | conforme setting; `include_host` forçado |

### Risco aceite — mongodump no `[shared]`

Com `copy_shared_mongo`, peers VPN guest leem hashes/secrets do dump. Mitigações: pasta óbvia `backups/`, retenção curta, UI só super_admin, VPN como barreira. Preferir off-site cifrado (restic password).

## Triggers

- **VPN**: handshake ≤5 min do `trigger_username` (default `rootkit`), borda off→on + debounce.
- **Cron**: diário na hora UTC configurável (fallback se offline).
- Falha de auto/cron → mensagem do **xbot** no grupo **Sistema**.

## Drive OAuth (VPS)

1. No VPS, configurar rclone remote `drive` (token JSON).
2. Gravar o token no destino kind=`drive` (campo secret / rclone_conf) **ou** env `XVPN_RCLONE_DRIVE_TOKEN`.
3. UI mostra `drive_oauth_ok` em `/api/backups/status`.

## Restore restic (SFTP / B2 / S3 / rclone)

```bash
export RESTIC_REPOSITORY='sftp:user@host:/path'
export RESTIC_PASSWORD='…'   # nunca commitar
restic snapshots
restic restore latest --target /tmp/xvpn-restore
```

UI: **Restore** / dry-run em jobs ok (`POST /api/backups/jobs/:id/restore` com `confirm` ou `dry_run`). Alvo real só sob `XVPN_BACKUP_DIR`. Destinos locais (`shared`/`host`/`xdriver`): dry-run na API; restore físico via rsync inverso (CLI).

Mongo: `mongorestore --uri="$XVPN_MONGO_URI" …`. Forge: copiar `*.git` para `/opt/xvpn/data/git/`. Host: rever perms em `/etc/nginx` etc. antes de sobrescrever produção.

## Dry-run

**Dry-run** na UI chama `restic backup --dry-run` (ou lista alvo local). Não grava snapshot.

## Mongo gerenciado por instância (#32)

Independente do full-env (#19). Path: `/opt/xvpn/backups/cli-<client>/svc-<slug>/<YYYYMMDD-HHMMSS>/` (fora de `/opt/xvpn/data/backups` e do `[shared]` guest).

- API: `POST /api/services/:slug/mongo/backup`, `GET …/mongo/backups`, `POST …/mongo/restore` (`dry_run` ou `confirm` + `id`)
- Portal: mesmos paths sob `/api/me/services/:slug/mongo/…` (só dono `ClientID`)
- Auth xadmin: produto `managed` / project developer+
- UI: Overview do serviço + card XPORTAL

O job CP (#19) **não** inclui estes dumps por omissão.

