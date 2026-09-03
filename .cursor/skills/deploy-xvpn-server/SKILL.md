---
name: deploy-xvpn-server
description: Compila o painel+binário xvpn-server (cgo) e troca o binário no dedicated de produção com backup e health check. Use quando o usuário pedir deploy, após mergear uma PR que altera server/ ou server/web, ou disser continuar depois do land-pr do painel. Não abre porta, não mexe em Nginx/Samba/firewall.
---

# Deploy do xvpn-server (produção)

Host real: **dedicated** `root@66.29.147.100` (`nc-ph-3726`). `go-sqlite3` exige **cgo** — nunca `CGO_ENABLED=0` no `xvpn-server`.

## Uso

```bash
.cursor/skills/deploy-xvpn-server/scripts/deploy.sh [opções]
```

| Flag | Default | Descrição |
|------|---------|-----------|
| `--mode remote\|local` | `remote` | **remote** = build no VPS (sem scp de ~143 MB); **local** = build na máquina + upload |
| `--only auto\|server\|provision\|git-shell\|runner\|all` | `auto` | Componentes a trocar; `auto` usa `git diff` vs `--base` |
| `--force` | off | Modo local: ignora hash SHA-256 igual no remoto |
| `--base REF` | `origin/main` | Base do diff em `--only auto` |

### Exemplos típicos

```bash
# Painel / API (caso mais comum após land-pr)
.cursor/skills/deploy-xvpn-server/scripts/deploy.sh --mode remote --only server

# Só o runner CI
.cursor/skills/deploy-xvpn-server/scripts/deploy.sh --mode remote --only runner

# Todos os binários (build no VPS)
.cursor/skills/deploy-xvpn-server/scripts/deploy.sh --mode remote --only all

# Fallback local + upload comprimido (só o que mudou)
.cursor/skills/deploy-xvpn-server/scripts/deploy.sh --mode local --only server

# Detectar componentes pelo diff da branch atual
.cursor/skills/deploy-xvpn-server/scripts/deploy.sh --only auto
```

Variáveis de ambiente opcionais:

| Variável | Default |
|----------|---------|
| `XVPN_DEPLOY_HOST` | `root@66.29.147.100` |
| `XVPN_DEPLOY_SRC` | `/opt/xvpn/src/xvpn` |
| `XVPN_DEPLOY_GIT` | `git@xgit.corp.ihuull.com:xcorp/xvpn.git` |
| `XVPN_DEPLOY_MODE` | `remote` |

Runbook completo: [`docs/runbooks/deploy-xvpn-server.md`](../../../docs/runbooks/deploy-xvpn-server.md).

## Componentes

| `--only` | Binário | Restart |
|----------|---------|---------|
| `server` | `xvpn-server` (+ npm `server/web` + chat) | `xvpn-server` |
| `provision` | `xvpn-user-provision` | — |
| `git-shell` | `xvpn-git-shell` | — |
| `runner` | `xvpn-runner` | `xvpn-runner` |

## Regras

- Nginx/Samba/ufw **não** mudam neste deploy (WS já está em `/api/ws`).
- Health mínimo (quando `server` foi tocado): `systemctl is-active`, `GET /api/status` 200 (local e `https://xvpn.ihuull.com`), `GET /api/ws?token=` → 400, Samba só `10.66.66.1:445` / `127.0.0.1:445`, handshake WireGuard intacto. `27017` e `:53` não podem aparecer em `0.0.0.0`.
- Não use senhas de transcripts antigos para testar login.
- Se o serviço não subir, restaure o `.bak-*` mais recente em `/opt/xvpn/bin/` e `systemctl restart xvpn-server`.
