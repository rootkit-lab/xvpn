# CLI `xg` — referência oficial

Cliente oficial do forge **XGIT** (`xgit.corp.ihuull.com`). Substitui `gh` para autenticação, repositório, pull requests, merge e Actions. Não usa GraphQL do GitHub.com.

Binário: origem canônica e **única** em **`rootkit-lab/x-cli`** (`cmd/xg`, épico [#183](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/183)). O espelho `server/cmd/xg` foi removido ([#184](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/184)); a CI usa o `xg` assado na imagem `registry.corp.ihuull.com/xcorp/xvpn:ci-*`. Instalar localmente: `server/deploy/install-xg.sh` (compila do clone do `x-cli`) → `~/.local/bin/xg`, ou `make -C labs/x-cli install`.

## Autenticação

```bash
xg auth login                              # XAUTH no browser → JWE em ~/.config/xg/token (0600)
xg auth login --token 'xvpn_…'             # ApiKey (plataforma e/ou forge se SA tiver forge_username)
xg auth login --token-file -               # lê token do stdin (JWE ou xvpn_…)
xg auth logout
xg auth status                             # não imprime token; ApiKey valida via GET /api/v1/me
```

| Exit | Significado |
|------|-------------|
| `0` | autenticado e provider acessível |
| `3` | sem token, sessão inválida ou provider indisponível |

Override de automação: `XGIT_TOKEN` (nunca commitado) — aceita JWE **ou** ApiKey `xvpn_…`. Base URL: `XGIT_URL` (default `https://xgit.corp.ihuull.com`).

**Service account no forge (#186):** SA criada com `forge_username` + key `scopes: ["forge","git"]` autentica comandos forge do `xg` e git Smart HTTP. Sem `forge_username` a key continua só em `/api/v1`. Runbook: [`docs/runbooks/forge-service-account.md`](../runbooks/forge-service-account.md).

## Remote Git único (política)

```text
origin  git@xgit.corp.ihuull.com:<org>/<slug>.git
```

Remova remotes `github` / `github.com`. O CLI resolve o repo assim:

1. `origin` se apontar para `xgit.corp*`
2. senão, qualquer remote `xgit.corp*`
3. senão, erro (não usa GitHub)

Override explícito: `--repo org/slug` em `pr` / `actions`.

## Repositório

```bash
xg repo list
xg repo view
xg repo view --repo org/slug
xg repo clone org/slug
xg repo create org/slug [--name T] [--private]
xg repo delete org/slug --yes
xg repo rename org/old-slug new-slug
```

`repo create` usa `POST /api/xgit/repos` (membro da org). `delete` e `rename` exigem maintainer+ no projeto (ou produto `forge`).

`repo view` (JSON) inclui, quando a API estiver atualizada:

| Campo | Conteúdo |
|-------|----------|
| `org` / `slug` / `full_name` | namespace e nome |
| `default_branch` | branch default |
| `html_url` | URL web |
| `api_url` | URL da API do projeto |
| `clone_url` | HTTPS |
| `git_remote` | SSH canônico |
| `resolved_remote` | remote local usado pelo CLI |

## Organizações

```bash
xg org list
xg org view xcorp
xg org create wiz --display-name "Wiz"
xg org delete my-org --yes
xg org member list rootkit-lab
xg org member add rootkit-lab alice --role member
xg org member remove rootkit-lab 42   # user_id numérico
```

Criar org exige produto `forge` ou papel viewer+ no painel. Apagar exige org vazia (sem repos) e `--yes` com confirmação no body.

## Issues

```bash
xg issue list [--state open|closed] [--label L] [--repo org/slug]
xg issue search --query Q [--state open|closed|all] [--limit N] [--repo org/slug]
xg issue view 12 [--repo org/slug]
xg issue create --title "bug: …" [--body B|--body-file F] [--labels a,b] [--assignee u,v] [--milestone N] [--image PATH]…
xg issue edit 12 [--title T] [--body B|--body-file F] [--labels a,b] [--assignee u,v] [--milestone N] [--state open|closed] [--image PATH]…
xg issue close 12
xg issue delete 12 --yes [--repo org/slug]   # hard-delete (maintainer/forge; irreversível)
xg issue comments 12 [--repo org/slug]   # thread (inclui agent_label)
xg issue comment 12 [--body "reproduzido"] [--cursor] [--model NAME] [--image PATH]…
```

Body da issue e comentários: até **65 536 runes** (API forge). Preferir `--body-file` para templates longos.

`--image PATH` (repetível): faz upload multipart (`png`/`jpeg`/`webp`/`gif`, ≤8 MiB, máx. 10/issue) e injeta `![nome](/api/projects/…/attachments/id)` no body ou comentário.

**Agente Cursor na issue:** `--cursor` → `agent_label` `Cursor (<modelo>)` (UI: via username). Antes de responder: `xg issue view` + `xg issue comments`. Skill: `xgit-issues`. Progresso de implementação na issue da branch → skill `tasks` (sem `--cursor` obrigatório).

## Discussions

Fórum por repo — **debate, Q&A, polls**. Não substituir issues (tracker) nem PRs (review).

```bash
xg discussion list [--state open|closed] [--category general|ideas|q-and-a|show-and-tell|poll] [--answered true|false] [--sort newest|oldest|top] [--repo org/slug]
xg discussion categories [--repo org/slug]
xg discussion search --query Q [--limit N] [--repo org/slug]
xg discussion view 3 [--repo org/slug]
xg discussion create --title "…" [--body B|--body-file F] [--category general] [--related-issue N] [--poll-options "A|B|C"] [--image PATH]…
xg discussion edit 3 [--title T] [--pinned true|false] [--locked true|false] [--related-issue N|0] [--state open|closed] [--image PATH]…
xg discussion close 3
xg discussion pin 3 [--unpin]
xg discussion lock 3 [--unlock]
xg discussion vote 3
xg discussion answer 3 --message-id ID    # Q&A: marcar resposta aceite
xg discussion poll-vote 3 --option-id ID
xg discussion comment 3 [--body B|--body-file F] [--cursor] [--model NAME] [--image PATH]…
```

**Agente Cursor (opinião/análise):** `--cursor` grava `agent_label` como `Cursor (<modelo>)` na UI (`via <username>`). Modelo: `--model` ou env `CURSOR_MODEL` / `CURSOR_AGENT_MODEL`. Regra: `.cursor/rules/xgit-discussions.mdc` · skill `xgit-discussions`.

**Quando usar:** brainstorm, dúvidas, decisões exploratórias, polls → `xg discussion`. Trabalho executável (board, milestone, PR) → `xg issue`.

## Labels

```bash
xg label list [--repo org/slug]
```

## Milestones

```bash
xg milestone list [--state open|closed] [--repo org/slug]
xg milestone create --title "2026-Q3" [--description D] [--due-on 2026-09-30]
xg milestone close 1
```

## Wiki

```bash
xg wiki list [--repo org/slug]
xg wiki view Home
xg wiki search --query Q [--limit N] [--repo org/slug]
xg wiki create Home --body-file README.md --message "wiki: Home"
xg wiki edit Guia --body "## …"
xg wiki delete Guia
```

## Projects (boards kanban)

```bash
xg project list [--repo org/slug]
xg project view 1
xg project create --title "Backlog" [--template kanban|board|table|bug|roadmap]
xg project delete 1 --yes
xg project item add 1 --issue 12 [--column "In Progress"]
xg project item move 1 42 --column Done
xg project item remove 1 42
```

Boards têm **workflows** built-in (paridade GitHub Projects, #113): issue aberta → Todo; assign ou push `feat/<N>-…` → In Progress; issue fechada / PR merged → Done. Aba Workflows no board; `PATCH .../work-projects/:n` com `{ "workflows": [...] }`. `xg project item add` continua válido (idempotente se auto-add já criou o cartão).

### Retry em 502/503/504

`xg project view` e `xg project item add|move|remove` fazem até **3 tentativas** com backoff
1s → 2s quando o forge/Nginx devolve Bad Gateway / Unavailable / Gateway Timeout (ou falha de rede).

- **stderr:** `xg: retry 2/3 PATCH /projects/... (backoff 1s)`
- **add** com `--issue N`: se a 1ª tentativa criou o card mas a resposta se perdeu (502 → 409 no retry),
  o CLI resolve o item existente e imprime o JSON (idempotente).
- Erros 4xx (excepto o caso acima) e 500 **não** são repetidos.
- Mensagem final se esgotar: `HTTP 502: … (após 3 tentativas)`

Scripts de agente (`update-issue.sh`) também envolvem `project view` / `item move` com retry shell.

## Pull requests

O CLI usa o repositório do diretório atual (remote XGIT). Flags Go aceitam `-title` e `--title`.

**`--base` omitido** → usa `default_branch` do projeto (`xg repo view`), como o `gh pr create` moderno. Não assume `main`.

```bash
# criar ( --head default = branch atual; --base = default_branch do repo )
xg pr create --title "feat(x): mensagem" --body "## Summary"
xg pr create --title "fix: ..." --body-file /tmp/body.md --head feat/x --base master

xg pr list --state open          # open|closed|merged|all
xg pr view 12
xg pr view 12 --jq .checks_status
xg pr view 12 --jq '.status + " " + (.checks_status // "")'
xg pr close 12
xg pr edit 12 --title "feat(x): …" --body "## Summary"
xg pr edit 12 --body-file /tmp/body.md
xg pr comment 12 --body "LGTM após o fix do CI"
xg pr comment 12 --cursor --model composer-2.5 --body-file /tmp/review.md
xg pr review 12 --state approve --body "LGTM"
xg pr review 12 --state request_changes --body "Falta corrigir testes"
xg pr reply 12 --to 34 --body "Corrigido no commit abc"
xg pr resolve 12 --review 34
xg pr unresolve 12 --review 34
xg pr reviews 12                 # conversation / reviews (inclui parent_id e resolved)

# squash + apagar branch (workflow padrão)
xg pr merge 12 --squash --delete-branch

# admin: força merge apesar de checks failed (maintainer/forge; auditado)
xg pr merge 12 --squash --admin --delete-branch
```

Reviews/comentários de PR: até **8000 runes**. Com `--cursor`, a UI mostra `Cursor (<modelo>)` via autor (igual discussions/issues). O job `cursor-review` publica findings com trecho + **Correção sugerida** (sem título markdown duplicado).

### JSON e shells (zsh `echo`)

O `xg` imprime JSON pretty-print com escapes `\n` em descriptions multilinha. Em **zsh**, o builtin `echo` interpreta esses escapes e **corrompe** o JSON — `json.loads` / `jq` falham com *Invalid control character*.

Mitigações (qualquer uma):

1. Preferir `printf '%s\n' "$json" | jq …` (nunca `echo "$json" | jq`)
2. `xg pr view N --jq '.checks_status'` (filtra sem re-parse no shell)
3. Wait-CI canónico: `xg actions list --mr N --watch` (não pollar `pr view` só para checks)

Não há encoding JSON que sobreviva ao `echo` do zsh e continue válido no pipe directo — use `printf` / `--jq` / pipe.

### Default branch (Settings)

Fonte de verdade por repositório (paridade GitHub):

1. Setting persistido (`PATCH /api/projects/:org/:slug` com `{"default_branch":"master"}` ou compat `PATCH /api/v3/repos/:owner/:repo`).
2. `git symbolic-ref HEAD` no bare.
3. Fallback heurístico `main` → `master` → primeira branch.

```bash
xg repo view | jq -r .default_branch
# UI: projeto → card Git → Default branch
# Compat: curl -X PATCH .../api/v3/repos/org/slug -d '{"default_branch":"master"}'
```

Ao mudar o default, o forge atualiza o HEAD do bare e garante a branch na lista de protegidas.

### Branch protection

Regras por **padrão de nome** (`main`, `master`, `release/*`) — não um literal global. Push direto exige `min_push_role`; merge via PR. Configurável no card Git / `PUT .../protected-branches`.

Campos úteis no JSON:

| Campo | Uso |
|-------|-----|
| `number` | número do PR |
| `html_url` / `url` | web / API |
| `headRefName` / `source_branch` | branch de origem |
| `baseRefName` / `target_branch` | branch destino |
| `status` | `open` \| `closed` \| `merged` |
| `can_merge` / `checks_block` | permissão e bloqueio de CI |
| `merge_method` | `merge` \| `squash` (após merge) |
| `admin_override` | `true` se checks foram ignorados |
| `deleted_branch` | branch apagada, se pedida |

Exemplo para scripts:

```bash
num=$(xg pr create --title "$TITLE" --body "$BODY" | jq -r .number)
status=$(xg pr view "$num" --jq .status)
# ou: printf '%s\n' "$(xg pr view "$num")" | jq -r .html_url
xg actions list --mr "$num" --watch
```

### Exit codes (PR / merge)

| Exit | Caso |
|------|------|
| `0` | ok |
| `2` | uso inválido / flags faltando |
| `3` | auth |
| `4` | PR inexistente |
| `5` | merge bloqueado (checks failed, conflito, PR fechado) — use `--admin` só com autorização humana |

## Actions / checks

Estados de job: `awaiting_approval`, `pending`, `running`, `success`, `failed`, `canceled`.

Checks de um PR são **obrigatórios para merge** quando o último job do workflow no SHA da head está `failed` (bloqueia com HTTP 409). Jobs só informativos não existem como classe separada hoje — todos os workflows do SHA entram no gate.

```bash
xg actions list
xg actions list --mr 12
xg actions list --mr 12 --watch                 # poll até terminal
xg actions list --mr 12 --watch --interval 5s --timeout 30m

xg actions view 42       # inclui html_url / log_url
xg actions log 42
xg actions run release-please
xg actions run release-client --input tag=xvpn-client-v0.1.7
xg actions run release-chat --input tag=xvpn-chat-v0.1.1 --ref main
xg actions cancel|approve|rerun 42
```

`approve` / `rerun` / `cancel` exigem permissão de maintainer (ou produto `forge`) conforme a API do projeto.

`xg actions run <workflow> [--input k=v ...] [--ref branch]` dispara `workflow_dispatch` no forge; os `inputs` chegam ao runner como `act --input`.

| Exit (`--watch`) | Significado |
|------------------|-------------|
| `0` | todos terminaram sem `failed` |
| `6` | algum job `failed` |
| `7` | timeout |

## Tags

```bash
xg tag create --name xvpn-chat-v0.1.5 --ref ddb064f [--repo xcorp/xvpn]
```

`--ref` default: `default_branch` do projeto.

## Releases (forge)

Publicar assets de `release-client` / `release-chat` usa **`xg release`**, não `gh`. O subset REST `/api/v3` (`gh release upload`) permanece para compat Octokit/release-please; humanos e CI de publish usam o CLI nativo.

```bash
xg release view xvpn-client-v0.1.7 [--repo xcorp/xvpn]
xg release create --tag xvpn-client-v0.1.7 --title "xvpn-client-v0.1.7" \
  --notes "Release notes" [--target main] [--repo xcorp/xvpn]
xg release upload [--repo xcorp/xvpn] [--clobber] xvpn-client-v0.1.7 dist/*.deb
```

Autenticação: `XGIT_TOKEN` ou `~/.config/xg/token`. Upload usa `POST /api/v3/repos/:org/:slug/releases/:id/assets` por baixo (upsert por nome).

## Merge admin / forçado

```bash
xg pr merge <n> --squash --admin --delete-branch
```

- Flag: `--admin` (body API `{"admin":true}`).
- Quem pode: produto `forge` ou role `maintainer+` no projeto.
- Efeito: ignora `Checks failed — merge is blocked`.
- Auditoria: `project.pr.merge.admin`; resposta JSON `admin_override: true`; stderr do CLI avisa.
- Use **somente** com autorização humana explícita.

## Compatibilidade com Git

Recomendado:

```bash
git push -u origin <branch>
git pull --ff-only
```

Equivalentes (delegam ao `git`, preservam exit code, sem prompt extra do `xg`):

```bash
xg push -u origin <branch>
xg pull --ff-only
```

## Workflow completo (sem `gh`)

```bash
git checkout -b feat/exemplo
# ... commits ...
git push -u origin HEAD

xg pr create --title "feat(x): exemplo" --body "## Summary\n- ..."
# anote .number

xg actions list --mr <n> --watch
xg pr merge <n> --squash --delete-branch

git checkout "$(xg repo view | jq -r .default_branch)" && git pull --ff-only
git branch -D feat/exemplo   # se ainda existir localmente
```

## Instalação e self-update

Origem do binário: clone **`rootkit-lab/x-cli`** (`cmd/xg`).

```bash
# preferido após mudar porcelain / CLI
xg self-update              # git pull --ff-only no clone + rebuild → ~/.local/bin
xg self-update --check      # só avisa se o binário está atrás do HEAD
make -C labs/x-cli install  # equivalente local
# ou: server/deploy/install-xg.sh (a partir do monorepo xvpn)
```

Env: `XCLI_DIR` (path do clone), `XG_INSTALL_DIR` (default `~/.local/bin`).
CI com `XGIT_TOKEN` continua em `ci-self-update-xg.sh` (repo xvpn) — separado deste comando.

## MCP `x-cli` (gateway)

Forge + workspace num único connector stdio (`python3 -m xc_mcp` no repo `rootkit-lab/x-cli`).

- Cursor: entry `x-cli` (ou legado `xc`) em `~/.cursor/mcp.json` com `PYTHONPATH` = clone do x-cli e `XC_BIN` = `~/.local/bin/xc` (alias `x-cli`).
- Tools forge passam por `x-cli xg` → binário `xg` (nunca um MCP `xg` separado).
- Porcelain MCP: `tarefa_buscar` / `tarefa_nova` / `tarefa_branch` / `entregar` (cwd: arg → `XC_CWD` → `XC_WORKSPACE` → process cwd).
- Pré-requisito: VPN + `xg auth`.
- Docs: `rootkit-lab/x-cli` `README.md` · `AGENTS.md`.

## Porcelain (fluxo ágil — discussion-first, gated)

Casca de julgamento pt-BR sobre o `xg`. Para feature/mudança relevante, valida em discussion antes da issue; trivial (`docs`/`chore`/`fix` 1 ficheiro) pula direto. Skills: `tarefa` / `xgit-discussions` / `entregar`.

```bash
# dedup em issues (abertas+fechadas) E discussions
xg tarefa buscar "<termos>" [--limit N] [--no-discussions] [--repo org/slug]
#   saída: { "issues": {…}, "discussions": {…} }

# estágio de validação (discussion): parecer do bot Cursor + poll
xg tarefa discutir nova --title T (--parecer B | --parecer-file F) \
  [--body B | --body-file F] [--poll "A|B|C"] [--category C] [--model M] [--repo org/slug]
xg tarefa discutir parecer <n> (--parecer B | --parecer-file F) [--model M] [--repo org/slug]
#   --poll força a categoria poll no forge; --parecer grava agent_label Cursor (<modelo>)

# criar issue a partir da validação (liga a discussion + parecer inline p/ iniciar o PR)
xg tarefa nova "<tipo>: resumo" (--objetivo … | --body-file F) \
  [--label L] [--milestone N] [--from-discussion N] [--parecer B | --parecer-file F] [--model M] [--repo org/slug]

# branch + guarda-rails opcionais
xg tarefa branch <tipo>/<slug>
xg tarefa init [--issue N] [--faixa rapida|normal|cuidadosa] [--criterio …]

# entrega: push + PR + CI + squash-merge + resultado na issue + close + sync
xg entregar "<tipo>(<escopo>): título" ["corpo com Closes #N"] \
  [--resultado B | --resultado-file F] [--admin] [--no-close]
xg entregar --pr N [--resultado-file F] [--admin] [--no-close]
```

Milestone agrupa o trabalho; a tag/release sai do `release-please` (Conventional Commits), não do fecho do milestone.

## Skills do monorepo

- `ship-pr` → `xg pr create`
- `land-pr` → `xg actions list --mr … --watch` + `xg pr merge --squash --delete-branch`
