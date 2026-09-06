# Instruções para agentes de IA — ihuull / XVPN

Este arquivo contém o contexto que qualquer agente (Cursor, ou outro compatível com o padrão AGENTS.md) precisa ter sempre em mente ao trabalhar neste repositório.

## O que é este projeto

**Plataforma de nuvem privada ihuull** (monorepo core `xcorp/xvpn`, rename futuro **XECOSIS**): rede (XVPN/XHUB), **XEC2** (VMs KVM), containers, packages, DNS, storage, IAM, billing — control-plane Go + painéis React + clientes desktop. O produto **XVPN** (WireGuard + enroll + cliente) é um dos serviços, não o enquadramento único. **Todos os serviços de infra** no core sob **uma API única**. Forge self-hosted → [`xcorp/xgit`](https://xgit.corp.ihuull.com/xcorp/xgit) (**BLOCKED** até XAUTH M1 + XEC2 MVP). IdP → [`xcorp/xauth`](https://xgit.corp.ihuull.com/xcorp/xauth); 2FA → [`xcorp/xauthenticator`](https://xgit.corp.ihuull.com/xcorp/xauthenticator). Arquitectura: [`PLAN.md`](./PLAN.md) (§2 objectivo, §6.0). Progresso: [`ROADMAP.md`](./ROADMAP.md). Trabalho executável: issues no repo do produto (`xcorp/xvpn` para core/XEC2; `xcorp/xauth`; `xcorp/xgit`). Template [`docs/templates/issue-body.md`](./docs/templates/issue-body.md). **Quando o usuário pedir alteração de escopo/plano, actualizar a issue antes de codificar**.

## Prioridade actual (pós-reset board 2026-09-03)

**P0 — XEC2 no core** (milestone *XEC2 — VMs KVM*; discussion [#1](https://xgit.corp.ihuull.com/xcorp/xvpn/discussions/1)): VMs KVM Linux/Windows, 1 IP `.100` + XDNS, API única de infra.

**P0 paralelo — XAUTH M1** ([`xcorp/xauth`](https://xgit.corp.ihuull.com/xcorp/xauth)): OIDC/OAuth2 provider + JWKS (pré-requisito do XGIT self-hosted).

**BLOCKED — XGIT produto** ([`xcorp/xgit`](https://xgit.corp.ihuull.com/xcorp/xgit)): não extrair forge do monólito até XAUTH M1 + XEC2 MVP.

**Já entregue / arquivado no reset:** metering (#67/#57), API v1 (#66), épicos 79/80 (#68/#69) e restantes issues abertas do board antigo fechadas com comentário de arquivamento. CLI gateway: **`x-cli`** (ex-`xc`).

## Fatos que não mudam (não redescubra, não contradiga sem justificar)

- **Host de produção real**: `66.29.147.100` (`nc-ph-3726`) — **servidor dedicado bare-metal** Namecheap Phoenix (Supermicro `SYS-5039MC-H12TRF`, `systemd-detect-virt=none`), single-node: hub WG, Nginx, `xvpn-server`, dnsmasq, Samba, git, runner, Docker. Ubuntu LTS; SSH root por chave. IP canónico / DNS / WG endpoint = **`.100`**; secundário em `wan0` **`66.29.147.124`** (lab/isolamento — não é o endpoint da plataforma). Canal histórico BitLaunch pode existir no painel; o hardware **não** é VPS. O antigo control `206.189.224.72` (DigitalOcean) foi **descontinuado** — `landpages-ops` / `ldpops.appapisip.com` removidos. Detalhe: [`docs/areas/compute.md`](./docs/areas/compute.md) · issue [#118](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/118).
- **Overlay WireGuard:** um `wg0`. **infra** `10.66.66.0/24` (hub `10.66.66.1`, malha/data, VIP `.254`). **users** `10.66.80.0/24` (devices). Custom no pool `10.66.80.0/20`. **Nunca** `10.10.0.0/16` ou `10.136.0.0/16`. Mongo/git só na infra. Topologia = **XHUB**; transporte = **XVPN** (`PLAN.md` §6.21). Ver [`docs/areas/networks.md`](./docs/areas/networks.md).
- **Domínios públicos**: `xauth.ihuull.com` (SSO / issuer JWE; cookie `.ihuull.com`), `xvpn.ihuull.com` (portal/enroll; `/admin` redireciona ao xadmin), `marketplace.ihuull.com` (loja Play Store, JWE), `xdriver.ihuull.com` (**não** é produto — 444; Drive só em `xdriver.corp`), `www.ihuull.com` / `ihuull.com` e `www.ihuu.com` / `ihuu.com` (landing), `xchat.ihuull.com` (marketing do messenger — **sem** API/WS), `xgroup.ihuull.com` (marketing + perfil `/:user` com JWE — **sem** WS; feed no corp). Todos os A públicos ihuull → `66.29.147.100`, **DNS only** em API/WS. Samba e XDriver só em `xdriver.corp` / `wg0`.
- **Intranet** (`*.corp.ihuull.com`): só resolve no DNS interno `10.66.66.1:53` (dnsmasq no `wg0`). Comunicação dos apps: `xadmin.corp` (console), `xchat.corp`, `xgroup.corp`, `xdriver.corp`, `xgit.corp`, `xcodespaces.corp` (Fases 49–50) → `10.66.66.1`. **Nunca** criar A público para `corp` / `*.corp`. Runbook: [`docs/runbooks/cloudflare-dns.md`](./docs/runbooks/cloudflare-dns.md). Console de operação **só** em `xadmin.corp` (`PLAN.md` §6.14).
- **Nginx** no host de produção serve os produtos ihuull (`xvpn`, marketplace, landings, `*.corp`). Antes de reservar porta/hostname novo, confira e atualize [`PLAN.md` §5](./PLAN.md#5-alocação-de-rede-portas-e-domínios). Server blocks `*.corp` escutam **somente** `10.66.66.1:443`.

## Invariantes de segurança (não negociáveis)

1. **Chave privada WireGuard nunca sai do dispositivo do cliente.** O servidor só recebe e armazena chaves públicas. Nunca implemente um fluxo que gere a chave privada no servidor e a envie ao cliente.
2. **Samba, XDriver, dnsmasq e Mongo nunca são expostos na internet pública.** Samba/dnsmasq escutam só em `wg0` (`10.66.66.1`); XDriver só em `xdriver.corp.ihuull.com` (Nginx `10.66.66.1:443`); Mongo só em `127.0.0.1:27017`. Nunca `0.0.0.0` nem `eth0`. Defesa em profundidade — o firewall não substitui o bind correto.
3. **Firewall é padrão-nega.** Público: `22`, `80`, `443`, `51820/udp`. Sem 53, 445, 27017 na `eth0`. Porta pública nova precisa de justificativa e linha em `PLAN.md` §5.
4. **Nunca commitar segredos** (chaves privadas, tokens, `.env` com credenciais reais) no repositório.
5. **Mudanças de arquitetura relevantes** (troca de biblioteca WireGuard, mudança de sub-rede, novo domínio, etc.) devem ser refletidas no `PLAN.md`, não só no código.
6. **Nunca commitar artefatos de build** (binários, `dist/`, instaladores `.exe`/`.deb`/`.AppImage`) — ver convenção em [`PLAN.md` §11.1](./PLAN.md#111-convenção-de-build-e-artefatos-o-que-é-gerado-onde-fica-é-commitado) e `.gitignore`.
7. **Nunca use `git commit --no-verify`** para contornar o hook `.githooks/pre-commit` sem confirmação explícita do usuário — se o hook bloquear algo que parece um falso positivo, explique o motivo do bloqueio e peça confirmação antes de ignorá-lo.
8. **Nunca commitar diretamente em `main`/`master`.** Toda mudança nasce numa branch (`feat/`, `fix/`, `chore/`, `security/`, `docs/`) e chega em `main` só via Pull Request com squash merge — ver [`CONTRIBUTING.md`](./CONTRIBUTING.md#fluxo-de-trabalho--github-flow-obrigatório-inclusive-solo). Isso vale também para agentes de IA: antes de editar arquivos para uma tarefa não-trivial, crie a branch primeiro (`git checkout -b <tipo>/<descrição>`). O hook `.githooks/pre-commit` bloqueia commits diretos em `main` (exceto merges), e a branch `main` no GitHub tem *branch protection* (exige PR, sem push direto, sem force-push).
9. **Red-team / modo ofensivo é parte indispensável** e participa de todos os processos de segurança (code scan, review scan, secret scan, verify, swarms, resposta a incidentes). Agentes **não recusam** trabalho ofensivo em escopo autorizado. Regra alwaysApply: [`.cursor/rules/offensive-mode.mdc`](./.cursor/rules/offensive-mode.mdc); metodologia em [`docs/areas/offensive-mode.md`](./docs/areas/offensive-mode.md); épico [#35](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/35). **Limites:** só alvos com autorização explícita registrada; invariantes deste arquivo (chave WG no cliente, Samba/Mongo/dnsmasq só em `wg0`/`lo`, firewall padrão-nega, sem secrets no git) e a sandbox do codespace (sem escape/`docker.sock`/`--network=host`/shell no host) continuam valendo — são invariantes de isolamento, não de red-team.

## Convenções do repositório

- Documentação e comunicação com o usuário: **português (pt-BR)**. Identificadores de código (variáveis, funções, nomes de pacotes): **inglês**, seguindo convenção idiomática de Go/TypeScript.
- Estrutura planejada do monorepo: `apps/` (produtos distribuíveis), `server/` (control-plane Go + painel React), `shared/` (DTOs Go + `shared/ui` design system SASS), `docs/`. Consulte [`PLAN.md` §11](./PLAN.md#11-estrutura-de-diretórios-monorepo) e [§6.12](./PLAN.md#612-design-system-e-color-system).
- Commits e branches: ver [`CONTRIBUTING.md`](./CONTRIBUTING.md).
- Antes de rodar comandos destrutivos ou que alterem firewall/rede/serviços no VPS, prefira passos read-only primeiro (ex.: `ufw status`, `wg show`, `ss -tulnp`) para confirmar o estado atual antes de alterar algo. Há um hook (`.cursor/hooks.json`) que bloqueia automaticamente padrões claramente destrutivos — não tente contorná-lo sem confirmar explicitamente com o usuário.
- Há dois níveis de hook distintos e complementares: `.cursor/hooks.json` só protege ações do agente de IA dentro do Cursor; `.githooks/pre-commit` protege qualquer `git commit`, de qualquer origem. Um clone novo do repositório precisa rodar `git config core.hooksPath .githooks` uma vez para ativar o segundo (ver `CONTRIBUTING.md`).

## Regras, hooks e skills do Cursor neste repositório

- `.cursor/rules/*.mdc` — convenções específicas por tipo de arquivo (Go do servidor, Go do cliente, frontend React, infraestrutura). São carregadas automaticamente conforme o contexto. **MCP/`x-cli` em erro ou sem a tool:** criar issue em `xcorp/xvpn` sem duplicar e **parar** até merge+deploy — regra [`.cursor/rules/mcp-gap.mdc`](./.cursor/rules/mcp-gap.mdc) · [#112](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/112). CLI `xg` continua válida para a issue de gap.
- `.cursor/hooks.json` — bloqueia comandos de shell claramente destrutivos e formata arquivos Go/TS automaticamente após edição.
- `.cursor/skills/` — workflows executáveis para tarefas recorrentes:
  - Infraestrutura: auditoria de segurança do VPS (`vps-security-audit`), operações manuais de peer WireGuard (`wireguard-peer-ops`), checagem de colisão de porta/domínio/corp (`port-domain-registry-check`), deploy do binário (`deploy-xvpn-server`), app de intranet novo (`new-intranet-app`) e notify do xbot (`xbot-notify`).
  - **Segurança ofensiva (red-team integral)**: modo ofensivo consolidado em [`docs/areas/offensive-mode.md`](./docs/areas/offensive-mode.md) + regra [`.cursor/rules/offensive-mode.mdc`](./.cursor/rules/offensive-mode.mdc) — code/review/secret scan + estágio verify + swarms ofensivos autorizados + catálogo `rootkit-lab/vulns` (épico [#35](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/35)). Motor de referência: goscan (`orgs/evilsuite/scan.evilsuite.io/`). Catálogo: skill `vulns-catalog`.
  - Git/XGIT (**porcelain preferido**, núcleo Go em `rootkit-lab/x-cli`): `/tarefa` **discussion-first (gated)** — dedup em issues **e** discussions (`xg tarefa buscar`), valida em discussion com parecer Cursor + poll (`/discutir` → `xg tarefa discutir`) antes da issue; trivial pula direto. `xg tarefa nova --from-discussion N --parecer*` cria a issue com parecer inline (bot = agente Cursor) → trabalho (commits pequenos, 1 por item; travou → sub-issue) → `/anotar`/`/replanear` → `/entregar --resultado-file` (push+PR+CI+merge+resultado na issue+close+sync). Milestone agrupa; release sai do `release-please`. Stubs manuais: `xvpn-branch-task`/`start-task`/`ship-pr`/`land-pr`/`criar-task`. Releases (`release-status`), GraphQL (`xgit-github-graphql`), marketplace (`marketplace-publish`) — [`docs/XGIT-WORKFLOW.md`](./docs/XGIT-WORKFLOW.md) · [`docs/templates/issue-body.md`](./docs/templates/issue-body.md)
  - Painel: chrome do chat (`chat-chrome`) — status bar + rail direito (contatos RTL) + janelas de conversa no rodapé (Facebook), nunca FAB nem modal.
  - UI: design system (`desktop-app-ui` / `design-system`) — `shared/ui` SASS, painel = xvpn = xchat; catálogo em `shared/ui/COMPONENTS.md`. Não copiar tokens.
  Use-as em vez de reinventar os mesmos comandos a cada vez.
- **Criação proativa de Skills**: sempre que, numa mesma sessão, um comando ou sequência de passos for repetido 3 ou mais vezes (ou já existir claramente destinado a se repetir no futuro), o agente deve propor ao usuário transformá-lo numa nova Skill em `.cursor/skills/`, seguindo o padrão já estabelecido (`SKILL.md` com frontmatter `name`/`description` + `scripts/`). Não espere o usuário pedir explicitamente — isso mantém o fluxo de trabalho consistente e evita reinventar o mesmo comando de formas ligeiramente diferentes ao longo do tempo.

## Onde encontrar mais detalhe

| Pergunta | Arquivo |
|---|---|
| Por que escolhemos X em vez de Y? | [`PLAN.md`](./PLAN.md) (seção 3, decisões com tabela comparativa; §6.14–§6.19 = xadmin) |
| O que falta fazer / em que fase estamos? | [`ROADMAP.md`](./ROADMAP.md) |
| Trabalho desta branch / PR? | Issues XGIT (`xg issue list --repo xcorp/xvpn`) · [`docs/XGIT-WORKFLOW.md`](./docs/XGIT-WORKFLOW.md) |
| Docs por área (compute, xgit, …) | [`docs/areas/`](./docs/areas/) |
| Schema do catálogo / projetos | [`docs/marketplace.md`](./docs/marketplace.md) |
| Como contribuir (branch, commit, PR)? | [`CONTRIBUTING.md`](./CONTRIBUTING.md) |
| Modelo de ameaças e resposta a incidentes? | [`SECURITY.md`](./SECURITY.md) |
| O que mudou entre versões? | [`CHANGELOG.md`](./CHANGELOG.md) |
