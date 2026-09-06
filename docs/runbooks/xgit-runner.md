# XGIT runner

O control-plane enfileira `CiJob`; ele nao executa Actions. Para consumir jobs, um peer precisa estar registrado no XGIT com `role=runner` e rodar `xvpn-runner` dentro da VPN.

## Single-node (Fase 68+)

Em produção o hub e o runner vivem no **mesmo** host `66.29.147.100` (`10.66.66.1`). O peer Compute `data` tem `role=runner`; `XVPN_CI_URL=http://10.66.66.1:8080` e `XVPN_GIT_HOST=https://xgit.corp.ihuull.com` (resolver via `/etc/hosts` ou dnsmasq para o IP do hub — **nao** o IP publico, senao o certificado falha).

## Provisionamento

1. Em `xadmin.corp.ihuull.com` → Compute, cadastre o host com `role=runner`, um hostname unico e IP WireGuard na sub-rede `10.66.66.0/24`.
2. Gere o runner token em `POST /api/servers/:id/runner-token`. O token aparece uma vez; guarde-o no arquivo de ambiente do peer, fora do Git.
3. No peer, instale Docker e `nektos/act` (`act` no `PATH`).
4. Compile/instale o binario separado `xvpn-runner` e a unidade `server/deploy/xvpn-runner.service`.
5. Crie `/etc/xvpn/xvpn-runner.env` com:

```text
XVPN_CI_URL=http://10.66.66.1:8080
XVPN_RUNNER_TOKEN=<token emitido no Compute>
XVPN_GIT_HOST=https://xgit.corp.ihuull.com
XVPN_ACT_PLATFORMS=ubuntu-latest=registry.corp.ihuull.com/xcorp/xvpn:ci-<tag>
```

`XVPN_ACT_PLATFORMS` mapeia `runs-on` do YAML para a imagem CI no `registry.corp` (Fase 71.1). Várias entradas separadas por vírgula: `ubuntu-latest=…,ubuntu-22.04=…`.

6. Habilite o servico:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now xvpn-runner.service
sudo journalctl -u xvpn-runner.service -f
```

## Clone do job (Fase 69.2)

O runner faz `git clone --depth 50 --branch <branch>` quando `job.Ref` e `refs/heads/...`. Sem `--branch`, o shallow clone pega `main` e o checkout do SHA do PR falha (`unadvertised object` / 502 no `git-upload-pack`).

## Enfileirar CI (HTTP e SSH — Fase 69.6)

- **Smart HTTP:** apos `git-receive-pack`, `enqueuePushJobs` cria jobs; se a branch tem PR aberto, o evento e `pull_request`.
- **SSH (`git@xgit`):** `xvpn-git-shell` compara heads antes/depois do `receive-pack` e enfileira igual (`OpenWriter` no SQLite — nao `OpenReadOnly`).

Smoke: `git push` numa branch com PR aberto → job `pending`/`running` em Actions; falha de CI **nao** fecha o PR.

## release-please (Fase 69.4) — smoke OK

REST (`/api/v3`, Git Data API) e GraphQL (`POST /api/graphql`, alias `/graphql`) no forge.
Smoke validado: `xg actions run release-please` → job success + PR `autorelease: pending`.
No runner, ProjectEnv (também via API, como secrets/vars do GitHub):

```bash
# GET/PUT — maintainer+
curl -H "Authorization: Bearer $JWE" \
  https://xgit.corp.ihuull.com/api/projects/xcorp/xvpn/actions/envs
curl -X PUT -H "Authorization: Bearer $JWE" -H "Content-Type: application/json" \
  https://xgit.corp.ihuull.com/api/projects/xcorp/xvpn/actions/envs \
  -d '{"items":[
    {"name":"GITHUB_API_URL","value":"https://xgit.corp.ihuull.com/api/v3","secret":false},
    {"name":"GITHUB_GRAPHQL_URL","value":"https://xgit.corp.ihuull.com/api/graphql","secret":false},
    {"name":"XGIT_TOKEN","value":"<ApiKey SA ci-xvpn xvpn_…>","secret":true}
  ]}'
