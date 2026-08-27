# TASKS — Fase 70.2 + bugs Windows

> Branch: `fix/windows-samba-identity-refresh` (inclui WIP Service da #1)
> Mãe: [#1](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/1)
> Em curso: [#14](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/14) · depois [#13](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/13)

## #14 Samba identity

- [x] Retry `/api/me` após Connect (background)
- [x] Poll ~45s no monitor + refresh após auto-reconnect
- [x] Persistir `samba_enabled`/`sftp_enabled` sem omitempty enganoso
- [x] Testes helper
- [ ] Rebuild NSIS + smoke na VM (`xpbl`)

## #13 opener (pendente)

- [ ] ShellExecute sem cmd
