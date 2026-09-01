# Samba + XDriver — diagnóstico e hub Compartilhado

## Hub no XDriver (web)

Na raiz **Compartilhado** (`root=shared`, `path` vazio) a API devolve um **hub virtual**:

| Entrada | Comportamento |
|---------|----------------|
| **Global** | Pasta virtual → ficheiros em `/srv/xvpn/shared` (`path=Global/...`) |
| **Meu Drive** | Atalho (`target_root=home`) se Samba/SFTP ligado |
| **&lt;projeto&gt;** | Atalho (`target_root=project:org/slug`) se `files_enabled` |

Samba UNC continua com shares irmãos (`shared`, `home-*`) — o hub é só XDriver.

Não criar pasta física chamada `Global` na raiz de `/srv/xvpn/shared` (nome reservado).

## Três caminhos distintos

| Caminho | Protocolo | Path no disco |
|---------|-----------|---------------|
| Samba `[shared]` | SMB :445 | `/srv/xvpn/shared` |
| Samba `[home-<user>]` | SMB :445 | `/home/<user>/files` |
| XDriver hub → Global | HTTPS `xdriver.corp` | `/srv/xvpn/shared` |
| XDriver project | HTTPS | `/opt/xvpn/data/projects/<org>/<slug>` |

Object store `es-ck` (`/opt/xvpn/data/objects`) **não** aparece no hub.

## Checklist VPS

```bash
server/deploy/scripts/diagnose-samba.sh
```

Se o script ainda não estiver no VPS, no hub:

1. `systemctl is-active smbd`
2. `ss -tlnp | grep ':445'` — só `10.66.66.1` / `127.0.0.1`
3. `testparm -s` — sem `found in service section`
4. `ls -la /srv/xvpn/shared` + user `xvpn-shared`
5. `dig +short xdriver.corp.ihuull.com @10.66.66.1` → `10.66.66.1`

## Referências

- Config: `server/deploy/samba/smb.conf`
- API hub: `server/internal/api/driver_handler.go` (`handleDriverSharedHub`)
- Issue: [#97](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/97)
