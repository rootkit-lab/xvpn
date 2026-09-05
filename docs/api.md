# API do xvpn-server

Issuer SSO: `https://xauth.ihuull.com` (leitura ainda aceita o issuer legado `https://xvpn.ihuull.com`). Tokens humanos são **só JWE** (`dir` + `A256GCM`) com `aud` por app (`xvpn`, `xchat`, `xgroup`, `xdriver`, `xadmin`, `xgit`). JWT HMAC é rejeitado.

**API de plataforma (Fase 77):** prefixo estável `/api/v1`. Auth: JWE humano **ou** API key de `ServiceAccount` (`Authorization: Bearer xvpn_…` ou `X-Api-Key`). CRUD de service accounts e escrita de tags exigem sessão JWE `admin+`. Pedidos com API key têm rate limit in-memory (120/min por key PublicID; 429 + `Retry-After`). Spec OpenAPI: [`api-v1.yaml`](./api-v1.yaml). Ver `PLAN.md` §6.0.

Comunicação de app no desktop: `https://xchat.corp.ihuull.com` (intranet). Login web: `https://xauth.ihuull.com`. Portal/enroll: `https://xvpn.ihuull.com` (`/` portal; `/admin` → xadmin). Console: `https://xadmin.corp.ihuull.com` (só VPN; Fases 35+). Loja: `https://marketplace.ihuull.com` — schema em [`marketplace.md`](./marketplace.md). Drive: `https://xdriver.corp.ihuull.com` (só VPN; `xdriver.ihuull.com` não serve). Marketing xgroup: `https://xgroup.ihuull.com` (landing + perfil `/:user` com JWE; sem WS). App: `https://xgroup.corp.ihuull.com`.

Auth no browser: cookie `ihuull_session` (`Domain=.ihuull.com`, Secure, HttpOnly, SameSite=Lax), emitido só em `xauth.ihuull.com`. Desktop: `Authorization: Bearer <token>` em memória, sem cookie. Nunca na query do WebSocket.

## Auth e sessão

| Método | Path | Auth | Notas |
|---|---|---|---|
| POST | `/api/auth/login` | público + rate limit | Body `{username,password,aud?}`. Recusa `xbot`. Em `xauth` também grava o cookie de sessão. |
| POST | `/api/auth/logout` | público | Apaga o cookie `.ihuull.com`. |
| GET | `/api/auth/cli-redeem` | ticket XAUTH de uso único | troca ticket curto por JWE para o cliente `xg`; resposta `no-store` |
| GET | `/api/auth/me` | Bearer ou cookie | Papel atual do banco (não só o claim). `xgit_enabled` se `ProjectMember` ou ACL do app `xgit`. |
| POST | `/api/devices/enroll` | convite | Devolve IP, pubkey do server, `dns: ["10.66.66.1"]`. |
| GET | `/api/status` | público | Saúde, `api_version`, peers. |
| GET | `/api/audit` | admin+ | Lista paginada; `q` (actor/action), `client_id`, `auth_kind` (`jwe`\|`apikey`); campos `actor_id` / `client_id` / `auth_kind` (Fase 77) |

## API v1 (plataforma)