```

Valores tipicos:

```text
GITHUB_API_URL=https://xgit.corp.ihuull.com/api/v3
GITHUB_GRAPHQL_URL=https://xgit.corp.ihuull.com/api/graphql
XGIT_TOKEN=<ApiKey SA forge — ex. ci-xvpn; ver forge-service-account.md / #187>
CURSOR_API_KEY=<user ou service-account no Cursor Dashboard → Integrations>
XVPN_PUBLISH_TOKEN=<mesmo valor de /opt/xvpn/xvpn-server.env no hub>
XVPN_SYNC_URL=https://xvpn.ihuull.com
```

`XGIT_TOKEN` preferencialmente é a **ApiKey** da SA `ci-xvpn` (`scopes: forge,git`), não um JWE humano — permite `xg`, git clone de `rootkit-lab/x-cli` e GraphQL/REST compat. Self-update do binário: composite [`.github/actions/setup-xg`](../../.github/actions/setup-xg/action.yml) (cache em `XDG_CACHE_HOME/x-cli`, #189) nos workflows `release-client` / `cursor-review`.
`XVPN_SYNC_URL` é **var** (`secret:false`); nos workflows usa `${{ env.XVPN_SYNC_URL }}`. `XVPN_PUBLISH_TOKEN` é secret; o runner também injeta como `--env` para o `act` expor no shell. `CURSOR_API_KEY` é secret do [Cursor Dashboard → Integrations](https://cursor.com/dashboard/integrations); o workflow `cursor-review.yml` faz skip verde se estiver vazio.

O workflow `release-please.yml` usa `secrets.XGIT_TOKEN` (não `GITHUB_TOKEN`): o `act` clona actions públicas de github.com; um JWE em `GITHUB_TOKEN` quebra o clone. O runner também remapeia JWE em `GITHUB_TOKEN` → env + `XGIT_TOKEN`.

O runner força `--env GITHUB_REPOSITORY=<org/slug>` (e `GITHUB_REPOSITORY_OWNER`). Sem isso, o `act` interpreta o remote HTTPS (`https://xgit…/org/repo`) como `owner=https:` e o release-please chama `GET /api/v3/repos/https:` → 404. **Não** use `--github-instance` no forge: o act passa a clonar `uses:` no host do forge em vez de github.com.

Secrets (`secret:true`) → `act --secret`; demais → `act --env`. Alias: `/api/projects/.../codespaces/envs`.

Smoke: disparar `release-please.yml` via `workflow_dispatch` (`xg actions run release-please`) ou merge em `main` (enfileira `push` + `mr`). ROADMAP 69.4 `[x]`.

Diagnóstico rápido:

```bash
curl -sS -X POST "https://xgit.corp.ihuull.com/api/graphql" \
  -H "Authorization: Bearer $XGIT_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"query":"query { repository(owner:\"xcorp\", name:\"xvpn\") { defaultBranchRef { name } } }"}'
```

## CI base image (Fase 71.1)

Imagem slim `registry.corp.ihuull.com/xcorp/xvpn:ci-<tag>` — Go, Node 22, GTK/WebKit, `python3-yaml`, `task` e `wails3` bakeados. Dockerfile: `server/deploy/ci/Dockerfile`. **Não** reutilizar `ihuull/codespace`. Imagem DX do IDE: tag `codespace-*` via `server/deploy/codespace/build-push.sh` / Action `codespace-image` ([codespaces.md](./codespaces.md), issue #79).

### Build e push (no host runner, com VPN)

```bash
# Login persistente no host (PAT forge — pull da base, não por job)
echo "$JWE" | docker login registry.corp.ihuull.com -u <user> --password-stdin

# Na raiz do clone
chmod +x server/deploy/ci/build-push.sh
./server/deploy/ci/build-push.sh 2026-08-27
```

### Configurar runner

Adicione em `/etc/xvpn/xvpn-runner.env`:

```text
XVPN_ACT_PLATFORMS=ubuntu-latest=registry.corp.ihuull.com/xcorp/xvpn:ci-2026-08-27
```

Reinstale o binário `xvpn-runner` e reinicie:

```bash
sudo systemctl restart xvpn-runner.service
```

Smoke: log do job deve conter `-P ubuntu-latest=registry.corp…` (via mock act ou `journalctl`). Dispare CI com push numa branch de teste.

### Rollback

Remova ou comente `XVPN_ACT_PLATFORMS` e reinicie o runner — o `act` volta à imagem pública (jobs falham se o `.github/workflows/ci.yml` já não tiver `setup-go`/`apt-get`).

| Sintoma | Causa tipica |
|---|---|
| `401` no `docker pull` da imagem CI | `docker login registry.corp` ausente ou expirado no **host** |
| act ainda puxa `catthehacker/ubuntu` | `XVPN_ACT_PLATFORMS` ausente ou runner antigo sem `-P` |
| `go: command not found` no job | imagem CI desatualizada ou env apontando tag errada |

## Imagem CI por repositório (Fase 71.2)

Cada project pode definir `act_platforms` (Settings → Actions ou `PATCH /api/projects/:org/:slug`). O claim CI devolve essa lista ao runner; ela **sobrepõe** o fallback global `XVPN_ACT_PLATFORMS` do peer.

Formato por linha: `ubuntu-latest=registry.corp.ihuull.com/<org>/<slug>:ci-<tag>`

### Build genérico

```bash
chmod +x server/deploy/ci/build-push-repo.sh
./server/deploy/ci/build-push-repo.sh xcorp/teste 2026-08-27 /caminho/do/clone
```

Procura `.github/ci/Dockerfile` ou `server/deploy/ci/Dockerfile`. O monorepo `xcorp/xvpn` continua a usar `./server/deploy/ci/build-push.sh <tag>` (wrapper).

### Concorrência no runner

```text
XVPN_RUNNER_WORKERS=2   # default 1; teto 8 — N jobs em paralelo no mesmo peer
```

Requer `xvpn-runner` actualizado (claim atómico `pending→running`). Aumente RAM/CPU do peer antes de subir workers.

Com `WORKERS>1`, o runner passa `--artifact-server-addr 127.0.0.1` e porta única por job (evita colisão no default `66.29.147.100:34567`). **Não reinicie** `xvpn-runner.service` com jobs `running` — o processo morre e o job fica órfão até cancel manual.

### Cache Go/npm entre jobs

Volumes persistentes no host (default):

```text
/var/cache/xvpn/gomod   → /root/go/pkg/mod nos containers act
/var/cache/xvpn/npm     → /root/.npm
```

Override: `XVPN_GO_MOD_CACHE`, `XVPN_NPM_CACHE`. O segundo `go build`/`npm ci` no mesmo peer reutiliza módulos.

## Diagnostico

```bash
systemctl status xvpn-runner.service
command -v act
docker info
```

| Sintoma | Causa tipica |
|---|---|
| `runner fora do peer esperado` | `wg_ip` do MeshServer != IP WireGuard real |
| `502` / `unadvertised object` | clone sem `--branch` (binario runner antigo) |
| Push SSH sem job CI | `xvpn-git-shell` antigo ou `xvpn.db` sem escrita para grupo `xvpn` |
| Cert errado no clone HTTPS | `/etc/hosts` apontando xgit para IP publico |
| `GET /api/v3/repos/https:` / `não encontrado` no release-please | runner sem `GITHUB_REPOSITORY=org/slug` (act + remote HTTPS) |
| `CURSOR_API_KEY` ausente / job `cursor-review` skip | ProjectEnv sem a key — esperado; o job fica verde e não comenta |
| `paths-filter` exige `base` ou `default_branch` | no XGIT use o job `changes` com `git diff` contra `origin/main` (act não monta `pull_request.base.sha`); monorepo filtra `server`/`web`/`chat`/`client`/`marketplace` — ver `.github/workflows/ci.yml` |
| `externally-managed-environment` no pip | imagem `act`/Debian bloqueia `pip install` system-wide — usar `apt install python3-yaml` nos jobs |
| `bind: address already in use` (porta 34567) | runner antigo ou `WORKERS>1` sem loopback — actualizar `xvpn-runner` e cancelar job órfão |
| CI preso em `running` após restart do runner | reaper (`XVPN_CI_STALE_AFTER`) ou `POST /api/ci/runners/reconcile`; deploy usa stop gracioso — ver abaixo |
| Job órfão após deploy | `deploy.sh` faz `systemctl stop` (SIGTERM) → reconcile → `start`; runner também reconcilia no boot |

### Resiliência CI (Fase 71.3)

O control-plane marca jobs `running` sem actividade (`updated_at` > `XVPN_CI_STALE_AFTER`, default **30m**) como `failed`. O runner, ao arrancar, chama `POST /api/ci/runners/reconcile` e encerra runs órfãos do seu `runner_id`. **SIGTERM** (systemd stop) mata o `act` filho e envia `/finish` failed.

Deploy do runner (**não** `restart` bruto):

```bash
systemctl stop xvpn-runner    # SIGTERM gracioso
# deploy.sh também chama reconcile via curl + token do env
systemctl start xvpn-runner
```

`concurrency: cancel-in-progress` no workflow cancela runs `pending`/`running` do mesmo grupo quando um push novo enfileira CI (monorepo: `ci-${{ github.ref }}`).

### Rollout — imagem CI por repositório

Cada repo deve definir **Settings → Actions → act platforms**:

```text
ubuntu-latest=registry.corp.ihuull.com/<org>/<slug>:ci-<tag>
```

Build/push: [`container-registry.md`](./container-registry.md) · script `server/deploy/ci/build-push-repo.sh`. Rebuild quando mudar toolchain (Go/Node/deps). Cache Go/npm entre jobs: volumes `/var/cache/xvpn/{gomod,npm}` no peer (default).

---

O computador de desenvolvimento nao e runner automaticamente. Ele so pode ser usado se estiver registrado como peer, tiver IP WireGuard aceito e possuir Docker/act.

## Assign → bot (`assign-agent`)

O hook de assign a um `RoleBot` cria `IssueAgentRun` e pode enfileirar o workflow `assign-agent` (secret `CURSOR_API_KEY` + `XGIT_TOKEN`). Ver `docs/areas/xgit-agents.md` § Assign → execute. Codespace headless (ProjectEnv `ASSIGN_AGENT_PREFER_CODESPACE`) reusa bootstrap do swarm; fallback = runner.