| Método | Path | Auth | Notas |
|---|---|---|---|
| GET | `/api/v1/status` | público | `api_version`, `api_surface: v1`, maintenance |
| GET | `/api/v1/me` | JWE ou API key | Identidade humana ou `service_account_id` (`sa-…`) + scopes |
| GET/POST | `/api/v1/service-accounts` | JWE admin+ | Lista paginada (`page`/`per_page`/`q`/`disabled`) / cria SA (`id` opaco `sa-…`). Body create: `{name, client_id?, forge_username?}`. Com `forge_username` cria `User` `RoleBot` ligado (`forge_user_id` / `forge_username` na resposta) — ApiKey com scope `forge` passa a autenticar o `xg` e o git Smart HTTP (#186). Create aplica quota `service_accounts` do plano do `client_id` (ou teto host se platform-scoped); `403` + `code: quota_exceeded` |
| DELETE | `/api/v1/service-accounts/:id` | JWE admin+ | Desactiva SA + keys |
| POST | `/api/v1/service-accounts/:id/keys` | JWE admin+ | Cria key; `secret` (`xvpn_…`) **só na resposta**. Escopos forge: `forge` (API `/api/projects|orgs|xgit|…`), `git` (Smart HTTP); plataforma: `status`, `networks`, `objects`, `*` |
| DELETE | `/api/v1/service-accounts/:id/keys/:keyId` | JWE admin+ | Revoga key |
| GET | `/api/v1/networks` | JWE viewer+ ou ApiKey `networks`/`hub`/`*` | Lista paginada (`page`/`per_page`/`q`); `id` opaco `net-…` |
| POST | `/api/v1/networks` | JWE admin+ ou ApiKey `networks`/`hub`/`*` | Cria overlay custom; body `{slug,name,cidr?,exit?,corp_access?,client_id?}` |
| GET | `/api/v1/networks/:id` | JWE viewer+ ou ApiKey `networks`/`hub`/`*` | Detalhe por `net-…` |
| POST | `/api/v1/objects?prefix=es-ck` | JWE viewer+ ou ApiKey `objects`/`*` | Upload content-addressed (#87); body raw ou multipart; ver [`object-store.md`](./object-store.md) |
| GET | `/api/v1/objects/:sha256` | idem | Download by sha; `?meta=1` = JSON |
| DELETE | `/api/v1/objects/:sha256` | JWE admin+ ou ApiKey `objects`/`*` | Apaga meta + blob |
| PUT | `/api/v1/resources/:type/:id/tags` | JWE admin+ | Body `{"tags":{"env":"prod"}}` (upsert parcial) |
| DELETE | `/api/v1/resources/:type/:id/tags/:key` | JWE admin+ | Remove uma chave |

## Identidade no túnel (só `10.66.66.1:8080`)

| Método | Path | Auth |
|---|---|---|
| GET | `/api/me` | IP do peer na subnet |
| POST | `/api/me/config` | IP do peer — refresh AllowedIPs/endpoint sem wipe de chave |
| POST | `/api/me/ssh-key` | IP do peer |

## Usuários e devices (RBAC)

CRUD em `/api/users`, convite, reset de senha, file-access, devices — `viewer+` lê, `admin+` escreve. Ver `PLAN.md` §6.7.

`User.products` (`core` \| `hub` \| `marketplace` \| `xgroup` \| `xdriver` \| `forge` \| `compute` \| `dns` \| `managed` \| `containers` \| `business`): escopo de um `admin` (Fase 35+; `hub` = XHUB Fase 76.1). Lista vazia = irrestrito. `super_admin` ignora. Escritas de produto exigem o id na lista (`PUT /marketplace/apps/:id/access` → `marketplace`; `DELETE /devices/:id` e waitlist/config → `core`; `/networks*` → `hub`; file-access → `xdriver`). IAM (users/roles) não é produto.

## xchat / xgroup (`/api/social/*`)

Mesmo backend. Hostname de produto: `xchat.corp` (WS/mensagens) e `xgroup.corp` (rede). Paths internos permanecem `/api/social/...` e `/social/...` (alias `/xgroup/...`).

| Método | Path | Notas |
|---|---|---|
| GET/PATCH | `/api/social/profile` | Perfil xgroup. PATCH: `display_name`, `bio`, `avatar_url`, `banner_url` (`attachment:<id>`), `theme` (paleta: `primary`, `safe`, `xgroup`…) |
| GET | `/api/social/people` | Diretório |
| POST/DELETE | `/api/social/follow/:username` | |
| GET/POST | `/api/social/groups` | |
| GET/POST | `/api/social/threads` | DM |
| GET/POST | `/api/social/threads/:kind/:id/messages` | |
| POST | `/api/social/attachments` | 32 MiB, JWT |
| GET/POST | `/api/social/stories` | 24h |
| POST | `/api/social/acks` | entregue/lido |
| GET | `/api/social/feed` | Timeline (self + following; mural geral se vazio) |
| POST | `/api/social/posts` | Máx. 280 caracteres |
| POST | `/api/social/posts/:id/star` | Toggle estrela |
| GET/POST | `/api/social/posts/:id/comments` | Comentários (280) |
| POST | `/api/social/posts/:id/repost` | Toggle repost (não o próprio) |
| GET | `/api/social/u/:username` | Perfil + `presence` visível (`invisible` vira `offline`) |
| GET | `/api/social/u/:username/posts` | Posts do perfil (`presence` do autor) |
| DELETE | `/api/social/posts/:id` | Autor ou admin |
| GET | `/api/ws` | Auth no **primeiro frame**, nunca `?token=` |

## XDriver (`xdriver.corp.ihuull.com` apenas)

| Método | Path | Notas |
|---|---|---|
| GET | `/api/driver/ls` | `root=home\|shared`, `path=` |
| POST | `/api/driver/mkdir` | |
| POST | `/api/driver/upload` | multipart, 2 GiB |
| GET | `/api/driver/download` | `inline=1` para visualizar no browser |
| PUT | `/api/driver/write` | texto até 2 MiB (`root`, `path`, `content`) |
| POST | `/api/driver/extract` | zip / tar.gz; recusa `..`; pasta nova ao lado |
| DELETE | `/api/driver/rm` | path obrigatório |

Qualquer outro `Host` → 404. `xdriver.ihuull.com` não serve estas rotas.

## Forge git (`xgit.corp.ihuull.com` apenas)

Smart HTTP (não é `/api`). Fora da VPN o Nginx recusa. Sem `git://`.

| Método | Path | Auth | Notas |
|---|---|---|---|
| GET | `/:org/:slug/info/refs?service=git-upload-pack` | Basic (usuário + JWE) ou Bearer | clone/fetch. Path plano `/<slug>` não existe. |
| POST | `/:org/:slug/git-upload-pack` | idem | |
| GET | `/:org/:slug/info/refs?service=git-receive-pack` | idem | push: developer+; branch protegida = maintainer+ |
| POST | `/:org/:slug/git-receive-pack` | idem | |

### GitHub API v3 (compat) — feito

Shim REST mínimo para o `release-please` / Octokit com
`GITHUB_API_URL=https://xgit.corp.ihuull.com/api/v3` (Bearer JWE = mesmo
token do forge). Também responde em `/repos/:owner/:repo/...` (sem
`/api/v3`). **Não** faz upload de assets de release.

| Método | Path | Notas |
|---|---|---|
| GET | `/api/v3/repos/:owner/:repo` | metadados (`full_name`, `default_branch`, `private`) |
| GET | `/api/v3/repos/:owner/:repo/git/ref/*ref` | `heads/main`, `tags/v1` |
| GET/POST/PATCH | `/api/v3/repos/:owner/:repo/git/refs…` | criar/atualizar branch ou tag leve |
| GET/POST/PATCH | `/api/v3/repos/:owner/:repo/pulls…` | lista/cria/edita/fecha PR (mapeado) |
| GET/PUT | `/api/v3/repos/:owner/:repo/contents/*path` | ler/gravar blob (content base64) |
| GET | `/api/v3/repos/:owner/:repo/tags` | lista tags |
| POST | `/api/v3/repos/:owner/:repo/git/tags` | tag anotada leve (object=sha) |
| POST | `/api/v3/repos/:owner/:repo/releases` | cria tag + JSON sintético estilo GitHub |
| POST/DELETE | `/api/v3/repos/:owner/:repo/issues/:number/labels…` | labels da PR de release (número = PR) |

`html_url` usa `https://xgit.corp.ihuull.com/{owner}/{repo}/pulls/{n}`.
ACL idêntica ao forge (sessão/JWE). Rotas nativas `/api/projects/...`
permanecem.

### GitHub GraphQL (compat) — **feito (69.4)**

Endpoint: `POST /api/graphql` e alias `/graphql`
(`GITHUB_GRAPHQL_URL=https://xgit.corp.ihuull.com/api/graphql`). Auth:
Bearer JWE. Subset do `release-please` (`PLAN.md` §13.7):

1. `repository` + `defaultBranchRef`
2. `ref.target.history` + `associatedPullRequests` (labels, mergeCommit, files)
3. `pullRequests(baseRefName, states, orderBy)` (mergeCommit, files, labels)
4. `releases` sintéticos a partir de tags leves

Erros: `{ "errors": [{ "message": "..." }] }`. Repo inexistente/sem ACL →
`{ "data": { "repository": null } }`. 69.4 fechada: smoke
`release-please` via `act` no runner (PR `autorelease: pending`).

| Método | Path | Auth | Notas |
|---|---|---|---|
| GET | `/api/xgit/settings` | sessão | defaults do forge + `clone_host` + `agents_max_concurrent` |
| PATCH | `/api/xgit/settings` | admin + `forge` | visibility/network padrão, `allow_member_create`, `agents_max_concurrent` |
| GET | `/api/orgs/:org` | sessão | home da org: times, repos visíveis (ACL), templates abertos no time `workflows` |
| GET | `/api/orgs/:org/teams/:team/members` | viewer+, OrgMember ou membro do time/pai | 404 se o caller não vê o time |
| POST | `/api/orgs/:org/teams/:team/members` | owner/admin da org ou admin+ | `{user_id}` — `viewer` é só leitura |
| DELETE | `/api/orgs/:org/teams/:team/members/:userID` | idem | remove do time |
| GET | `/api/projects` | sessão | `?scope=all` (viewer+) lista todos; `?scope=mine` = ProjectMember ∪ OrgMember ∪ OrgTeamMember. `?org=&team=` filtra (`team=root` = sem time). `?cards=1` acrescenta language, last_commit, spark e stars. Member + `scope=all` → 403 |
| GET | `/api/xgit/overview` | sessão | perfil, populares, heatmap (1 ano) e activity do mês corrente (+ cursor para meses anteriores) |
| GET | `/api/xgit/activity?month=YYYY-MM` | sessão | activity paginada por mês (até 1 ano); retorna `has_more` e `prev_month` |
| GET | `/api/xgit/stars` | sessão | repositórios com estrela |
| GET | `/api/ci/workflow-templates` | sessão | galeria New workflow (`?category=publish&q=`). Categorias + cards. Publish: npm/pypi/generic/maven/nuget/gem |
| POST | `/api/projects/:org/:slug/workflows` | developer+ ou `forge` | `{template_id}` grava `.github/workflows/<name>.yml` (Fase 69) ou legado `.xvpn-ci.sh`. Placeholders `{{REPO}}` viram `<org>/<slug>`. Sem interpolar JWE |
| GET | `/api/xgit/packages` | sessão | packages visíveis (ACL do projeto). `project_slug` = `<org>/<slug>`. Exemplos `xcorp/hello-*` no boot (45.3) |
| GET | `/api/projects/:org/:slug/packages` | sessão + ACL | lista + `can_publish` |
| POST | `/api/projects/:org/:slug/packages` | developer+ ou `forge` | multipart `name`, `version`, `kind` (`generic`/`npm`/`pypi`/`maven`/`nuget`/`rubygems`), `file` (≤64 MiB) |
| GET | `/api/projects/:org/:slug/packages/:id/download` | sessão + ACL | blob da versão |
| PUT | `/api/packages/:org/:slug/npm/*pkg` | developer+ ou `forge` | `npm publish` (manifest + `_attachments` base64). Registry: `https://xgit.corp.ihuull.com/api/packages/:org/:slug/npm/` |
| GET | `/api/packages/:org/:slug/npm/*pkg` | sessão + ACL | packument npm (`versions`, `dist-tags.latest`, `dist.tarball`) |
| POST | `/api/packages/:org/:slug/pypi` | developer+ ou `forge` | twine (`name`, `version`, `content`). Nome PEP 503 |
| GET | `/api/packages/:org/:slug/pypi/simple/` | sessão + ACL | índice PEP 503 (HTML) ou PEP 691 (`Accept: application/vnd.pypi.simple.v1+json`) |
| GET | `/api/packages/:org/:slug/pypi/simple/:name/` | sessão + ACL | ficheiros + `#sha256=`. Host só `xgit.corp` / `xadmin.corp` |
| PUT | `/api/packages/:org/:slug/maven/*` | developer+ ou `forge` | `mvn deploy` (layout Maven2). SNAPSHOT ok. Checksums `.md5`/`.sha1` gerados no GET |
| GET | `/api/packages/:org/:slug/maven/*` | sessão + ACL | artefacto, `maven-metadata.xml` e hashes |
| GET | `/api/packages/:org/:slug/nuget/index.json` | sessão + ACL | service index NuGet v3 |
| PUT/POST | `/api/packages/:org/:slug/nuget` | developer+ ou `forge` | `dotnet nuget push` (multipart `package`/`file` ou body raw) |
| GET | `/api/packages/:org/:slug/nuget/flat/:name/index.json` | sessão + ACL | `{versions}` |
| GET | `/api/packages/:org/:slug/nuget/flat/:name/:version/:file` | sessão + ACL | download `.nupkg` |
| POST | `/api/packages/:org/:slug/rubygems` | developer+ ou `forge` | `gem push` (também `/rubygems/api/v1/gems`) |
| GET | `/api/packages/:org/:slug/rubygems/gems/:filename` | sessão + ACL | download `.gem` |
| GET | `/api/registry/token` | sessão + host `registry.corp` | Docker token (`?scope=repository:<org>/<slug>:pull,push`). JWE amarrado ao repo |
| GET | `/api/registry/auth` | sessão ou token de packages | `auth_request` Nginx (`X-Original-URI` `/v2/<org>/<slug>/…`). GET=pull; PUT=push (developer+) |
| GET | `/api/projects/:org/:slug/wiki` | sessão + ACL | lista páginas (`refs/xgit/wiki`) |
| GET/PUT | `/api/projects/:org/:slug/wiki/:page` | GET=ACL; PUT=developer+ | Home.md = `#1`. Preview GFM no XGIT |
| GET | `/api/projects/:org/:slug/pages` | sessão + ACL | `{url, published}` |
| POST | `/api/projects/:org/:slug/pages` | developer+ ou JWE `aud=packages` | `source=docs\|public` ou multipart `file` (tar.gz/zip). Disco `/opt/xvpn/data/pages` |
| GET | `https://pages.corp.ihuull.com/:org/:slug/` | só VPN | `index.html` estático. Sem A público |
| GET | `/api/projects/:org/:slug/security` | sessão + ACL | findings (`SecAlert`) + `verification` + `targets` allowlist + policy `SECURITY.md` + empty states |
| PUT | `/api/projects/:org/:slug/security/targets` | maintainer+ | body `{ "hosts": ["lab.example.com"] }` — allowlist verify (Fase 73.1) |
| POST | `/api/projects/:org/:slug/security/report` | reporter+ | issue `restricted` (só maintainer + autor) |
| GET | `/api/projects/:org/:slug/agents` | sessão + ACL | codespaces do repo; `filter=mine|attention|active|completed`. Maintainer vê todos |
| GET/POST | `/api/projects/:org/:slug/swarms` | sessão + ACL / developer+ | lista e cria swarm (#20/#39); body opcional `mode` (`standard`\|`offensive`), `allowlist_ref=project` |
| GET/PATCH/DELETE | `/api/projects/:org/:slug/swarms/:id` | sessão + ACL / developer+ | detalhe, editar (swarm parado), apagar |
| POST | `/api/projects/:org/:slug/swarms/:id/start` | developer+ | inicia codespaces remotos (`min(max_concurrent, org_cap, host_cap=1)`); ofensivo exige Security targets; comenta na issue do membro; xbot Sistema (debounce 5m) |
| POST | `/api/projects/:org/:slug/swarms/:id/stop` | developer+ | para runs activos |
| POST | `/api/projects/:org/:slug/star` | sessão + ACL | toggle da estrela |
| POST | `/api/xgit/repos` | admin + `forge`, ou `member` se a flag permitir | `{org,slug,…}` — org obrigatória (`xcorp`). Sem path plano. |
| POST | `/api/projects` | idem | `{org,slug}` obrigatórios |
| GET | `/api/projects/:org/:slug/tree` | sessão + ACL | `?ref=&path=` |
| GET | `/api/projects/:org/:slug/blob` | sessão + ACL | `?path=` obrigatório, `?ref=` |
| GET | `/api/projects/:org/:slug/commits` | sessão + ACL | `?ref=&path=&n=` |
| GET | `/api/projects/:org/:slug/commits/:sha` | sessão + ACL | detalhe (mensagem, parents, files, diff) |
| GET | `/api/projects/:org/:slug/compare` | sessão + ACL | `?base=&head=` — commits, diff, ahead/behind, mergeable |
| GET | `/api/projects/:org/:slug/git` | sessão | `clone_url`, `exists`, `default_branch`, `protected_branches` |
| POST | `/api/projects/:org/:slug/git` | admin + `forge` | cria o bare se faltar |
| PUT | `/api/projects/:org/:slug/protected-branches` | admin + `forge` | substitui a lista (padrões por nome; `required_approvals`, `required_status_checks`) |
| PATCH | `/api/projects/:org/:slug` | maintainer+ / `forge` | inclui `default_branch` (atualiza HEAD do bare + protege o padrão); `archived` bool → `archived_at`; `actions_fork_prs` bool (default false) |
| DELETE | `/api/projects/:org/:slug` | admin + `forge` | body `{confirm: slug}`; remove bare + members/envs/hooks; audit `project.delete` |
| POST | `/api/projects/:org/:slug/transfer` | maintainer+ origem e destino (ou `forge`) | body `{org}`; muda `organization_id` e move bare; 409 se slug conflita |
| GET/POST | `/api/projects/:org/:slug/environments` | maintainer+ | lista/cria environments (`name`, `required_reviewers` opcional) |
| GET/PATCH/DELETE | `/api/projects/:org/:slug/environments/:name` | maintainer+ | detalhe / renomeia / remove (cascade nos secrets do env) |
| GET/PUT | `/api/projects/:org/:slug/environments/:name/secrets` | maintainer+ | secrets/vars do environment (mesmo shape de `/actions/envs`) |
| GET/PUT | `/api/projects/:org/:slug/actions/envs` | maintainer+ (PUT) | secrets/vars de **repositório**; `?environment=NAME` escopo do env |
| GET/PUT | `/api/projects/:org/:slug/codespaces/envs` | maintainer+ (PUT) | alias repo-level (sem misturar environment) |

| GET/POST | `/api/projects/:org/:slug/hooks` | maintainer+ | webhooks HTTP (`url`, `secret`, `events`: `push`/`pull_request`/`release`, `active`) |
| PATCH/DELETE | `/api/projects/:org/:slug/hooks/:id` | maintainer+ | atualiza ou remove; secret nunca volta no GET (`has_secret`) |
| GET | `/api/projects/:org/:slug/hooks/:id/deliveries` | maintainer+ | últimas entregas (status, snippets) |
| GET/POST | `/api/projects/:org/:slug/deploy-keys` | maintainer+ | deploy keys do repo (`title`, `public_key`, `read_only` default true) |
| DELETE | `/api/projects/:org/:slug/deploy-keys/:id` | maintainer+ | remove e reescreve authorized_keys |
| PATCH | `/api/v3/repos/:owner/:repo` | maintainer+ | compat GitHub: `default_branch`, `description`, `name` |
| GET | `/api/projects/:org/:slug/branches` | sessão + ACL do projeto | heads do bare; `?sort=recent&n=` → `{name,date}[]` |
| GET | `/api/projects/:org/:slug/issues` | sessão + ACL | `?status=&q=&author=&assignee=&label=&mentioned=&milestone=&sort=` (`me` em author/assignee/mentioned). Resposta: `items`, `open_count`, `closed_count` |
| POST | `/api/projects/:org/:slug/issues` | reporter+ ou `forge` | abre issue + thread interna + post XGROUP. `milestone` = número |
| GET | `/api/projects/:org/:slug/issues/:n` | sessão + ACL | |
| GET | `/api/projects/:org/:slug/issues/:n/comments` | sessão + ACL | timeline paginada (`author`, `body`, `created_at`); exclui mensagem bootstrap da thread |
| POST | `/api/projects/:org/:slug/issues/:n/comments` | reporter+ ou `forge` | comentário na issue (mesmo contrato do `xg issue comment`) |
| GET | `/api/projects/:org/:slug/issues/:n/attachments` | sessão + ACL | lista anexos de imagem (`items`: id, name, url, content_type, size_bytes) |
| POST | `/api/projects/:org/:slug/issues/:n/attachments` | reporter+ ou `forge` | multipart `file`; MIME png/jpeg/webp/gif; ≤8 MiB; máx. 10/issue. Resposta: `{ id, name, url, content_type, size_bytes }` |
| GET | `/api/projects/:org/:slug/issues/:n/attachments/:id` | sessão + ACL | stream do blob (auth = ver a issue) |
| PATCH | `/api/projects/:org/:slug/issues/:n` | autor, maintainer+ ou `forge` | título, corpo, labels, assignees, milestone, open/closed |
| GET | `/api/projects/:org/:slug/labels` | sessão + ACL | labels distintas das issues |
| GET | `/api/projects/:org/:slug/milestones` | sessão + ACL | `?status=open\|closed` |
| POST | `/api/projects/:org/:slug/milestones` | reporter+ ou `forge` | `title`, `description`, `due_on` (YYYY-MM-DD) |
| PATCH | `/api/projects/:org/:slug/milestones/:n` | autor, maintainer+ ou `forge` | título, due, open/closed |
| GET | `/api/projects/:org/:slug/work-projects` | sessão + ACL | boards do repo. `?status=&q=` |
| POST | `/api/projects/:org/:slug/work-projects` | reporter+ ou `forge` | `template`: `kanban`/`board`/`table`/`bug`/`roadmap` |
| PATCH | `/api/projects/:org/:slug/work-projects/:n` | autor, maintainer+ ou `forge` | título, open/closed, views, `workflows` (built-in GitHub-like: `auto_add`, `item_closed`, …) |
| GET | `/api/projects/:org/:slug/work-projects/:n` | sessão + ACL | inclui `items` (sem archived), `workflows`; GET hidrata defaults + backfill closed→Done |
| GET | `/api/projects/:org/:slug/work-projects/:n/items` | sessão + ACL | |
| POST | `/api/projects/:org/:slug/work-projects/:n/items` | reporter+ | draft (`title`) ou `issue`/`mr` |
| PATCH | `/api/projects/:org/:slug/work-projects/:n/items/:id` | reporter+ | `column`, `position`, `title` |
| DELETE | `/api/projects/:org/:slug/work-projects/:n/items/:id` | autor do item ou maintainer+ | |
| GET | `/api/projects/:org/:slug/merge-requests` | sessão + ACL | `?status=open\|merged\|closed`, `q`, `author`, `assignee`, `reviewer`, `label`, `draft=true`, `sort=newest\|oldest\|updated`; retorna `open_count`, `closed_count`, `merged_count` |
| POST | `/api/projects/:org/:slug/merge-requests` | developer+ ou `forge` | abre MR + thread XCHAT + post XGROUP; body opcional `labels`/`assignees`/`reviewers`/`draft` |
| GET | `/api/projects/:org/:slug/merge-requests/:iid` | sessão + ACL | `can_merge`, `checks_block`, `mergeable`, `draft`, `subscribed`, `linked_issues` |
| PATCH | `/api/projects/:org/:slug/merge-requests/:iid` | autor ou maintainer+ | título, descrição, `labels`, `assignees`, `reviewers`, `milestone_number` (0 = limpar), `draft`; só se aberto |
| POST | `/api/projects/:org/:slug/merge-requests/:iid/merge` | maintainer+ se target protegida | body opcional `{squash,delete_branch,admin}`; bloqueia se CI falhou salvo `admin` (audit `project.pr.merge.admin`) |
| POST | `/api/projects/:org/:slug/merge-requests/:iid/close` | autor, maintainer+ ou `forge` | |
| POST | `/api/projects/:org/:slug/merge-requests/:iid/watch` | sessão + ACL | body `{watch: true\|false}` — subscribe/unsubscribe |
| GET | `/api/projects/:org/:slug/merge-requests/:iid/commits` | sessão + ACL | `base..head` |
| GET | `/api/projects/:org/:slug/merge-requests/:iid/diff` | sessão + ACL | `{diff, files[], additions, deletions}`; unified teto 1 MiB |
| GET | `/api/projects/:org/:slug/merge-requests/:iid/reviews` | sessão + ACL | |
| POST | `/api/projects/:org/:slug/merge-requests/:iid/reviews` | reporter+ | `approve` / `request_changes` / `comment` |
| GET | `/api/xcodespaces` | sessão | `?slug=` lista workspaces do user |
| POST | `/api/xcodespaces` | sessão + ACL do repo | `slug`, `branch`, `kind`=`quick`\|`remote`. Remote exige developer+ |
| GET | `/api/xcodespaces/:id` | dono ou `forge` | `kind`, `status`, `runtime_url` |
| POST | `/api/xcodespaces/:id/start` | developer+ | liga o container (teto 1 em execução) |
| POST | `/api/xcodespaces/:id/stop` | dono ou `forge` | para o container; volume fica |
| DELETE | `/api/xcodespaces/:id` | dono ou `forge` | apaga worktree ou volume+container |
| GET | `/api/xcodespaces/:id/tree` | dono | `?path=` |
| GET | `/api/xcodespaces/:id/blob` | dono | `?path=` teto 2 MiB |
| PUT | `/api/xcodespaces/:id/contents` | developer+ | grava arquivo no worktree |
| POST | `/api/xcodespaces/:id/commit` | developer+ | commit no worktree; branch protegida → nova branch + PR |
| GET | `/api/xcodespaces/llm/models` | codespace/sessão | catálogo enabled (`LLMProvider`/`LLMModel`); fallback singleton Settings |
| POST | `/api/xcodespaces/llm/chat` | codespace/sessão | proxy chat (key só no VPS) |
| GET | `/api/services/llm/models` | service token (corp host) | mesmo catálogo do painel; para containers da intranet (ex.: intel-feed) |
| POST | `/api/services/llm/chat` | service token (corp host) | completion reusando `completeLLMChat`; key nunca sai do VPS. Body `{messages, model?, max_tokens?, system?}` |
| POST | `/api/config/xcodespaces/service-token` | core admin | rotaciona o service token (plaintext devolvido 1×; hash em `CodespaceSettings.ServiceTokenHash`) |
| PUT | `/api/projects/:org/:slug/contents` | developer+ | commit no bare; branch protegida sem push → nova branch + PR |
| GET | `/api/projects/:org/:slug/archive` | sessão + ACL | ZIP da ref (`?ref=`) |
| POST | `/api/projects/:org/:slug/tags` | maintainer+ ou `forge` | cria tag leve sem sobrescrever; body `{name, ref}` |
| POST | `/api/projects/:org/:slug/actions/:workflow/dispatch` | developer+ | enfileira workflow com `workflow_dispatch`; body opcional `{ref}` |
| GET | `/api/projects/:org/:slug/jobs` | sessão + ACL | lista CI. `?workflow=&mr=&status=in_progress\|failed\|success&branch=&event=`. Inclui `workflows` (Fase 69, `act`). Job JSON: `steps`, `fail_fast`, `workflow_path` |
| GET | `/api/projects/:org/:slug/jobs/:n` | sessão + ACL | run enriquecido (title, event, `jobs`, `graph`, `annotations`, can_*) |
| GET | `/api/projects/:org/:slug/jobs/:n/annotations` | sessão + ACL | Annotations persistidas (`error`/`warning`/`notice`); fallback parse do log |
| GET | `/api/projects/:org/:slug/jobs/:n/log` | sessão + ACL | texto completo; `?since=N` → JSON `{content,offset,next,complete}`; `Accept: text/event-stream` ou `?stream=1` → SSE |
| GET | `/api/projects/:org/:slug/jobs/:n/steps` | sessão + ACL | steps parseados do log act; `?job=` filtra |
| GET | `/api/projects/:org/:slug/jobs/:n/jobs/:jobName/steps` | sessão + ACL | idem, filtrado por job |
| GET | `/api/projects/:org/:slug/jobs/:n/artifact` | sessão + ACL | blob |
| POST | `/api/projects/:org/:slug/jobs/:n/cancel` | maintainer+ ou `forge` | também em `awaiting_approval` |
| POST | `/api/projects/:org/:slug/jobs/:n/approve` | maintainer+ ou `forge` | `awaiting_approval` → `pending` |
| POST | `/api/projects/:org/:slug/jobs/:n/rerun` | maintainer+ ou `forge` | run terminal → novo `pending` |

`graph` vem do YAML Actions (`needs`, matrix, concurrency). Annotations são ingeridas no finish/log do runner (`::error::`, exit code, erros de compilador).
| GET | `/api/projects/:org/:slug/runners` | sessão + ACL | peers `role=runner` do projeto (sem token) |
| POST | `/api/servers/:id/runner-token` | admin + `compute` | token uma vez; só `role=runner` |
| GET | `/api/ci/jobs/next` | VPN + token do runner | 204 se vazio |
| POST | `/api/ci/jobs/:id/log` | VPN + token | corpo = log; default sobrescreve; `?append=1` ou `X-CI-Log-Append: 1` concatena (máx. ~2 MiB) |
| POST | `/api/ci/jobs/:id/finish` | VPN + token | |
| POST | `/api/ci/jobs/:id/artifact` | VPN + token | multipart `file` |
| GET | `/api/services` | viewer+ | lista; `?project=` |
| GET | `/api/services/:slug` | viewer+ | sem senha |
| GET | `/api/services/:slug/mongo/databases` | viewer+ (ou ProjectMember) | só `kind=mongo` |
| POST | `/api/services/:slug/mongo/databases` | admin + (`managed` \| ProjectMember developer+) | host local; nome DB |
| GET | `/api/services/:slug/mongo/users` | viewer+ (ou ProjectMember) | sem senha; `uri_hint` template |
| POST | `/api/services/:slug/mongo/users` | admin + (`managed` \| ProjectMember developer+) | senha uma vez; roles `read`/`readWrite`/`dbAdmin` |
| DELETE | `/api/services/:slug/mongo/users/:username` | admin + (`managed` \| ProjectMember developer+) | dropUser |
| POST | `/api/services` | admin + `managed` | senha uma vez; DNS `svc-<slug>.corp` se bind wg0 |
| POST | `/api/services/:slug/apply` | admin + `managed` | reaplica (local) ou marca pending (malha) |
| POST | `/api/services/:slug/stop` | admin + `managed` | |
| POST | `/api/services/:slug/rotate` | admin + `managed` | senha uma vez |
| DELETE | `/api/services/:slug` | admin + `managed` | para + apaga DNS |
| GET | `/api/projects/:org/:slug/services` | sessão + ACL | sem senha |
| POST | `/api/servers/:id/agent-token` | admin + `compute` | token uma vez; `mesh` ou `runner` |
| GET | `/api/svc/desired` | VPN + token do agent | estado a aplicar no peer |
| POST | `/api/svc/:id/status` | VPN + token | `ready` / `error` / `stopped` |

Outro `Host` nas rotas smart HTTP → 404.

## Models LLM (xadmin, #34)

| Método | Path | Auth | Notas |
|---|---|---|---|
| GET | `/api/admin/llm/providers` | viewer+ `core` | lista providers + models; `has_key` sem plaintext |
| POST | `/api/admin/llm/providers` | admin `core` | cria provider (`slug`, `protocol`, `base_url`, `api_key` write-only) |
| GET/PATCH/DELETE | `/api/admin/llm/providers/:id` | viewer+/admin `core` | detalhe / editar / apagar |
| POST | `/api/admin/llm/providers/:id/test` | admin `core` | ping “ok” no model default |
| POST | `/api/admin/llm/providers/:id/models` | admin `core` | cria model |
| PATCH/DELETE | `/api/admin/llm/models/:id` | admin `core` | editar / apagar model |

UI: `/admin/models`. Seed: glm, openai, anthropic, groq, openrouter, deepseek, gemini, compatible. Migra key do singleton `CodespaceSettings` na 1ª listagem.

## Marketplace (`marketplace.ihuull.com`)

| Método | Path | Auth |
|---|---|---|
| GET | `/api/marketplace/apps` | sessão + ACL + `network` |
| GET | `/api/marketplace/assets/:id/download` | sessão + ACL + `network` |
| POST | `/api/marketplace/sync` | `XVPN_PUBLISH_TOKEN` |

`visibility` (quem, ACL) ≠ `network` (onde). App `network: vpn` não lista nem baixa em `marketplace.ihuull.com` sem túnel; aparece quando o peer está na VPN (`10.66.66.0/24`). Host `*.corp` sozinho não basta. `network: public` aparece na loja pública com JWE (nunca anônimo).

ACL admin: `PUT /api/marketplace/apps/:id/access` no xadmin (tela **ACL**, não a vitrine), só com escopo `marketplace` (ou admin irrestrito / `super_admin`). Catálogo e ACL são telas distintas (`PLAN.md` §6.8, [`marketplace.md`](./marketplace.md)).

## Compute (malha)

`viewer+` lê; escrita exige `admin+` e produto `compute`. Ver [`areas/compute.md`](./areas/compute.md).

| Método | Path | Notas |
|---|---|---|
| GET | `/api/servers` | lista + contas BitLaunch (token hint) |
| POST | `/api/servers/import` | upsert control-plane + sync BitLaunch |
| POST | `/api/servers/register` | VPS já existente (manual). Body: `hostname`, `ipv4`, `role?`, `notes?`. **Rejeita** `ssh_private_key` / `private_key`. Resposta inclui `enroll_token` + `bootstrap` uma vez. Seed: nó `data` (`66.29.147.100`) |
| POST | `/api/servers/:id/enroll-token` | admin + `compute` | regenera enroll + bootstrap (uma vez); list/get não vazam token |
| POST | `/api/servers` | cria no BitLaunch + cloud-init |
| POST | `/api/servers/enroll` | público + rate limit; só pubkey WG |
| GET/PATCH/DELETE | `/api/servers/:id` | destroy não chama BitLaunch se `bitlaunch_id` for `manual-*` / `local-*`; nó `data` é protegido |

## Backups full-env (xadmin, Fase 44 + #19)

Só **`super_admin`**. Secret do destino nunca volta no GET. Scheduler: VPN (handshake ≤5m + debounce) e cron diário UTC; falha auto → xbot Sistema.

| Método | Path | Notas |
|---|---|---|
| GET/PATCH | `/api/backups/settings` | includes + `include_host`, auto VPN, cron, `copy_shared_mongo` |
| GET | `/api/backups/status` | presença do trigger, debounce, Drive OAuth, path shared |
| GET/POST | `/api/backups/destinations` | `kind`: `sftp` `b2` `s3` `webdav` `drive` `xdriver` `shared` `host` |
| PATCH/DELETE | `/api/backups/destinations/:id` | PATCH pode rotacionar `secret` |
| GET | `/api/backups/jobs` | últimos 40 (`trigger`, `restore`) |
| POST | `/api/backups/destinations/:id/run` | `{dry_run}` |
| POST | `/api/backups/jobs/:id/restore` | `{dry_run}` ou `{confirm:true}`; alvo sob staging |

Restore: [`docs/runbooks/backup-restore.md`](./runbooks/backup-restore.md). `backup.sh` local permanece.

## Hooks (xbot)

| Método | Path | Auth |
|---|---|---|
| POST | `/api/hooks/chat/broadcast` | `Authorization: Bearer $XBOT_TOKEN` |

Body: `{ "body": "texto", "group": "Sistema" }`. Cria/usa o grupo, adiciona todos os membros humanos, posta como `xbot`. Secret no Actions: `XBOT_TOKEN`. Nunca JWT de pessoa.

## Metering / usage (Fase 75.0)

Produto `business`. Métricas canónicas: `container.hours`, `vpn.peers`, `storage.gb_days`, `network.count`. IDs `usg-…`. Rate card no `Plan` (`unit_cents`). Sem gateway nesta fase.

| Método | Path | Auth | Notas |
|---|---|---|---|
| POST | `/api/admin/usage` | admin `business` | grava `UsageRecord` (emissor manual até job/emissores) |
| GET | `/api/admin/usage?client_id=` | viewer+ `business` | lista; filtros `product`, `metric` |
| GET | `/api/admin/usage/aggregate?client_id=&from=&to=` | viewer+ `business` | soma por product+metric (RFC3339) |
| GET | `/api/me/usage` | sessão | só o `Client` do caller |

## Invoices (Fase 75.1)

Produto `business`. Números `INV-YYYY-NNNN` (sequência atómica). Draft só a partir de usage no período (sem fatura inventada). `external_ref` no schema (vazio até gateway).

| Método | Path | Auth | Notas |
|---|---|---|---|
| POST | `/api/admin/invoices` | admin `business` | `{client_id, period_start, period_end}` → draft |
| GET | `/api/admin/invoices` | viewer+ `business` | `client_id`, `status` |
| GET | `/api/admin/invoices/:id` | viewer+ `business` | detalhe + linhas |
| POST | `/api/admin/invoices/:id/issue` | admin `business` | draft → issued |
| POST | `/api/admin/invoices/:id/mark-paid` | admin `business` | issued/overdue → paid |
| POST | `/api/admin/invoices/:id/void` | admin `business` | draft/issued/overdue → void |
| GET | `/api/me/invoices` | sessão | só o `Client` do caller |

UI: `/admin/billing/invoices`, XPORTAL `/billing`.

## Waitlist

`POST /api/waitlist` — único write público além de login/enroll. Rate limit por IP.

## Packages Maven / NuGet / RubyGems (Fase 59)

Host só `xgit.corp` / `xadmin.corp` (`RequirePackagesHost`). Auth = Bearer JWE ou Basic (usuário + senha = JWE). O runner recebe `packages_token` no claim e exporta `XVPN_PACKAGES_TOKEN` — o `.xvpn-ci.sh` **não** interpola o token.

Maven (`settings.xml` + `pom.xml`):

```xml
<server><id>xgit</id><username>xgit</username><password>${env.XVPN_PACKAGES_TOKEN}</password></server>
```

```xml
<distributionManagement>
  <repository>
    <id>xgit</id>
    <url>https://xgit.corp.ihuull.com/api/packages/xcorp/hello-mvn/maven</url>
  </repository>
</distributionManagement>
```

`mvn deploy` faz PUT no layout Maven2 (`…/com/ihuull/hello-mvn/0.1.0/hello-mvn-0.1.0.jar`). SNAPSHOT (`0.1.0-SNAPSHOT`) é aceite. `maven-metadata.xml` e `.sha1`/`.md5` são gerados no GET.

NuGet: `dotnet nuget push *.nupkg --source https://xgit.corp.ihuull.com/api/packages/<org>/<slug>/nuget/index.json --api-key "$XVPN_PACKAGES_TOKEN"`.

RubyGems: `GEM_HOST_API_KEY="$XVPN_PACKAGES_TOKEN" gem push --host https://xgit.corp.ihuull.com/api/packages/<org>/<slug>/rubygems *.gem`.

## XMONITOR

Dashboard: `xmonitor.corp.ihuull.com` (JWE `aud=xmonitor`, VPN). Contrato do agente: [`runbooks/xmonitor-report.md`](./runbooks/xmonitor-report.md).

| Método | Path | Auth | Notas |
|---|---|---|---|
| GET | `/api/xmonitor/dashboard` | viewer+ | checks + nós + `critical_count` + `stale` |
| POST | `/api/xmonitor/refresh` | admin + `compute` | reexecuta probes |
| POST | `/api/xmonitor/report` | VPN + agent token | métricas do peer (load/disco/CPU/MEM/uptime/rede) |

## Container packages (registry.corp)

Imagens Docker publicadas em `registry.corp.ihuull.com` aparecem nas listagens com `kind: container` (catálogo `registry:2` + ACL do projecto):

| Método | Path | Notas |
|---|---|---|
| GET | `/api/xgit/packages` | merge Forge + containers visíveis |
| GET | `/api/projects/:org/:slug/packages` | idem, filtrado ao repo |

Pull: `docker pull registry.corp.ihuull.com/<org>/<slug>:<tag>`. Runbook: [`runbooks/container-registry.md`](./runbooks/container-registry.md).

## XCONTAINERS

Instâncias Docker com FQDN `https://<nome>.container.ihuull.com`. Área: [`areas/xcontainers.md`](./areas/xcontainers.md).

| Método | Path | Auth | Notas |
|---|---|---|---|
| GET | `/api/xcontainers` | sessão | lista (`?scope=all` admin/viewer) |
| POST | `/api/xcontainers` | sessão | create; body opcional `env` |
| GET | `/api/xcontainers/:name` | sessão | detalhe; `env` só se writer |
| PUT | `/api/xcontainers/:name/env` | writer | `{ env, mem_limit? }` — reinicia com `-e`, rede `xvpn-apps`, `host.docker.internal` |
| POST | `/api/xcontainers/:name/deploy` | writer | `static`\|`image`; `env` opcional |

## Superfícies que **não** são esta API

- Samba `10.66.66.1:445`. XDriver web só em `xdriver.corp` (mesmo `xvpn-server`). `xdriver.ihuull.com` não serve o Drive. Sem FileBrowser.
