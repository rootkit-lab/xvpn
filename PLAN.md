# ihuull — Plano da plataforma (monorepo `xcorp/xvpn`)

> **Plataforma de nuvem privada** (estilo AWS em hardware próprio): rede (XVPN/XHUB), compute, containers, forge, packages, DNS, storage, IAM e billing — monólito modular `xvpn-server` + clientes desktop. O produto **XVPN** (túnel WireGuard + enroll) é **um** dos serviços; não é mais o enquadramento do plano.
>
> **Estado atual (v0.8+):** single-node **dedicated** Namecheap Phoenix `66.29.147.100` (`nc-ph-3726`, bare metal — [#118](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/118)). Portal/enroll `https://xvpn.ihuull.com`. Console **xadmin** só em `xadmin.corp.ihuull.com`. XPORTAL `xportal.ihuull.com`. Marketplace `marketplace.ihuull.com`. Auth **só JWE** (`xauth.ihuull.com` — produto IdP em [`xcorp/xauth`](https://xgit.corp.ihuull.com/xcorp/xauth); 2FA em [`xcorp/xauthenticator`](https://xgit.corp.ihuull.com/xcorp/xauthenticator)). Tenancy `Client`/`Plan`/`Subscription` em produção (#48–#56). Fundação API v1 (#66) **entregue**.
>
> **Decisão 2026-09-03 (split de produtos):** todos os **serviços de infra** (XEC2, XCONTAINERS, managed DBs, DNS, …) ficam no **core** sob **uma API única**. **XEC2 MVP entregue no core** (milestone *XEC2 — VMs KVM*, PRs #176–#180: planos `ec2.nano`..`large`, quotas host `nc-ph-3726`, lifecycle HTTP, AMIs, SGs default-deny, XDNS attach, driver libvirt/KVM). IdP universal **XAUTH M1/M2/M3 entregue** (repo [`xcorp/xauth`](https://xgit.corp.ihuull.com/xcorp/xauth), PRs #1–#4: OIDC/JWKS rotacionável, auth code flow, federação LDAP/SAML, runbook migração JWE). Forge self-hosted → repo [`xcorp/xgit`](https://xgit.corp.ihuull.com/xcorp/xgit) (**DESBLOQUEADO**, PR #1 auth plugável). Rename futuro do monorepo: **XVPN → XECOSIS**. CLI gateway MCP: **`x-cli`** (ex-`xc`). Runbook DNS: [`docs/runbooks/cloudflare-dns.md`](./docs/runbooks/cloudflare-dns.md). API: [`docs/api.md`](./docs/api.md).

---

## 1. Diagnóstico do ambiente real (levantado via SSH em `206.189.224.72` — **apêndice histórico**)

> **Apêndice.** O control legado DigitalOcean (`206.189.224.72`) e o `landpages-ops` foram **descontinuados** após o cutover single-node (Fase 68). A produção é só o dedicated `66.29.147.100` (`nc-ph-3726`). Esta seção permanece como registro do levantamento inicial — **não** define objectivo nem escala actuais (ver §2).

Antes de desenhar qualquer arquitetura, inspecionei o servidor para não propor nada genérico ou que colida com o que já existe. Fatos relevantes:

| Item | Valor real observado | Impacto no plano |
|---|---|---|
| SO | **Ubuntu 26.04 LTS** (kernel `7.0.0-27-generic`) | Você mencionou 24.04 — o servidor na verdade está em 26.04. Não é problema (é mais novo), só registro o fato. Todo o plano abaixo é compatível com 26.04. |
| CPU/RAM/Disco | 4 vCPU, 7.8 GB RAM, 155 GB disco (2,6 GB usados) | Muito folgado para o volume de uso (uso pessoal, 1–3 dispositivos). Não há necessidade de dimensionar para escala agora. |
| WireGuard | Módulo de kernel **já presente** (`wireguard.ko.zst`, v1.0.0), só não carregado | Não precisamos compilar nada — é suporte nativo do kernel. |
| Redes já em uso | `eth0`: IP público `206.189.224.72/20` **+ `10.10.0.10/16`**; `eth1`: `10.136.0.14/16` (rede privada DigitalOcean/VPC) | **Não posso usar `10.10.0.0/24` para a VPN** (colide com rota já existente no `eth0`). Vou usar `10.66.66.0/24`, que está livre. |
| `ip_forward` | `0` (desativado) | Precisa ser habilitado para o servidor rotear/NAT o tráfego dos clientes. |
| Firewall (`ufw`) | Instalado, mas **inativo** | Precisamos configurar regras e ativar como parte do hardening. |
| SSH | `PermitRootLogin yes`; `PasswordAuthentication` **conflitante** entre `50-cloud-init.conf` (yes) e `60-cloudimg-settings.conf` (no) | Como o OpenSSH usa o *primeiro* valor encontrado e `50-*` é lido antes de `60-*`, na prática **login por senha pode ainda estar habilitado**, mesmo você achando que só a chave funciona. Vamos fechar isso explicitamente (ver §9). |
| Nginx / Docker / Samba / Go / Node | Nenhum instalado ainda | Ambiente limpo — vamos instalar tudo do zero, com controle total sobre versões. |
| **Outra aplicação em preparação** | `/opt/landpages-ops/landpages-ops-web` (binário Go, usuário de sistema dedicado `landpages-ops`), vai usar **Nginx** e domínio próprio `ldpops.appapisip.com` | **Decisão de arquitetura:** o Nginx será um **reverse proxy compartilhado** no servidor, com um *server block* por aplicação/domínio. O XVPN não pode assumir que é o único serviço HTTP da máquina. |
| **Domínios confirmados (DNS já verificado)** | Públicos: `xvpn.ihuull.com`, `marketplace.ihuull.com`, `www.ihuull.com` / `ihuull.com`, `ihuu.com` / `www.ihuu.com`, `xchat.ihuull.com` (marketing), `xgroup.ihuull.com` (marketing). `xdriver.ihuull.com` não é produto (Nginx 444). Intranet: `*.corp.ihuull.com` só no dnsmasq (`10.66.66.1`). `ldpops.appapisip.com` → landpages-ops. A públicos → `206.189.224.72`. | Server blocks Nginx + Certbot nos hostnames ihuull. Sem A público para `corp`. Arquivos só em `xdriver.corp` (API nativa, sem FileBrowser). |

Essa última linha muda uma decisão importante: eu ia sugerir **Caddy** (TLS automático, config mais simples) para o painel — mas como já vai existir Nginx no servidor para outra app, **vamos padronizar tudo em Nginx + Certbot**, para não ter dois reverse proxies brigando pelas portas 80/443. É a decisão tecnicamente mais correta dado o contexto real do servidor, mesmo custando um pouco mais de configuração manual de TLS.

---

## 2. Objectivo da plataforma

Construir e operar uma **nuvem privada multi-produto** (concorrente conceptual da AWS em escala própria), onde:

1. **Clientes** (`Client` + `ClientMember`) compram ou recebem um **plano** (`Plan`/`Subscription`) com entitlements (VPN, containers, Mongo, forge, …).
2. **Operadores** (`User.Role` + `User.Products`) gerem a plataforma no **xadmin** (back office + infra).
3. **Produtos** (XVPN, XHUB, XGIT, XCONTAINERS, Compute, DNS, XDRIVER, …) partilham o mesmo control-plane, IAM, DNS e rede overlay — sem reinventar auth/tenancy por app.
4. A superfície pública de máquina (CLI `xg`/`xa`, futuros SDK/Terraform) fala **API versionada**, não só o console humano.

**Funcionais (herdados do MVP VPN — ainda válidos como produto XVPN)**
1. Entrar numa rede privada com exit no hub; full-tunnel ou split conforme política.
2. Ficheiros via Samba + XDRIVER só no overlay.
3. Cliente desktop (Windows/Linux) enroll + connect com um clique.
4. Console de operação na intranet (`xadmin.corp`).

**Não funcionais (plataforma)**
- **Rápido / estável / seguro** no transporte: WireGuard em kernel quando possível; kill switch; systemd.
- **Isolamento de tenant:** rede `/26` por cliente + deny cross-cliente (já); runtime e storage por tenant (alvo — data plane separado).
- **API-first:** `/api/v1` estável, resource IDs opacos, service accounts — console e CLI são clientes da API.
- **Medição e cobrança:** `UsageRecord` → fatura; sem gateway na primeira leva, mas sem fatura inventada sem uso.
- **Confiabilidade vendável:** backup off-site, restore drill, status — single-node deixa de ser “aceitável por uso pessoal”.

### 2.1 Premissas revogadas (2026-08-29)

Estas frases estavam no plano original e **deixam de ser verdade**. Mantidas aqui para agentes não as reintroduzirem:

| Premissa antiga | Por que caiu |
|---|---|
| Escala: uso pessoal, 1–3 dispositivos | Tenancy multi-cliente (#48–#56); produto comercial / XPORTAL |
| “VPS ponto único de falha — aceitável para uso pessoal” (§10) | Cliente externo → risco contratual; precisa data plane + restore |
| “Exit node / ToS do provedor — risco baixo porque sou eu” (§10) | Exit partilhado com tenants → processo de abuso obrigatório |
| “A VPN é domínio de confiança única” (Samba guest / ttyd sem JWE) (§6.9) | Compatível com uso interno; **incompatível** com tenant não confiável |
| “Serviços no mesmo host — sem segundo VPS” como arquitectura (§6.16) | Control plane ≠ data plane passa a ser requisito para vender compute |

### 2.2 Premissas actuais

- Domínios ihuull / `*.corp` + TLS (Certbot / DNS-01) — mantidos.
- Monólito modular `xvpn-server` (§6.13) — **mantido** como **core** (rename futuro **XECOSIS**); produtos com ciclo próprio saem para repos dedicados (`xcorp/xauth`, `xcorp/xgit`).
- **API única de infra no core:** XEC2, XCONTAINERS, managed services (Mongo/Redis/…), DNS e metering partilham a mesma superfície `/api/v1` — não um API server por produto de infra.
- **XEC2 no core** (não repo próprio): VMs KVM Linux/Windows; 1 IP público `.100` + XDNS (público/vpn); discussion [#1](https://xgit.corp.ihuull.com/xcorp/xvpn/discussions/1).
- **XAUTH** = IdP OIDC (`xcorp/xauth`); **xauthenticator** = 2FA/TOTP (produto separado).
- **XGIT** = forge self-hosted (`xcorp/xgit`); runtime ainda no monólito até extração; bloqueado até XAUTH M1 + XEC2 MVP.
- Binário/cliente/helper privilegiado do XVPN — mantidos como produto de rede.
- Nginx multi-*server block* — mantido (`landpages-ops` descontinuado).
- Invariantes AGENTS.md (chave WG no cliente; Samba/Mongo/dnsmasq só overlay/`lo`; firewall padrão-nega; sem secrets no Git) — **não negociáveis**.
- CLI gateway (MCP/código): binário **`x-cli`** (renomeado de `xc`); `xcontainer` / `xcorp` / `xc-*.corp` não são o binário.

---

## 3. Decisões de arquitetura (com análise comparativa)

### 3.1 Protocolo de VPN: WireGuard vs. alternativas

| Critério | **WireGuard** | OpenVPN | IPSec/IKEv2 | Tailscale/Netbird (mesh gerenciado) |
|---|---|---|---|---|
| Performance | Excelente (kernel-space, criptografia moderna Curve25519/ChaCha20) | Média (TLS overhead, geralmente userspace) | Boa, mas complexa | Boa (usa WireGuard por baixo) |
| Estabilidade em redes móveis/NAT | Muito boa (roaming nativo, UDP simples) | Razoável | Complicada (negociação IKE pesada) | Muito boa |
| Simplicidade de implementação em Go | Alta (`wgctrl-go`, `wireguard-go` mantidos pelo próprio projeto WireGuard) | Baixa (sem lib Go nativa boa, geralmente shell-out) | Muito baixa | N/A (é outro produto, não uma lib) |
| Superfície de ataque | Pequena (código enxuto, auditado) | Maior (OpenSSL, muitas opções) | Grande (histórico de CVEs) | Herda do WireGuard |
| Controle total / white-label | Total | Total | Total | **Não** — você usaria a infra deles |

**Decisão: WireGuard**, controlado via `wgctrl-go` (para o control-plane no servidor) e `wireguard-go` + `wintun` (para o motor embarcado no cliente desktop). É a escolha alinhada com "rápido, estável, seguro" e com o pedido explícito de construir seu próprio produto.

> **Nota honesta de especialista:** se seu objetivo fosse apenas "ter uma VPN funcionando o mais rápido possível", ferramentas prontas como **Headscale + Tailscale**, **Netbird** ou até **wg-easy** resolveriam 80% disso em horas, sem escrever uma linha de Go. Você está optando conscientemente por construir do zero — o que faz sentido se o objetivo inclui aprendizado, controle total do stack, ou transformar isso num produto próprio no futuro (o pedido de cliente com marca própria em Wails3 sugere isso). Só reforço essa alternativa aqui para que a escolha seja informada, não por desconhecimento.

### 3.2 Arquitetura do cliente desktop: onde fica o "motor" WireGuard?

| Abordagem | Prós | Contras |
|---|---|---|
| **A. Shell-out para `wg-quick`/WireGuard instalado no SO** | Rápido de implementar; usa binário oficial e testado | Depende de instalação externa (usuário precisa instalar WireGuard antes); no Linux exige `sudo` a cada comando (ruim para UX); no Windows exige o app oficial instalado |
| **B. Engine embarcada (`wireguard-go` + `wintun`) com processo GUI sem privilégio + helper privilegiado via IPC** | Zero dependência externa — um instalador só, self-contained; UX de um clique (usuário só faz elevação **uma vez**, na instalação do serviço); é o padrão usado por produtos reais (Tailscale, NordVPN, Mullvad, e o projeto de referência `wireguide`, que usa exatamente Go + Wails3 + `wireguard-go`) | Mais trabalho de engenharia inicial; precisa lidar com assinatura de driver/instalador no Windows (SmartScreen) |

**Decisão: Opção B**, conforme sua preferência por já construir a versão "produto completo". Arquitetura de separação de privilégios:

```mermaid
graph LR
    subgraph GUI["Processo GUI (sem privilégio) — Wails3 + React"]
        A1[Tela Conectar/Desconectar]
        A2[Login / Enrollment]
        A3[System tray]
        A4[Configurações]
    end
    subgraph Helper["Serviço Helper (privilegiado) — systemd (Linux) / Windows Service"]
        B1[wireguard-go + wgctrl-go]
        B2[TUN device: wintun (Win) / kernel wg (Linux)]
        B3[Rotas, DNS, Kill Switch nftables/WFP]
        B4[Monitor de reconexão]
    end
    GUI <-->|"IPC: JSON-RPC/gRPC via Unix Socket (Linux) ou Named Pipe (Windows)"| Helper
    Helper -->|"UDP 51820"| Server[(VPS xvpn-server)]
```

Isso resolve o maior problema de UX de VPNs "amadoras": o usuário não digita senha de admin toda vez que conecta — só uma vez, quando o instalador registra o serviço privilegiado.

### 3.3 Reverse proxy e TLS: Nginx (não Caddy)

Como definido em §1 (histórico), o Nginx é **reverse proxy compartilhado** com um *server block* por produto/domínio ihuull (`xvpn.conf`, `ihuull-landing.conf`, `xvpn-corp.conf`, …).
- Seu próprio certificado (via **Certbot**: HTTP-01 nos hostnames públicos, DNS-01 para `*.corp.ihuull.com`);
- Seu próprio backend em `127.0.0.1:<porta>` — **nunca exposto diretamente na internet**, só via proxy.

### 3.4 Compartilhamento de arquivos: Samba + XDriver nativo, ambos **restritos à VPN**

| Solução | Experiência | Segurança se mal configurado | Uso recomendado |
|---|---|---|---|
| **Samba (SMB3)** | Nativa — "mapear unidade de rede" no Windows, integra com Nautilus/Dolphin no Linux via GVFS | Historicamente alvo de exploits **se exposto à internet** | Diretórios de trabalho, edição de arquivos grandes, uso do dia a dia |
| **XDriver** (API + SPA no `xvpn-server`) | Interface web tipo Google Drive, upload/download pelo navegador, sem montar unidade | Baixo — só aceita `Host: xdriver.corp.ihuull.com` e o Nginx corp só escuta em `wg0` | Acesso rápido/pontual já dentro do túnel |

**Decisão crítica de segurança:** diferente do painel de administração (que **precisa** ser público, senão você não consegue nem se cadastrar/enrolar um dispositivo antes de ter VPN), o compartilhamento de arquivos **não tem esse problema de ovo-e-galinha** — então ele fica **inacessível pela internet pública**, só respondendo na interface `wg0` (IP `10.66.66.1`):

- Samba: `smb.conf` com `bind interfaces only = yes` + `interfaces = 10.66.66.1/24 127.0.0.1/8` — mesmo que o firewall falhe, o serviço fisicamente não aceita conexão vinda do `eth0`. Especificado por IP/CIDR, não pelo nome da interface (`wg0`): o Samba detecta interfaces automaticamente supondo broadcast/netmask convencionais, e `wg0` é ponto-a-ponto (sem broadcast) — com `interfaces = wg0 lo` o `smbd` sobe normal mas só fica escutando em `127.0.0.1`, achado ao validar a Fase 5 via túnel real (ver `ROADMAP.md`). Tunings de WAN (sem xattr DOS/EA, `strict sync = no`, SMB encrypt só se o cliente exigir): o tráfego já vai cifrado no WireGuard; o GVFS/COSMIC Files faz um GETINFO por arquivo e o RTT do túnel (~130 ms) é o que deixa a listagem lenta — ver `server/deploy/samba/smb.conf`.
- XDriver / **xdriver**: mesmo processo `xvpn-server` (`127.0.0.1:8080`). Hostname de intranet `https://xdriver.corp.ihuull.com` (cert `*.corp`, só `wg0`). `xdriver.ihuull.com` **não** serve o Drive (Nginx 444). A API `/api/driver/*` recusa qualquer outro `Host`. Sem FileBrowser. Samba continua em `wg0:445`.

Isso é defesa em profundidade: mesmo um erro de firewall não expõe seus arquivos ao mundo.

### 3.5 Geração de chaves: onde nasce a chave privada?

Ponto que muita implementação amadora erra: **a chave privada do WireGuard do cliente é gerada localmente, no próprio dispositivo, pelo helper privilegiado — nunca no servidor.** O cliente envia ao servidor apenas a **chave pública** durante o *enrollment*. Isso significa que, mesmo que o servidor seja comprometido, um invasor não consegue se passar por um cliente existente (só consegue ver quem tem acesso, não personificar).

### 3.6 Runtime do XCODESPACES: container isolado (não shell no host)

A Fase 49 entregou o equivalente ao **github.dev**: Monaco no browser sobre um *worktree* do forge, sem runtime. Isso não é o Codespaces do GitHub. Lá o Create provisiona um ambiente, **clona** o repositório, sobe o VS Code remoto e o terminal roda **dentro** desse ambiente — dá para `go test`, instalar toolchain, usar LSP e o Git do próprio VS Code.

Reabrir a decisão “sem VM/Docker/shell” da Fase 49 é consciente: o bloqueio certo era **bash no host de produção** (Fase 13 / §6.9), não “nunca haver um interpretador em lugar nenhum”. O VPS tem recursos folgados e já divide a máquina com Nginx, Mongo (futuro), Samba e containers — KVM por codespace é inviável. O análogo honesto do Codespaces neste hardware é **um container Docker por workspace**, com teto de concorrência e cgroup.

| Abordagem | Prós | Contras | Decisão |
|---|---|---|---|
| Monaco + worktree no host (Fase 49) | Sem Docker; superfície pequena; abre em segundos | Sem terminal, sem LSP real, sem `go test`/`npm`; Git só pela API | **Mantido** como editor rápido (tipo github.dev) |
| Shell/SSH no VPS (`bash` na 22 ou `docker exec` no host) | Simples | Viola §6.9; um `rm -rf` acerta produção | **Rejeitado** — invariante |
| VM KVM/QEMU por codespace | Isolamento forte | 8 GB RAM, 4 vCPU, disco compartilhado — inviável | **Rejeitado** |
| vscode.dev / tunnel Microsoft | Zero runtime nosso | Sai da intranet; depende de terceiro; tira o clone do `xgit.corp` | **Rejeitado** |
| Preview / Ports na internet (túnel Microsoft) | Familiar | Sai da intranet; não é `*.corp` | **Rejeitado** (Fase 56) |
| VIP `10.66.66.254` + DNAT `:*` para o IP docker0 | `demo-<nome>.corp:porta` na VPN | App precisa bind `0.0.0.0` | **Escolhido** (Fase 56) |
| DNAT em `10.66.66.1:*` | Um IP só | Rouba 53/443/445/8080 | **Rejeitado** |
| Fork GitHub / fork no forge | Cópia extra; PRs cruzados | Não é o fluxo ihuull; codespace não é contribuição a repo alheio | **Rejeitado** |
| Checkout direto do GitHub no VPS | Já existe o clone de CI | Mistura produção/GitHub com workspace do agente | **Rejeitado** |

**IDE remoto:** **openvscode-server** (VS Code OSS no browser — o mesmo motor do github.dev / Codespaces web) atrás do Nginx com JWE. **code-server** (Coder) é o fallback se o proxy WebSocket/path exigir. Não é o tunnel da Microsoft.

**O que o container pode e não pode:**

- Create = `git clone` de `<org>/<slug>` (smart HTTP em `xgit.corp`) **para um volume do container**. Não é worktree do bare; o bare em `/opt/xvpn/data/git/<org>/<slug>.git` continua intocado. **Nunca** abre o checkout do GitHub nem um fork — o origin é só `https://xgit.corp.ihuull.com/<org>/<slug>` (Fase 58). Sem URL plana `/<slug>`. Fork duplicaria o repo; o fluxo é GitHub Flow no **mesmo** `<org>/<slug>` (branch + PR).
- Terminal = PTY do VS Code **dentro** do container (usuário sem root). Não é SSH no VPS. Não é o console xterm do Compute (§6.16).
- Sem `--privileged`, sem `/var/run/docker.sock`, sem `--network=host`. Publish só `127.0.0.1:<porta>` (faixa em §5.3).
- O `xvpn-server` **não** fala com o Docker: helper privilegiado no padrão do `xvpn-user-provision` (`cs-create` / `cs-start` / `cs-stop` / `cs-rm`, JSON no stdin). Socket Unix do daemon, nunca TCP.
- Rede do container: **não** alcança Mongo `127.0.0.1:27017` (bind só loopback do host). Egress para clone/push = `10.66.66.1:443` (`xgit.corp`). Sem porta pública nova no ufw.
- Teto no VPS atual: **1 codespace em execução** (2 no máximo se a RAM livre permitir), ~1,5–2 GiB e 1 vCPU por container, disco do clone com quota, idle-stop (container para; volume fica).
- Token de clone: credencial de curta duração injetada no container (não a senha da conta; não JWE de humano em variável de ambiente logável).
- Guest/reporter: não criam codespace; read-only no editor rápido (Fase 49).

**DX do codespace (Fase 51).** A imagem nua do openvscode não é ambiente de desenvolvimento. O Docker **configura** o ambiente ao *buildar* `ihuull/codespace` e no `postCreate` — **não** montando `docker.sock` no container (isso continua proibido).

| Abordagem | Prós | Contras | Decisão |
|---|---|---|---|
| Imagem nua `gitpod/openvscode-server` | Menor | Sem Go/Node/LSP; tema default | **FROM** da `ihuull/codespace` |
| DinD / `docker.sock` no codespace | Compose “igual produção” | Viola §3.6; o container vira root no host | **Rejeitado** |
| `ihuull/codespace` + `.devcontainer` | Toolchain + extensões + settings no Create | Imagem maior; rebuild no VPS | **Escolhido** |
| GitHub Copilot oficial (VSIX Microsoft) | Familiar | Marketplace MS (openvscode usa Open VSX); login GitHub sai da intranet; token no volume | **Rejeitado** |
| Continue.dev / Cline no container | Rápido | Chrome de terceiro; chave no volume; não é produto ihuull | **Rejeitado** |
| Chat nativo OpenVSCode (CHAT / COPILOT EDITS) | Já vem no 1.98 | Chrome Microsoft; vazio sem Copilot; não lê skills/AGENTS.md | **Rejeitado** (Fase 52) |
| Extensão `ihuull.codespace` + proxy LLM no monólito | Chat nosso; GLM e outros; chave só no VPS; JWE `aud=xcodespaces` | Mais trabalho | **Escolhido** |
| Agente ihuull (skills, rules, tools no container) | Igual Cursor no codespace; tools só no clone | Loop e confirmação na extensão | **Escolhido** (Fase 52) |
| Composer `@` `#` `/` + terminal background + `xcs-analyze` | Contexto e jobs como no Cursor; mapa Go no clone | Analyzer extra na imagem | **Escolhido** (Fase 53) |
| Review/Stop + logs em `.cursor/agent` (ou `/tmp`) + `$term` | Chat leve; diffs do turno; Stop aborta o loop | Logs no volume do clone | **Escolhido** (Fase 54) |
| `python3` + `env` + wait no `run_terminal` | Scripts/JSON sem bash; o LLM vê o stdout | Timeout 120s | **Escolhido** (Fase 55) |
| MCP stdio no container (`think`/`memory`/`docs`) | Raciocínio, notas, docs allowlisted | Sem Mongo MCP; extra só `python3` + `.cursor/mcp/*.py` | **Escolhido** (Fase 55) |
| MCP remoto arbitrário / Mongo MCP | Paridade Cursor desktop | Mongo só `127.0.0.1` no host; stdio não allowlisted vira RCE | **Rejeitado** |
| Executar `.cursor/hooks.json` (`command` bash) no container | Paridade total com Cursor hooks | Viola §3.6 (bash arbitrário no agente) | **Rejeitado** — só inspect + allowlist |
| Assistente no Settings do **xadmin** | Uma key para a org; write-only | Repo não escolhe provedor | **Escolhido** |
| ENVs no Settings do repo (XGIT) | App/testes no Create | Não carrega key de LLM | **Escolhido** (só app) |

Tema do workbench = tokens `$dark` de `shared/ui/scss/_color-system.scss` (não copiar cores à mão). O clone monta em `/home/workspace/project`; HOME do openvscode (`/home/workspace`) fica fora do Git — settings em Machine, não em `.vscode/` do repo. Extensões só Open VSX, bakeadas na imagem (Go, ESLint, Prettier, Markdown, YAML + as ihuull). O composer do agente aceita `@arquivo`, `#git`/`#docs`/`#pasta` e `/comando`. `run_terminal` faz **spawn** no PTY **XCODESPACES** (stdout ao vivo, `PYTHONUNBUFFERED=1`) — não espera o processo morrer para pintar o terminal. Flask/`app.py` não bloqueiam 120s. Sem `# agent:` nem argv cru no bash. `xcs-analyze` (Go, stdlib) mapeia módulos/packages/símbolos no clone e entra no context — o servidor **não** lê o workspace. O painel nativo CHAT/COPILOT EDITS **não** entra: a extensão desinstala Copilot/Continue/Cline se o usuário instalar e abre o chat ihuull à **direita** (`viewsContainers.secondarySideBar`; a imagem patcha o 1.98, que só vinha com `activitybar`/`panel`). O agente lê `AGENTS.md`, `.cursor/skills` e `.cursor/rules`; modos Agent/Ask/Debug/Plan e modelo vêm do proxy (`GET /models`, override por request na allowlist). O loop de tools roda no Node do container (path só no clone; write/term com confirmação; **Sempre** grava auto-apply só nas edições). *Generate commit* e completions passam pelo proxy (GLM / OpenAI-compatível / Anthropic). Provedor e key no Settings do xadmin; ENVs de app entram no container; key de LLM **não**. Stdout longo de `run_terminal`/`grep` vai para `.cursor/agent/` no clone (fallback `/tmp/xcs-agent`); o card mostra preview + path. O turno acumula um painel Review (ficheiros tocados, +/−) com **Stop** (`AbortController` + jobs). `$term` anexa stdout dos jobs. `.cursor/hooks.json` é listado no chrome — o `command` **não** corre (beforeShell = allowlist em `sandbox.js`). O `run_terminal` **espera** o comando (até 120s; `wait:false` só com background). `python3` na imagem; `env:{KEY:valor}` — `VAR=valor` no argv é recusado (não é shell). MCP stdio bakeados: think, memory, docs (`list_mcp` / `call_mcp`). Extra no clone: `.cursor/mcp.json` só `python3` + `.cursor/mcp/*.py`. Sem Mongo MCP. Detalhe no `ROADMAP.md` Fases 51–55.

---

## 4. Arquitetura geral

```mermaid
graph TB
    subgraph HOST["Dedicated Ubuntu — nc-ph-3726 / 66.29.147.100"]
        NG[Nginx :80/:443<br/>reverse proxy compartilhado]
        API[xvpn-server API<br/>Go — 127.0.0.1:8080]
        WEB[Painel Admin<br/>React+Tailwind+shadcn<br/>embutido no binário Go]
        WG[Interface wg0<br/>10.66.66.1/24<br/>wgctrl-go]
        SMB[Samba smbd<br/>bind: wg0 only]
        DB[(SQLite<br/>usuários/peers)]
        OTHER[produtos ihuull<br/>landings · marketplace]
        NG --> API
        NG --> OTHER
        API --> WG
        API --> DB
        API -.gera regras.-> SMB
    end
    Client1[Cliente Desktop<br/>Windows/Linux<br/>Wails3 + wireguard-go]
    Client1 -->|"1. HTTPS: login/enrollment"| NG
    Client1 -->|"2. WireGuard UDP 51820<br/>túnel estabelecido"| WG
    Client1 -->|"3. SMB/XDriver via túnel (10.66.66.1)"| SMB
    Client1 -->|"3. SMB/XDriver via túnel (10.66.66.1)"| API
    Client1 -->|"4. Internet (saindo com IP público do hub)"| Internet((Internet))
```

---

## 5. Alocação de rede, portas e domínios

Fonte da verdade de portas, hostnames e bind. Qualquer serviço novo no host de produção **entra nesta tabela antes** de ser configurado. Runbook Cloudflare (o que criar / o que **não** criar): [`docs/runbooks/cloudflare-dns.md`](./docs/runbooks/cloudflare-dns.md). Skill: `port-domain-registry-check`.

**IPs públicos no dedicated (`wan0`):** canónico **`66.29.147.100`** (DNS A, `XVPN_WG_ENDPOINT`, Nginx de plataforma). Secundário **`66.29.147.124`** — isolamento/lab (ex. guest KVM Windows); **não** apontar registos de produto nem o endpoint WG para `.124` sem decisão explícita em §5. Ver [`docs/areas/compute.md`](./docs/areas/compute.md).

**Dois planos de DNS, de propósito.** Hostnames públicos resolvem para `66.29.147.100` e saem da VPN (rota `/32` do cliente — §6.9). Comunicação de app no desktop resolve para `10.66.66.1` via DNS interno (`*.corp.ihuull.com`). Sem isso, HTTPS/WSS do chat “pelo domínio público” nunca entra no túnel.

Hostnames de produto: ihuull / ihuu / `*.corp`.

### 5.1 Hostnames públicos (internet)

| Recurso | Valor | Observação |
|---|---|---|
| Landing ihuull | `www.ihuull.com`, `ihuull.com` | A → `66.29.147.100`. Proxy Cloudflare: DNS only (ou laranja só se for HTML estático, sem API/WS) |
| Landing curta | `www.ihuu.com`, `ihuu.com` | Mesmo root Nginx da landing. Sem este A o hostname não existe |
| Portal / enroll / JWE | `xvpn.ihuull.com` | **DNS only** (laranja quebra WS longo). Backend `127.0.0.1:8080`. Home = portal de **produto** XVPN (status VPN, download, enroll). `/admin` **não** é o painel (Fase 35: redirect para `xadmin.corp`). `/my` redireciona para `/` (legado — conta do cliente migra para XPORTAL, #48/#51) |
| XPORTAL (cliente) | `xportal.ihuull.com` | **DNS only**. Mesmo backend `127.0.0.1:8080`. Portal do **cliente** (dashboard, produtos do plano, conta, faturas). JWE `aud=xportal`. Absorve home + `/my/*` + hub de apps. Sem porta nova no ufw. Compute/XEC2 serial console: preferir `xportal.corp.ihuull.com` com VPN (#201). Épico #48 · Fase 74 |
| Marketplace (Play Store) | `marketplace.ihuull.com` | **DNS only**. Mesmo backend `127.0.0.1:8080`. UI própria (vitrine + detalhe + instalar). JWE — download nunca anônimo. `/my/marketplace` redireciona para cá. Catálogo e ACL no **xadmin** (telas separadas). Schema: [`docs/marketplace.md`](./docs/marketplace.md) |
| XDriver | `xdriver.corp.ihuull.com` | Só VPN. Sem landing pública. `xdriver.ihuull.com` fecha a conexão (444). `/my/files` aponta para o corp |
| Marketing xchat | `xchat.ihuull.com` | Landing “conecte a VPN / abra o app”. **Não** é o WebSocket nem a API do messenger |
| Marketing xgroup | `xgroup.ihuull.com` | Landing + perfil amigável `/:username` (JWE). **Sem WS.** Feed/explorar/grupos continuam em `xgroup.corp` / `/social`. Nginx: `server/deploy/nginx/xgroup.conf` |
| SSO | `xauth.ihuull.com` | **DNS only**. A → `66.29.147.100`. Backend `127.0.0.1:8080`. Login único; cookie `Domain=.ihuull.com` (Secure, HttpOnly, SameSite=Lax). Sem WS. Nginx: `server/deploy/nginx/xauth.conf`. Enroll continua em `xvpn.ihuull.com` |
| XCONTAINERS (público) | `*.container.ihuull.com` | **DNS only**. A wildcard `*.container` → `66.29.147.100`. Cert DNS-01 `*.container.ihuull.com`. Nginx SNI → `127.0.0.1:20000–20095` (primary `:80` + extras `nome-PORT`). Sem porta no ufw. Fase 72 |

**Não criar** A/AAAA públicos para `corp.ihuull.com`, `*.corp.ihuull.com`, `xchat.corp`, `xgroup.corp`, `xdriver.corp`, `xgit.corp`, `xcodespaces.corp`, `xmonitor.corp`, `xcontainers.corp`, `xportal.corp`, `cs-*.corp`, `demo-*.corp`. Wildcard `*.ihuull.com` casa `corp.ihuull.com` (um rótulo) — se o wildcard A existir, crie `corp` **sem** A (TXT `intranet-only`) para o nome não resolver fora do túnel. Wildcard **não** cobre `xchat.corp.ihuull.com` (dois rótulos). `nome.container.ihuull.com` **não** casa `*.ihuull.com` — precisa `A *.container`. `cs-<id>.corp.ihuull.com` casa o cert `*.corp.ihuull.com`; **não** usar `<id>.xcodespaces.corp.ihuull.com` (dois rótulos — o wildcard `*.corp` não cobre).

### 5.2 Hostnames de intranet (`*.corp` — só com VPN)

Resolvem **somente** no DNS interno (`10.66.66.1:53`). Nginx: `listen 10.66.66.1:443 ssl` + `allow 10.66.66.0/24; allow 10.66.80.0/20; deny all;`. Cert `*.corp.ihuull.com` via **DNS-01** (não precisa de A público).

| Recurso | Hostname | Backend | Observação |
|---|---|---|---|
| Apex corp | `corp.ihuull.com` | `10.66.66.1:443` | Índice da intranet. `/admin` → `xadmin.corp` |
| xadmin (console) | `xadmin.corp.ihuull.com` | `127.0.0.1:8080` (`/admin/*`) | Painel geral: **infra** + **back office** (Clientes, Planos, Billing) + IAM. **Só VPN.** JWE `aud=xadmin`. Sem A público. §6.14 · #48 |
| xgit (forge) | `xgit.corp.ihuull.com` | `127.0.0.1:8080` (smart HTTP git + packages) | Repos `<org>/<slug>` (Fase 58). Packages em `/api/packages/:org/:slug/{npm,pypi,maven,nuget,rubygems,generic}` (45.1–45.3 + 59). Container registry = `registry.corp` (60). Blobs em `/opt/xvpn/data/packages`. **Só VPN** (`RequirePackagesHost`). Sem A público. Sem URL plana `/<slug>`. Fase 40 + 58 |
| registry (containers) | `registry.corp.ihuull.com` | `127.0.0.1:5000` (`registry:2`) via Nginx `10.66.66.1:443` | Hostname de protocolo (sem app desktop, sem `aud` marketplace). Auth JWE → `/api/registry/token`. Scope `repository:<org>/<slug>:pull\|push`. **Só VPN.** Sem A público. Sem ufw. Sem `docker.sock` no codespace. Fase 60 |
| pages (estático) | `pages.corp.ihuull.com` | disco `/opt/xvpn/data/pages` via Nginx `10.66.66.1:443` (ou `127.0.0.1:8080`) | Path `/<org>/<slug>/`. **Não** `<org>.pages.corp` (dois rótulos). Só VPN. Sem A público. Sem ufw. Fase 61 |
| xcodespaces (IDE) | `xcodespaces.corp.ihuull.com` | `127.0.0.1:8080` (`/api/xcodespaces/*` + SPA) | Catálogo + editor rápido (Monaco, Fase 49). **Só VPN.** Sem A público. Sem landing pública |
| xmonitor (ops) | `xmonitor.corp.ihuull.com` | `127.0.0.1:8080` (`/api/xmonitor/*` + SPA) | Dashboard de saúde da malha (HTTP corp, WG, registry/git no data). JWE `aud=xmonitor`. **Só VPN.** viewer+ na UI. Fase 67.5 |
| xportal (cliente VPN) | `xportal.corp.ihuull.com` | `127.0.0.1:8080` (XPORTAL SPA + `/api/me/*`) | Mesmo produto que `xportal.ihuull.com`; host corp para XEC2 serial WS (#201). JWE `aud=xportal`. **Só VPN.** Sem A público |
| xcontainers (console) | `xcontainers.corp.ihuull.com` | `127.0.0.1:8080` (API `/api/xcontainers/*`; UI também em xadmin) | Catálogo ops. **Só VPN.** Produto `containers`. Sem A público. Fase 72 |
| codespace VS Code | `cs-<id>.corp.ihuull.com` | `127.0.0.1:19000–19007` (openvscode-server no container) | Um host por codespace em execução. Catch-all `*.corp` + cert `*.corp.ihuull.com`. **Só VPN.** Sem A público. Fase 50 |
| codespace demo / ports | `demo-<nome>.corp.ihuull.com` | VIP `10.66.66.254` no `wg0` → DNAT para o IP docker0 do container (`:*` TCP/UDP) | Um rótulo (cert `*.corp`). **Não** `demo.cs-<id>.corp` (dois rótulos). Só origem `10.66.66.0/24`. Sem A público. Sem ufw. O botão Ports da Microsoft **não** entra (túnel internet). Fase 56 |
| xchat (API + WS) | `xchat.corp.ihuull.com` | `127.0.0.1:8080` (`/api/ws`, `/api/social/*`) | Messenger em `/` e `/social/messages`. **Sem `/admin`.** DNS canônico: dnsmasq `10.66.66.1:53`. Client: split-horizon + `/etc/hosts` |
| xgroup (rede social) | `xgroup.corp.ihuull.com` | `127.0.0.1:8080` (`/social`, `/api/social/*`) | Feed/grupos. Mensagens → `xchat.corp`. **Sem `/admin`.** |
| xdriver (arquivos) | `xdriver.corp.ihuull.com` | `127.0.0.1:8080` (`/api/driver/*`) | Drive nativo; `Host` obrigatório. **Sem `/admin`.** Samba continua `wg0:445` |

### 5.3 Portas, binds e disco

| Recurso | Valor | Observação |
|---|---|---|
| Overlay **infra** | `10.66.66.0/24` | Hub `10.66.66.1`; malha/data/runners; **`.254` VIP codespace**. Kind `infra`. Sem exit/NAT. Não apagável |
| Overlay **users** | `10.66.80.0/24` | Device enroll legado. Kind `users`, `exit=true`. Não apagável. Sem peer de usuário em `10.66.66.x`. Clientes comerciais → rede **/26** dedicada (abaixo) |
| Pool custom / **cliente** | `10.66.80.0/20` | `/24`–`/28` em `10.66.81.0`–`10.66.95.192`. **Tenancy (#48/#50):** uma `OverlayNetwork` **/26 por cliente** (~60 fatias); deny cross-cliente; `infra → cliente` liberado para ops. Sem overlap, sem `10.10`/`10.136`. UI `/admin/networks` — ownership **XHUB** (§6.21), escopo IAM `hub` |
| Listen WG | um `wg0` | Porta `51820/udp`. Sem `wg1`. FORWARD default-deny entre CIDRs; seed `users`→`infra` 443/53 + Samba 445. **Redes de cliente: sem regra 445** (Samba/XDriver só users/infra legadas — #48/#56). Sem 27017 |
| ~~`10.10.0.0/24`~~ | **Evitar** | Já roteada no `eth0` |
| ~~`10.136.0.0/16`~~ | **Evitar** | Já usada pelo `eth1` (VPC DigitalOcean) |
| Porta WireGuard | `51820/udp` | Público — único ponto de entrada da VPN |
| Painel/API (loopback) | `127.0.0.1:8080` → `https://xvpn.ihuull.com` | Nunca exposto direto |
| API no túnel (Fase 14) | `10.66.66.1:8080` | Mesma porta, outra interface. Bind só `wg0`. `/api/me` exige `RemoteIP()` em qualquer CIDR overlay |
| Samba (SMB) | `10.66.66.1:445` | Bind **somente** `wg0`. `nmbd`/139 desabilitado |
| ~~FileBrowser / :8081~~ | **retirado** | XDriver nativo no `xvpn-server`. Porta 8081 livre — não reusar sem linha nova |
| Marketplace (blobs) | Disco `/opt/xvpn/data/marketplace/` · download via `127.0.0.1:8080` em `marketplace.ihuull.com` (e xadmin) | Sem porta nova. JWE. Nunca anônimo na internet |
| Container registry | Disco `/opt/xvpn/data/registry` · `registry:2` em `127.0.0.1:5000` · `registry.corp` | Sem porta no ufw. Sem `0.0.0.0`. Fase 60 |
| XGIT Pages | Disco `/opt/xvpn/data/pages/<org>/<slug>/` · `pages.corp` | Estático na malha. Sem porta no ufw. Fase 61 |
| Forge (git bare) | Disco `/opt/xvpn/data/git/` · smart HTTP em `xgit.corp` | Só VPN. Sem `git://` público. Fase 40 |
| XCODESPACES (editor rápido) | Disco `/opt/xvpn/data/codespaces/<user>/<slug>/<id>/` | Worktree do forge. Só VPN. Fora do bare. Sem shell no host. Fase 49 |
| XCODESPACES (runtime) | Docker + volume `/opt/xvpn/data/codespaces/<user>/<slug>/<id>/workspace` → `/home/workspace/project` · openvscode-server `127.0.0.1:19000–19007` | Clone ≠ HOME do IDE. Shell **só** no container. Sem `docker.sock` no container. Sem `--network=host`. Sem porta no ufw. Egress git/LLM: `--add-host` `*.corp`→`10.66.66.1`; Nginx `xgit`/`xcodespaces`/`cs-*` também `allow 172.17.0.0/16` (docker0). Sem allow em xadmin/xchat. Fases 50–51 |
| XCODESPACES (demo ports) | VIP `10.66.66.254/32` em `wg0` · dnsmasq `demo-<nome>.corp` → `.254` · iptables DNAT `10.66.66.0/24`→IP do container | `:*` no VIP, não em `10.66.66.1`. Processo no container precisa escutar `0.0.0.0` (não só `127.0.0.1`). Helper `cs-apply`. Fase 56 |
| XCONTAINERS (runtime) | Docker + volume `/opt/xvpn/data/xcontainers/<nome>` · publish `127.0.0.1:20000–20095` → `:80` + extras · ttyd `127.0.0.1:20100–20163` · Nginx `/etc/nginx/xvpn-containers.d/` + `/etc/nginx/xvpn-containers-ttyd.d/` | FQDN `nome.container` / `nome-PORT.container`; console `xc-nome.corp` (só VPN). Quotas: 3/user · 50/`super_admin` · 64 global. Sem sock/privileged/host-net. Sem porta no ufw. Helper `xc-apply`. Fase 72 |
| Forge (arquivos de projeto) | Disco `/opt/xvpn/data/projects/<slug>` · XDRIVER `root=project:<slug>` | Só VPN. Sem FileBrowser. Samba `[project-*]` fica para depois. Fase 37 |
| Serviços gerenciados | Mongo/Redis/Rabbit/LB no host alvo · bind **só `wg0`** (ou `127.0.0.1` se local-only) | xadmin orquestra (§6.18). **Não** é o Mongo `127.0.0.1:27017` do control-plane. Sem 6379/5672/27017 na `eth0` |
| WebSocket xchat | `wss://xchat.corp.ihuull.com/api/ws` → `127.0.0.1:8080` | Upgrade **só** neste path. Auth no primeiro frame. App desktop não abre listener |
| Mídia do chat | Disco `/opt/xvpn/data/social/` · `POST /api/social/attachments` | Location Nginx `40m`. WebRTC P2P; sem TURN/porta |
| SFTP por usuário | `22/tcp` (`Match User`) | Sem porta nova. `internal-sftp` + chroot. §6.9 |
| SSH | `22/tcp` | Hardening §9 |
| DNS interno | `10.66.66.1:53` (dnsmasq) | **Só `wg0`.** Nunca `:53` em `eth0`/`0.0.0.0`. Fonte da verdade: xadmin → DNS intranet (A em `10.66.66.0/24`). Forwarders públicos. Catch-all `*.corp` → `10.66.66.1`. Apply via `xvpn-user-provision dns-apply` |
| MongoDB | `127.0.0.1:27017` | Auth + user `xvpn`. **Sem** porta no ufw. Substitui SQLite (`/opt/xvpn/data/xvpn.db`) na Fase 28 |
| ufw público | `22/tcp`, `80/tcp`, `443/tcp`, `51820/udp` | Padrão-nega. Sem 27017, sem 53, sem 445 na `eth0` |

### 5.4 DNS da intranet (forma correta)

Não é o app desktop quem “inventa” o IP do `*.corp`. A zona vive no **dnsmasq da `wg0`**. Três camadas, nesta ordem:

1. **Autoridade** — xadmin → DNS intranet persiste A records (`corp.ihuull.com` / um rótulo `*.corp.ihuull.com` → IPv4 em `10.66.66.0/24`) e forwarders. Apply grava `/etc/dnsmasq.d/xvpn-corp.conf` + `/etc/xvpn/dnsmasq-records.hosts` e dá `systemctl reload dnsmasq`. Bind fixo `10.66.66.1`. Sem A público para `corp`. Zona **pública** do stack (§6.17): Cloudflare + NS no registrador; visão interna (`intranet_ipv4`) também entra no hosts. Sem `:53` na `eth0`.
2. **Cliente** — no connect: `resolvectl dns xvpn0 10.66.66.1`, `domain ~corp.ihuull.com` **sem** `~.` / `default-route yes`. Helper grava `/etc/hosts` (`CAP_DAC_OVERRIDE` + drop-in, porque unit antiga em `/etc/systemd/system` deixava o arquivo read-only). Polkit libera só `set-dns-servers` / `set-domains` / `set-default-route` / `set-dns-over-tls` / `set-dnssec` / `revert` para `xvpn-client-helper` na `xvpn0` (sem isso `Current Scopes: none`). O `.deb` instala política Chrome `BuiltInDnsClientEnabled=false` — DoH do Chrome pergunta à Cloudflare, que **deve** devolver NXDOMAIN para `*.corp`.
3. **Defesa em profundidade** — xchat ainda disca `10.66.66.1` com SNI `*.corp` se o DNS do processo falhar.

Hardcode de IP no app **não** substitui (1)+(2). `/etc/hosts` sozinho também não — é fallback para o browser.

> Quem for configurar um app novo do marketplace checa esta tabela **e** o runbook Cloudflare antes de escolher porta ou hostname. App de intranet novo: skill `new-intranet-app`. Registro corp novo: xadmin → DNS intranet + apply. Seed: incluir `xadmin`, `xgit` e `xcodespaces` → `10.66.66.1`.

---

## 6. Especificação do Servidor (`xvpn-server`)

### 6.0 Contrato da plataforma (Fase 77+)

**Problema:** o monólito cresceu produto a produto (§6.1–§6.21) com auth JWE humana, IDs `uint` GORM e quotas ad hoc. Isso basta para operação interna; **não** basta para API pública, clientes externos nem CLI/SDK/Terraform.

**Decisão:** todo produto novo ou API estabilizada obedece a este contrato. XHUB (§6.21) é a primeira instância do padrão “ownership de produto + IAM”; a fundação abaixo é transversal.

```mermaid
flowchart TB
  subgraph clients [Clientes da API]
    Console[xadmin_XPORTAL]
    CLI[xg_xa]
    SDK[SDK_Terraform_futuro]
  end
  subgraph cp [Control plane — xvpn-server]
    APIv1["/api/v1"]
    IAM[IAM_roles_products]
    Ent[Plan_entitlements]
    Meter[UsageRecord]
  end
  subgraph dp [Data plane — alvo]
    Nodes[MeshServer_região]
    Workloads[containers_services]
  end
  Console --> APIv1
  CLI --> APIv1
  SDK --> APIv1
  APIv1 --> IAM
  APIv1 --> Ent
  APIv1 --> Meter
  APIv1 --> Nodes
  Nodes --> Workloads
```

| Peça | Regra |
|---|---|
| **Produto** | Slug IAM (`User.Products`) + host(s) §5 + doc em `docs/areas/` (ou secção §6.x). Ownership explícito: quem cria recurso vs quem consome. |
| **IAM ≠ entitlement ≠ ACL** | Inalterado — §6.7. `User.Products` nunca é plano comercial. |
| **Resource ID** | Opaco estável por tipo (`xc-…`, `net-…`, `svc-…`, `cli-…`) além do `uint` interno. Tags chave/valor. List/filter/paginação uniforme. |
| **Auth de máquina** | `ServiceAccount` / `ApiKey` (bearer ou HMAC) + rate limit por credencial. JWE humano continua para SSO/console. `xg`/`xa` migram para SA. |
| **API versionada** | Superfície estável sob `/api/v1/…` (ou prefixo documentado). Rotas legacy `/api/…` permanecem até migrar. OpenAPI gerado/publicado. |
| **Quotas** | Derivadas do `Plan.Entitlements` do `Client` — não constantes soltas no código (excepto tetos de segurança do host). |
| **Metering** | `UsageRecord` (cliente, produto, métrica, quantidade, janela) alimenta billing (#57 / #67). |
| **Região / zona** | Vocabulário: `br-1` (região lógica). Hoje = single-node `.100`. Data plane multi-node = Fase 79. |
| **Control ≠ data plane** | Control-plane (API, IAM, DNS, hub WG) **não** deve partilhar o mesmo kernel de workloads de tenant pagantes. Estado actual: partilha — dívida explícita §2.1. |

**Mapa produto → análogo AWS (inventário, não roadmap):**

| Produto ihuull | Análogo | § / doc |
|---|---|---|
| XVPN (transporte) + XHUB | Client VPN + VPC | §6.21 · `networks.md` |
| **XEC2** (KVM no core) | EC2 | discussion #1 · milestone *XEC2* |
| XNODE (inventário de hosts; ex-Compute/BitLaunch) | Ops inventory | §6.16 · `compute.md` |
| XCONTAINERS | App Runner / Cloud Run | §6.20 · `xcontainers.md` |
| XCODESPACES | Cloud9 (feature nativa do XGIT) | §3.6 / §6.15 |
| XGIT + Actions (`xcorp/xgit`) | CodeCommit + CodeBuild / GitLab | §6.15 · `xgit.md` · **BLOCKED** |
| registry + Packages | ECR + CodeArtifact | §6.15 |
| XMONGODB / XREDIS / XMQ / XLB | DocumentDB / ElastiCache / MQ / ELB | §6.18 |
| XDRIVER + Samba | EFS / WorkDocs | §6.4 / §6.9 |
| DNS (XDNS) | Route 53 | §6.17 |
| XMONITOR | CloudWatch (parcial) | — |
| Marketplace | Marketplace | §6.8 |
| **XAUTH** (`xcorp/xauth`) + IAM | Cognito + IAM | §6.7 / §6.13 · OIDC alvo |
| xauthenticator | Authenticator app (2FA) | repo separado |
| XPORTAL + Plan | Billing console / Orgs | #48 |
| Models (LLM) | Bedrock | — |

**P0 actual (pós-reset board 2026-09-03):** **XEC2 MVP entregue no core** (milestone *XEC2 — VMs KVM*, PRs #176–#180); **XAUTH M1/M2/M3 entregue** (`xcorp/xauth`, PRs #1–#4). **XGIT DESBLOQUEADO:** auth plugável entregue (`xcorp/xgit` PR #1); extração e data layer em andamento. Fundação API v1 (#66) e metering (#67/#57) já entregues.

**Fora desta secção:** fatiar o binário agora; multi-região geográfica; K8s.

### 6.1 Control-plane (Go)
- Framework HTTP: **Gin** (`v1.10.1`, fixado deliberadamente — a `v1.12.x` exige Go ≥1.25 e traz um grafo de dependências bem mais pesado por causa de suporte a HTTP/3, desnecessário para uma API administrativa pequena).
- ORM/DB: **MongoDB** em produção (`127.0.0.1:27017`, user `xvpn`, `XVPN_MONGO_URI`) com cache GORM em memória para os handlers; **SQLite** permanece em testes/CI quando a URI está vazia. Blobs de arquivo continuam no disco. Backup: `mongodump` (`server/deploy/backup.sh`).
- Autenticação: **só JWE** (`go-jose`, `dir` + `A256GCM`) com issuer `https://xvpn.ihuull.com` e `aud` por app (`xvpn`, `xchat`, `xgroup`, `xdriver`). JWT HMAC é rejeitado. Senha: Argon2id (OWASP 2024: 64 MB, t=3, p=2). Desktop: token só em memória. xbot usa `XVPN_XBOT_TOKEN`, nunca JWE de humano.
- Integração WireGuard: **`golang.zx2c4.com/wireguard/wgctrl`** cuida só da parte "WireGuard" (chave privada, porta, peers) — ela **não** cria a interface de rede nem atribui IP. Para isso (equivalente a `ip link add wg0 type wireguard` + `ip addr add`), o control-plane usa `github.com/vishvananda/netlink` diretamente, mantendo o princípio de "nunca faça shell-out" (`go-backend.mdc`) também nessa parte. `EnsureInterface` é idempotente: cria a interface só se ela ainda não existir (ex.: primeira vez) e sempre reconfigura chave/porta/endereço, sem depender de estado prévio. Peers são adicionados/removidos **dinamicamente em memória**, sem reiniciar a interface nem escrever/reler arquivos `.conf`. No boot do serviço, `ReconcilePeers` sincroniza o conjunto de peers do kernel com o que está no banco (`ReplacePeers: true`), garantindo consistência mesmo após um restart do serviço. O pacote `wireguard-tools` (comando `wg`, usado só para operação manual/depuração via as skills do Cursor) precisa ser instalado à parte — o módulo de kernel por si só não traz o CLI.
- Capacidades: o binário roda como usuário de sistema dedicado `xvpn`, com `AmbientCapabilities=CAP_NET_ADMIN` no `systemd` — **não precisa rodar como root completo** para manipular a interface WireGuard. A unit usa `ProtectSystem=true` + `PrivateTmp`; após a Fase 13, `NoNewPrivileges=false` e `ProtectHome=false` são **obrigatórios** para o caminho `sudo → xvpn-user-provision` (`ProtectSystem=strict` quebra o lock do `useradd` em `/etc/.pwd.lock`) — ver `SECURITY.md` e `server/deploy/systemd/xvpn-server.service`.
- NAT/roteamento: `sysctl net.ipv4.ip_forward=1` (persistente via `/etc/sysctl.d/`); MASQUERADE de `10.66.66.0/24` saindo por `eth0` implementado via a seção `*nat`/`POSTROUTING` nativa do `/etc/ufw/before.rules` (evita duas ferramentas de firewall concorrentes). **Importante**: a chain `FORWARD` do `ufw` é `deny` por padrão — além do NAT, é preciso uma regra explícita `ufw route allow in on wg0 out on eth0` (least-privilege: só libera encaminhamento partindo de `wg0`, não um `DEFAULT_FORWARD_POLICY=ACCEPT` genérico) para o tráfego não ser descartado antes de chegar ao NAT.
- Bootstrap do primeiro admin: se a tabela de usuários estiver vazia no boot, um usuário `admin` é criado automaticamente — com `XVPN_ADMIN_USERNAME`/`XVPN_ADMIN_PASSWORD` se definidos no ambiente, ou com uma senha aleatória gerada e logada **uma única vez** no journal (`journalctl -u xvpn-server`). Evita ter que semear o banco manualmente ou hardcodar uma senha padrão conhecida.

### 6.2 API — principais endpoints

| Endpoint | Descrição |
|---|---|
| `POST /api/auth/login` | Login do admin no painel |
| `GET /api/users` / `POST /api/users` / `DELETE /api/users/:id` | CRUD de usuários |
| `POST /api/users/:id/invite` | Gera token de convite/enrollment de curta duração (usado pelo cliente desktop para se cadastrar sem precisar de senha do admin) |
| `POST /api/devices/enroll` | Cliente envia sua **chave pública** + token de convite → servidor responde com IP alocado, chave pública do servidor, endpoint, DNS |
| `GET /api/devices` | Lista peers com estatísticas ao vivo (via `wgctrl`: último handshake, bytes rx/tx, endpoint atual) |
| `DELETE /api/devices/:id` | Revoga um dispositivo (remove peer da interface imediatamente) |
| `GET /api/status` | Saúde do servidor, uso de CPU/rede, nº de peers conectados |
| `GET /api/dns` | Estado do dnsmasq intranet + records (viewer+) |
| `PATCH /api/dns` / `POST /api/dns/records` / `POST /api/dns/apply` | Admin+ com escopo `core` (Fase 35+: `dns`). Apply recarrega dnsmasq via provisioner. Zona pública (§6.17) é outra API |

### 6.3 Painel Web (React + Tailwind + shadcn/ui)
Páginas (Fase 35+ no host `xadmin.corp`): **Login**, **Dashboard**, **Usuários**, **Dispositivos**, **Compartilhamentos**, **Configurações** (Core: Gerais/Models/Backups/Assistente), **DNS** (intranet + público + settings), **Marketplace** (Catálogo ≠ ACL), **XGIT** (repositórios + settings), **Compute**, **Serviços**, **XCONTAINERS** (instâncias + settings), **Auditoria**. O `AdminShell` vive só em `xadmin.corp`; `xvpn.ihuull.com/admin` redireciona. Telas de forge/compute/serviços/backups entram nas Fases 36–44; Issues/PRs/editor/XCODESPACES nas 46–51.

**Visual:** o mesmo design system dos apps desktop (`shared/ui`, SASS) — inclusive a landing `/`. Preto profundo, `watch-face`, cards `watch-complication`, `icon-well`, `field-glass`, Outfit, acento `--safe` / `power-safe`. Não há paleta navy/Workspace nem marketing paralela. Ver [§6.12](#612-design-system-e-color-system).

Build: `vite build` → arquivos estáticos embutidos no binário Go via `embed.FS`. Resultado: **um único binário** `xvpn-server` sobe API + painel + lógica WireGuard. Simplifica deploy/systemd a um único serviço.

**Implementado na Fase 3** (ver `ROADMAP.md` para o checklist e achados completos): `go:embed` não aceita `..` no caminho do diretório embutido, então o Vite builda direto dentro da árvore do pacote Go que faz o embed (`server/internal/webui/dist/`, não `server/web/dist/`) — ver `server/internal/webui/webui.go` e `server/web/vite.config.ts`. Dois endpoints de leitura foram adicionados além do previsto originalmente na Fase 2, só para alimentar as telas do painel: `GET /api/config` (config de rede não sensível) e `GET /api/audit` (últimas entradas de auditoria).

### 6.4 Compartilhamento de arquivos
- Samba: pacote `samba`, config em `/etc/samba/smb.conf`, um share por usuário/propósito (ex.: `[shared]`, `[home-<usuario>]`), autenticação própria do Samba (`smbpasswd`) — **pode ser sincronizada pelo painel** (ao criar usuário no XVPN, opcionalmente cria também o usuário Samba).
- XDriver / **xdriver**: handlers `/api/driver/*` no `xvpn-server`, hostname `xdriver.corp.ihuull.com`. Pastas: `/home/<user>/files` e `/srv/xvpn/shared`. Sem processo FileBrowser.

### 6.5 Hardening do servidor (checklist)
- [x] Corrigir ambiguidade de `PasswordAuthentication` (`/etc/ssh/sshd_config.d/00-xvpn-hardening.conf` — ver §9 para o porquê do nome `00-`, não `99-`).
- [x] Ativar `ufw`: negar tudo por padrão, permitir `22/tcp`, `80/tcp`, `443/tcp`, `51820/udp`.
- [x] Instalar `fail2ban` para SSH.
- [x] `unattended-upgrades` para patches de segurança automáticos (já vinha habilitado por padrão na imagem).
- [x] Samba/XDriver **nunca** nas regras do `ufw` para `eth0` — Samba só em `wg0:445`; Drive só via Nginx corp (`10.66.66.1:443`). *(Fase 5 usou FileBrowser em `:8081`; Fase 32 retirou o processo e a regra `8081`)*
- [x] Backup local: `mongodump` quando `XVPN_MONGO_URI` está set; senão `sqlite3 .backup`. Rotação 7 dias (`server/deploy/backup.sh`). Off-site (restic + rclone) é Fase 44 / §6.19 — o backup no mesmo disco **não** substitui destino externo.

### 6.6 Landing pública e lista de espera (feature adicional, fora das 9 fases originais)

Landing pública em `www.ihuull.com` / `ihuull.com` / `ihuu.com` (e marketing `xchat.ihuull.com` / `xgroup.ihuull.com`). O portal de produto e o enroll vivem em `xvpn.ihuull.com` (`/` = chrome tipo loja; `/admin` redireciona ao xadmin; `/my` redireciona para `/`). Formulário de lista de espera (nome + e-mail + mensagem opcional) no mesmo binário, só nos hosts de marca — não na home do produto. Visual = o mesmo design system (`watch-face`, `watch-complication`, `btn-glow`, `field-glass`) — ver [§6.12](#612-design-system-e-color-system).

**Decisão de design — aprovação não provisiona acesso automaticamente**: `POST /api/waitlist` (único endpoint de escrita da API **sem autenticação**) só grava um `WaitlistEntry` com status `pending`. Uma tela nova no painel (`/waitlist`, autenticada) lista os cadastros e permite marcá-los como `approved`/`rejected` — mas isso é só um sinalizador de "pode liberar". Aprovar **não** cria `User`/`InviteToken` automaticamente: o admin ainda cria o usuário e gera o convite manualmente na tela Usuários já existente (Fase 2/3), usando nome/e-mail do cadastro como referência. Justificativa: evita criar um segundo caminho de provisionamento de acesso (com sua própria superfície de bugs/segurança) só para essa conveniência — o único caminho que cria acesso real (`POST /api/users` → `POST /api/users/:id/invite`) continua sendo o mesmo já testado desde a Fase 2, sem mudanças. Mesmo padrão de decisão já usado para usuários Samba (§6.4/`ROADMAP.md` Fase 5): privilegiar manter operações sensíveis manuais em vez de automatizar via um caminho novo e menos escrutinado.

**Superfície pública nova, mitigação**: como é o único endpoint de escrita sem login de toda a API, `POST /api/waitlist` tem rate limit por IP em memória (5 tentativas / 10 min, `server/internal/api/ratelimit.go`) e validação estrita (nome não vazio, e-mail via `net/mail.ParseAddress`, mensagem truncada em 2000 caracteres). Reenviar o mesmo e-mail não cria duplicata (idempotente) e não expõe erro diferenciado — evita enumeração de quem já está na lista sem, ao mesmo tempo, sujar o banco com repetições.

Nenhuma porta/domínio novo: tudo dentro do mesmo binário/processo `xvpn-server` e do mesmo server block Nginx já registrado em §5.

### 6.7 Admin geral (RBAC)

**Problema:** no MVP todo registro em `users` autentica no painel com os mesmos poderes (JWT sem `role`). Não dá para ter operador só-leitura, membro que só usa a VPN, ou um “admin geral” distinto.

**Papéis (Fase 10 do `ROADMAP.md`):**

| Role | Painel | VPN (enrollment/devices) | Marketplace |
|---|---|---|---|
| `super_admin` | Tudo, inclusive alterar roles e apagar outros admins | Sim | Admin + download |
| `admin` | Users/devices/waitlist/audit/marketplace (sem promover a `super_admin`). Pode ser limitado por `products: [...]` (Fase 33) | Sim | Admin + download se o escopo incluir `marketplace` (lista vazia = irrestrito) |
| `viewer` | Só leitura (dashboard, listas, audit) | Não cria convites | Download se ACL permitir |
| `member` | Sem telas de admin (portal mínimo opcional) | Sim (próprios devices) | Download se ACL permitir |

- Claim `role` no JWT; middleware por rota (403 se insuficiente).
- Bootstrap do primeiro usuário continua sendo `super_admin`.
- “Aprovar waitlist e provisionar” orquestra `POST /users` + invite — não inventa segundo caminho de credencial.
- **Escopo de produto (Fase 33 + 35 + 76.1):** `User.Products` (`core` / `hub` / `marketplace` / `xgroup` / `xdriver` / `forge` / `compute` / `dns` / `managed` / `containers` / `business`). `super_admin` ignora a lista. `admin` com lista vazia permanece irrestrito (matriz da Fase 10). Com lista explícita, `RequireProduct` bloqueia a escrita da seção ausente — um admin da loja não revoga peers; redes overlay exigem `hub` (XHUB). IAM (criar/convidar/listar) não é produto; `DELETE /users` exige `core` (chama `RemovePeer`); reset/edição de conta com escopo maior que o do ator é 403 (`CoversAccount`). Fonte única do console: **`xadmin.corp.ihuull.com`** (Fase 35). Sem `admin.marketplace` público.

**Camadas (IAM ≠ scopes ≠ entitlements ≠ ACL) — não misturar (#48):**

| Camada | Pergunta | Mecanismo | Onde |
|---|---|---|---|
| IAM | Esta pessoa existe e qual o poder de plataforma? | `User.Role` (`super_admin` / `admin` / `viewer` / `member`) | xadmin → IAM |
| Escopo de operador (**scopes**) | Este operador escreve *esta seção* do console? | `User.Products` + `RequireProduct` / `HasProduct` | sidebar filtrada; 403 na escrita |
| **Entitlements de plano** | Este **cliente** tem direito a este produto/limite? | `Plan` + `Subscription` + `Client` / `ClientMember` | XPORTAL; quotas; #49 |
| ACL do catálogo | Esta pessoa vê/baixa o app X? | `App.visibility` + `AppAccess` | Marketplace → **ACL da loja** |
| ACL org / time / repo | Esta pessoa lê/escreve `org/slug`? | `OrgMember` / `OrgTeamMember` / `ProjectMember` + `visibility` | XGIT → membros do repo/org |
| Rede / JWE | Esta sessão vale neste host? | `aud` + VPN (`*.corp`) / rede `/26` do cliente | nenhum (infra) |

`User.Products` é **sempre** scope de operador — **nunca** entitlement de plano. `Role=member` é identidade de acesso; a conta comercial é `Client` (+ `ClientMember`). `super_admin` ignora limites de plano e vê todos os clientes.

XADMIN é o plano de controle: cria identidade, escreve política e opera o **back office** (Clientes / Planos / Billing). XPORTAL é a superfície do cliente. XGIT, loja, XDRIVER, XGROUP e codespace **consomem** a política — nenhum inventa `super_admin`. `AppAccess` do slug `xgit` **não** concede clone; `ProjectMember` **não** concede download de um `.deb` `restricted`. `viewer+` no console vê todos os repos (operação); o waffle **Seus apps** só libera XGIT com membership ou ACL do app. `HasProduct(forge)` é o override do operador no xadmin — admin com `products: []` é forge-admin de todos os repos. `member` nunca usa o console.

**Três produtos de UI (SPA único, chrome de sistema compartilhado) — Fase 19 (layout) + Fase 30 (visual ihuull):**

Sidebar, header e status bar são **do sistema** (fixos no viewport). O `main` só tem conteúdo da página. O header carrega o **menu da conta logada** (avatar → perfil social, conta, sair) e o seletor de produto (waffle).

| | Meu espaço | XVPN Social | Administração |
|---|---|---|---|
| Prefixo | `/my/*` | `/social/*` | `/admin/*` |
| Login | `/my/login` | mesmo JWE; entra autenticado | `/admin/login` |
| Shell | `UserShell` / MyShell | `SocialShell` | `AdminShell` |
| Destino pós-login | `member` → `/` (portal) | atalho no waffle | `viewer+` → `xadmin.corp` `/admin` |
| Conteúdo | dispositivos, Marketplace, conta (senha/SSH). XDriver só no waffle se Samba/SFTP ativo | **rede social:** perfis, follow, grupos (páginas). Chat não é o produto — ver §6.11 | **XVPN** · **XHUB** · **DNS** · **XGIT** · **Compute** · **XMONGODB/XREDIS/XMQ/XLB** · **XCONTAINERS** · **Marketplace** (Catálogo ≠ ACL) · **XGROUP** · **XDRIVER** · **IAM**. Navegação filtrada pelo escopo `products` |
| Autosserviço | `GET/DELETE /api/me/devices`, `PUT /api/me/ssh-public-key`, `PATCH /api/me/password` | perfil social próprio | reset de senha de *outros* via `POST /api/users/:id/reset-password` |

Páginas do membro (`/my`): em `xvpn.ihuull.com` o índice `/my` redireciona para o portal `/`; dispositivos ficam em `/my/devices`. Marketplace (catálogo — o cliente VPN também vive aqui; `/my/download` redireciona), conta (senha + chave SSH). XDriver (`/my/files`) não fica no nav — só no waffle de apps, e só se Samba ou SFTP estiver ligado. XGIT no waffle **Seus apps** só se o usuário participa de um projeto ou tem ACL do app `xgit`; a UI do membro é `xgit.corp`, não o xadmin. Perfil **social** editável vive em `https://xgroup.ihuull.com/<username>` (produto **xgroup**); `/social/u/:username` redireciona. Não mistura com SSH/cota. Chat autenticado: **contatos** no rail direito (lista RTL), **conversas abertas** em janelas no rodapé (estilo Facebook, sem overlay), gatilho na status bar do `SystemChrome` (Fase 20).

Página admin de papéis: `/admin/rbac`. Usuários: lista paginada `/admin/users` + ficha `/admin/users/:id` (abas), não tabela com cinco ícones por linha.

Sem alias e sem rota antiga: `/app`, `/portal`, `/dashboard`, `/login`, `/download` (raiz) e os demais `Navigate` da Fase 17 são **apagados** na 19.1 — o ambiente ainda é dev/homologação, não há bookmark de produção a preservar. A API RBAC não muda com o rename de URL.

Listas (users, devices, waitlist, audit, social) são **paginadas no servidor** (`page`/`per_page`/`q`, default 25, máx. 100) e renderizadas pelo kit compartilhado (`DataTable` / `Pagination`). Ver `ROADMAP.md` Fase 19.1–19.2.

Social e o app `xvpn-chat`: [§6.11](#611-xvpn-social-e-xvpn-chat). Design system: [§6.12](#612-design-system-e-color-system).

### 6.8 Marketplace de software

**Objetivo:** catálogo de **projetos** internos. A loja pública (`marketplace.ihuull.com`) continua distribuindo programas (`.deb` / AppImage / `.exe`·`.msi` / `.apk`) a usuários autorizados. O xadmin trata cada slug como projeto (regras, membros, forge) — schema completo em [`docs/marketplace.md`](./docs/marketplace.md).

**Catálogo ≠ ACL.** Publicação é o sync do manifesto (Git/CI). Quem vê um item `restricted` é `PUT /marketplace/apps/:id/access` no xadmin — ritmo operacional, não de PR. Telas separadas (Fase 36).

**Decisões:**

| Tema | Escolha | Por quê |
|---|---|---|
| Superfície de rede | Mesmo `xvpn-server` + Nginx (`marketplace.ihuull.com` + ACL no xadmin); blobs em `/opt/xvpn/data/marketplace/` | Sem porta nova (§5); não misturar com Samba/xdriver |
| Autenticação do download | JWE (usuário do painel) obrigatório | Evita dump público de binários; rate limit + audit |
| Modelo | `App` → `AppVersion` → `AppAsset` (platform, arch, sha256, size, path) | Versionamento claro; um app, N builds |
| ACL | Global (todos `member`+) ou lista de user IDs | Suficiente para 1–15 usuários sem inventar IdP |
| Cliente XVPN vs catálogo | `/download` = só o cliente XVPN (GitHub Releases); marketplace = **outros** programas | Não sobrecarregar a página de instalação do produto |
| Android | Distribuição de APK via download autenticado / página `/apps` | Sem Play Store no escopo; VPN ou sessão web no telefone |
| Antivírus / assinatura de código | Fora do MVP do marketplace; checksum SHA-256 obrigatório na UI | Transparência sem dependência de serviço externo |

**Não fazer:** servir blobs em `0.0.0.0` sem auth; reutilizar share Samba como “loja” (ACL e UX ruins para versionamento); commitar binários no Git.

**Implementado na Fase 11** (ver `ROADMAP.md` para o checklist e achados completos):

- **Storage content-addressed** (`server/internal/marketplace/storage.go`): cada asset é salvo em `<XVPN_MARKETPLACE_DIR>/blobs/<2 primeiros chars do sha256>/<sha256 completo>` — o hash é calculado no servidor a partir do próprio upload (`io.TeeReader` + `sha256`), nunca informado pelo cliente. Dois assets idênticos (mesmo conteúdo, nomes/versões diferentes) apontam pro mesmo arquivo em disco (deduplicação automática); remover uma versão/app só apaga o blob físico se nenhuma outra `AppAsset` ainda referenciar aquele hash (`removeOrphanBlobs`).
- **Limite de tamanho por arquivo**: `MaxAssetSize` = 2 GiB (`server/internal/marketplace/storage.go`), aplicado em duas camadas — `http.MaxBytesReader` na request inteira (rejeita cedo, antes de gravar em disco) e `io.LimitReader`+contagem no `Put` (defesa em profundidade caso o `Content-Length` minta). Host de produção tem ~150 GB livres (ago/2026) — folga confortável para o catálogo atual, mas sem quota por usuário/app nesta fase (ver Fase 12).
- **Configuração**: `XVPN_MARKETPLACE_DIR` (`internal/config/config.go`), obrigatória em produção com caminho absoluto dentro de `ReadWritePaths` do systemd (mesmo motivo do `XVPN_DB_PATH`, ver achado da Fase 2) — produção usa `/opt/xvpn/data/marketplace` (`server/deploy/xvpn-server.env.example`).
- **Backup dos blobs**: como o conteúdo nunca muda depois de escrito (só é criado ou apagado), `server/deploy/backup.sh` passou a espelhar `XVPN_MARKETPLACE_DIR` para `$XVPN_BACKUP_DIR/marketplace/` via `rsync -a --delete` (incremental, sem gzip — os assets já costumam ser binários compactados) na mesma rotina diária que já fazia o `.backup` do `xvpn.db`. Mesma limitação de sempre: é uma cópia no mesmo disco da VPS, protege contra bug/exclusão acidental na aplicação, não contra falha física do disco (backup off-site fica fora do escopo desta fase).
- **API**: na Fase 11 havia CRUD de app/versão/asset em `adminOnly`; a **Fase 16 removeu a publicação manual** — permanece `PUT /marketplace/apps/:id/access` (ACL operacional), `GET /marketplace/apps`, `GET /marketplace/assets/:id/download` e `POST /marketplace/sync` (token de CI / `super_admin`, ver §6.10). Modelo: `App` (com `Slug`/`Source`/`SourcePath`/`ArchivedAt`/`Network`) → `AppVersion` → `AppAsset`; `AppAccess` só para apps `restricted`. `visibility` (quem) ≠ `network` (onde): `network: vpn` só lista/baixa de `*.corp` ou com peer na VPN; a loja pública (`marketplace.ihuull.com`) sem túnel omite esses apps.
- **UI**: loja em `https://marketplace.ihuull.com` (clone Play Store: busca, destaques, grade, ficha `/app/:slug`, instalar). `/my/marketplace` e `/my/download` redirecionam para esse host. Gestão no xadmin: **Catálogo** (leitura + origem) e **ACL** (escrita operacional). O cliente XVPN e o `xvpn-chat` figuram no catálogo. Sem alias `/app` nem `/download` na raiz do painel.
- **`kind` (Fase 36):** `desktop` \| `web` \| `service` \| `library` \| `infra` \| `docs` \| `container`. A loja pública lista só `desktop`/`web` com `network: public`. O resto é intranet / xadmin. Sem inventário de pastas do laptop no PLAN — projeto nasce no xadmin quando existir.

### 6.9 Contas Unix reais por usuário (SFTP + Samba integrados)

**Objetivo (Fase 13):** cada `User` do painel pode opcionalmente ganhar uma conta Unix real na VPS (`/home/<username>`), com acesso a arquivos via **SFTP** e/ou **Samba** — os dois protocolos apontando para o **mesmo diretório físico**, evitando duplicar dados. Isso **reverte parcialmente** a decisão original da Fase 5/skill `samba-user-ops` de manter usuários Samba fora de sincronia com o painel — decisão consciente, com mitigação de privilégio abaixo.

**Por que reabrir essa decisão:** o ganho de UX (o próprio admin provisiona tudo pela tela Usuários, sem depender de rodar uma skill manual por SSH) foi considerado maior que o custo, desde que a superfície de privilégio nova seja estritamente limitada — ver mitigação a seguir.

**Escopo de acesso (decisão explícita, não é SSH de verdade):**

| Opção considerada | Decisão |
|---|---|
| Shell completo (bash) via SSH | **Rejeitado** — acesso real de terminal ao host de produção é risco demais para essa conveniência |
| FTP tradicional (vsftpd) | **Rejeitado** — exigiria porta pública nova (`21/tcp` + faixa passiva) e é texto puro sem TLS extra |
| **SFTP apenas** (`ForceCommand internal-sftp`, sem shell) reaproveitando a porta `22/tcp` já existente | **Escolhido** — sem porta nova, sem shell, só transferência de arquivo |

Na UI, "SSH" e "FTP" viram um único toggle **"Acesso a arquivos (SFTP)"** — tecnicamente é o mesmo mecanismo, não faz sentido apresentar como duas features.

**Estrutura em disco (restrição técnica do chroot SFTP):** o OpenSSH exige que todo o caminho do `ChrootDirectory` seja `root:root`, sem permissão de escrita por grupo/outro. Por isso o usuário nunca escreve direto em `/home/<username>/` — a estrutura é:

```
/home/<username>/          # root:root 0755 (raiz do chroot, o usuário NÃO escreve aqui)
/home/<username>/files/    # <username>:<username> 0700 (o que o SFTP mostra como raiz visível; também vira o share Samba)
```

O share Samba `[home-<username>]` aponta para essa mesma subpasta `files/` — um único dado, dois protocolos.

**Autenticação do Samba — guest + force user, VPN como barreira:** por usuário NÃO há senha Samba separada. O share usa `guest ok = yes` + `force user = <username>`, então qualquer cliente que alcance o share (só via `wg0`, nunca via `eth0`) acessa como aquele usuário Unix. A autenticação real é a **própria VPN** — só quem está conectado ao `wg0` com peer válido chega até `10.66.66.1` na porta do Samba. Isso evita reintroduzir senhas Samba (que teriam que ser geradas/armazenadas/rotacionadas pelo painel, reabrindo uma superfície de credencial que a Fase 5 já tinha descartado). O Samba escuta só em `10.66.66.1` (defesa em profundidade — mesmo que a VPN seja comprometida para um peer, o atacante só alcança o Samba via `wg0`, nunca via `eth0`).

> **Limitação de isolamento cross-user (decisão explícita, Fase 13):** com `guest ok = yes` e sem `valid users` por share, **qualquer peer autenticado na VPN pode acessar o share `[home-<username>]` de qualquer usuário se souber o nome** — não há isolamento entre usuários *dentro* da VPN. A VPN é tratada como domínio de confiança única: o peer autenticado é o "usuário", e os shares são todos acessíveis a ele. Isso é uma troca deliberada (simplicidade > isolamento granular) aceita em [revisão de segurança da Fase 13](./SECURITY.md#isolamento-cross-user-no-samba-fase-13). Se a ameaça "peer comprometido vira trampolim para shares de outros usuários" voltar a ser inaceitável, a mitigação é reintroduzir `valid users = <username>` + senha Samba por usuário (reabre a superfície de credencial descartada na Fase 5) — *não* implementada hoje. Enquanto isso, a superfície de ataque lateral é mitigada por: (a) shares não são `browseable` por padrão? — **são** `browseable = yes`, então a enumeração via `smbclient -L` lista todos os `home-*` (nome do usuário do painel é visível a qualquer peer); (b) o nome do share deriva do username do painel, então descobrir shares = descobrir usernames — fraco como defesa, mas o username já é necessário pra acessar SFTP/SSH de qualquer forma.

**Configuração global do Samba (`map to guest`):** o `smb.conf` global tem `map to guest = Bad User` (não `never`) — sem isso, o `guest ok = yes` dos shares per-user e do `[shared]` é rejeitado e o caminho "VPN como auth" não funciona. O share `[shared]` também é guest (`force user = xvpn-shared`, `force group = xvpn-samba`) desde a Fase 14 — a mesma barreira (só peers em `wg0`) vale para o diretório comum.

**Autenticação do SFTP — chave pública, não senha:** consistente com o invariante de nunca transmitir chave privada pela rede (mesmo modelo do WireGuard), o usuário registra uma **chave pública SSH** no próprio painel; a privada nunca sai do dispositivo dele. Evita reabrir a exceção de `PasswordAuthentication no` (Fase 0/hardening global) — nenhum `Match User ... PasswordAuthentication yes` é necessário.

**Provisionamento privilegiado — binário fixo, não sudoers genérico:** dar ao `xvpn-server` (hoje só `CAP_NET_ADMIN`) permissão irrestrita de `sudo useradd`/`passwd` seria uma porta de injeção de argumento (sudoers com wildcard casa string, não valida semântica). Em vez disso:

- Binário Go dedicado e mínimo, `/opt/xvpn/bin/xvpn-user-provision`, com subcomandos fechados (`create <username>`, `enable-sftp <username>`, `enable-samba <username>`, `disable <username>`, `disable-sftp <username>`, `disable-samba <username>`, `dns-apply`, `svc-apply`) — os `disable-*` granulares existem porque os toggles SFTP/Samba do painel são independentes, e `disable` (ambos) é atalho pra "desliga tudo". `dns-apply` lê JSON no stdin e só escreve dnsmasq com bind `10.66.66.1`. `svc-apply` (Fase 43) lê JSON e só faz bind em `127.0.0.1` ou `10.66.66.0/24`. Valida o username via regex (`^[a-z][a-z0-9_-]{2,31}$`) **antes** de qualquer chamada de sistema, nunca repassa string livre para `os/exec`/shell. A chave pública SSH em `enable-sftp` é lida do stdin (não de argumento) pra não vazar em `ps`/`/proc`.
- `/etc/sudoers.d/xvpn-user-provision`: `xvpn ALL=(root) NOPASSWD: /opt/xvpn/bin/xvpn-user-provision` — caminho exato, **sem wildcard de argumento**. O binário decide internamente o que é seguro fazer.
- `xvpn-server` chama esse binário via `os/exec` (nunca via `sh -c` com concatenação de string) quando o admin liga um toggle.

**Reconciliação no boot:** mesmo padrão do `ReconcilePeers` do WireGuard (`cmd/xvpn-server/main.go`) — a cada start do serviço, para cada `User` com `SFTPEnabled`/`SambaEnabled`, confirma que a conta Unix / `Match User` do sshd / share Samba existem, criando o que faltar. Idempotente; nenhuma mudança de estado depende de "lembrar de rodar algo manualmente".

**Migração de usuários existentes:** todo `User` pré-existente ganha a conta Unix criada (estrutura de diretório) na migração, mas os toggles `SFTPEnabled`/`SambaEnabled` **começam desligados por padrão** — seguro por padrão, o admin liga explicitamente quem deve ter acesso a arquivos, em vez de conceder acesso a todo mundo silenciosamente numa migração.

**Auditoria:** `enable-sftp`/`enable-samba`/`disable` por usuário sempre geram entrada em `AuditLog` (actor = admin que fez a ação, não o binário privilegiado).

**Fora de escopo desta fase:** FTP tradicional; shell interativo. Quotas de disco por usuário e rotação de chave SSH no portal foram entregues na Fase 15.

**Revisão na Fase 14 — chave SSH deixa de ser digitada pelo admin.** O desenho acima assume que o admin cola a chave pública do usuário no painel, e o handler chega a bloquear o toggle de SFTP sem ela. Na prática isso trava o fluxo: o usuário final não sabe gerar nem localizar a própria chave, e o admin vira intermediário de um dado que a máquina do usuário já conhece. A Fase 14 inverte isso reaproveitando a identidade por IP do túnel:

- A chave passa a ser **por dispositivo** (`Device.SSHPublicKey`), não por usuário. O `authorized_keys` de `<username>` vira a união das chaves dos devices dele com `User.SSHPublicKey` (a manual, mantida como escape hatch para celular ou máquina sem XVPN instalado). Revogar um device revoga só a chave daquele device.
- O cliente gera `~/.ssh/xvpn_ed25519` **no processo GUI sem privilégio**, não no helper: a chave precisa ser legível pelo cliente SFTP do próprio usuário, então não pode ficar junto da chave WireGuard (root-only, `0600`, ver §8). A privada continua nunca saindo da máquina — o invariante 1 do `AGENTS.md` vale igual aqui.
- O registro é um `POST /api/me/ssh-key` restrito à origem `10.66.66.0/24`, idempotente. Não é uma superfície nova de confiança: o IP de origem já identifica o device de forma não falsificável (mesma premissa do Samba guest), um peer só registra chave para si mesmo, e a chave só concede SFTP ao diretório daquele mesmo usuário.
- A chave é aceita e guardada mesmo com `SFTPEnabled=false`, para que ligar o toggle no painel passe a valer imediatamente, sem uma segunda rodada de conversa com o usuário.

**Como o "restrito à origem `10.66.66.0/24`" é implementado — `RemoteIP()`, nunca `ClientIP()`.** O desenho original desta revisão dizia `c.ClientIP()`; está errado e foi corrigido após a revisão de segurança do PR #27. A distinção não é estilística:

- `c.ClientIP()` consulta `X-Forwarded-For`/`X-Real-IP` sempre que o peer TCP for um proxy *confiável*. O `xvpn-server` monta o router com `gin.New()` e **nunca** chama `SetTrustedProxies` (`server/internal/api/server.go:94`); o default do Gin `v1.10.1` é `trustedProxies: ["0.0.0.0/0", "::/0"]` com `ForwardedByClientIP: true` — todo mundo é confiável. Além disso, o `validateHeader` do Gin varre o header da direita para a esquerda e só para num hop não confiável; como nenhum é, ele alcança o índice 0 e devolve a entrada **mais à esquerda** — a que o cliente escreveu. Somado ao `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for` do Nginx (que *acrescenta* em vez de sobrescrever), uma requisição da internet pública com `X-Forwarded-For: 10.66.66.2` faria `ClientIP()` devolver `10.66.66.2`.
- `c.RemoteIP()` lê apenas `Request.RemoteAddr` — o peer TCP real, que nenhum header altera.

Duas consequências de desenho seguem daí:

1. **Um único `gin.Engine` basta.** Um middleware que exige `RemoteIP()` dentro de `10.66.66.0/24` já rejeita, por construção, tudo que vem pelo Nginx (que conecta de `127.0.0.1`). Manter uma segunda árvore de rotas só para o listener do túnel adicionaria superfície de erro — uma rota registrada na árvore errada falha silenciosamente — sem adicionar garantia.
2. **O listener em `10.66.66.1:8080` continua necessário, mas por roteamento, não por segurança.** O cliente instala uma rota `/32` para o IP público do VPS via o gateway original antes de trocar a rota padrão (`addHostRouteException`, `client/internal/platform/linux/engine_linux.go:391`), senão o próprio handshake WireGuard entraria em loop. Como `xvpn.ihuull.com` resolve para **esse mesmo IP**, o HTTPS do painel cai nessa exceção e nunca trafega dentro do túnel — o Nginx sempre veria o IP público doméstico do usuário, jamais um `10.66.66.x`. Por isso a comunicação dos apps desktop usa `*.corp.ihuull.com` (DNS interno → `10.66.66.1`). Nenhum header conserta o painel público; é topologia de rotas. Registrado aqui porque é contraintuitivo e convida a uma "simplificação" que tornaria a rota inalcançável.

> A correção do `SetTrustedProxies` em si é tratada à parte: o mesmo default do Gin já fura hoje os rate limits de login/enroll/waitlist, que contam por `c.ClientIP()` (`server/internal/api/ratelimit.go:74`). É bug presente, não hipótese desta fase.

### 6.10 Monorepo `apps/` e Marketplace alimentado pelo diretório

**Objetivo (Fase 16):** inverter o modelo de publicação do Marketplace. Hoje o admin cria `App` → `AppVersion` → `AppAsset` à mão pelo painel (§6.8); a partir daqui o catálogo passa a ser um **espelho de um diretório versionado no Git**, publicado pelo CI. O painel deixa de ser o lugar onde se publica e vira o lugar onde se controla **quem vê** e **quem baixa**.

**Por que inverter:** publicar hoje é uma sequência de três passos manuais numa UI, sem rastro no Git — não dá para revisar num PR, não dá para reproduzir, e o catálogo pode divergir do que o repositório efetivamente builda. Com o diretório como fonte da verdade, publicar um programa vira "abrir um PR", com o mesmo fluxo de revisão de qualquer outra mudança (`CONTRIBUTING.md`).

#### 6.10.1 Estrutura do `apps/`

```
xvpn/
├── server/                     # plataforma — NÃO é item de catálogo
├── shared/                     # plataforma — NÃO é item de catálogo
└── apps/
    ├── xvpn-client/            # era client/ (Fase 16.1)
    │   ├── marketplace.yaml
    │   ├── go.mod              # module github.com/rootkit-lab/xvpn/client
    │   └── ...
    └── xvpn-chat/              # Fases 19.4 / 20 — messenger (Wails3 + mesmo UI na web)
        ├── marketplace.yaml
        └── ...
```

`server/` e `shared/` continuam na raiz de propósito: são a plataforma que *serve* o catálogo, não itens dele. Uma pasta em `apps/` **sem** `marketplace.yaml` é ignorada pelo sync — é o que permite ter um projeto no monorepo sem publicá-lo.

**Decisão — o module path do cliente não acompanha o diretório.** `apps/xvpn-client/` continua declarando `module github.com/rootkit-lab/xvpn/client`. É uma divergência deliberada entre caminho em disco e module path, não um resíduo de migração incompleta:

| Alternativa | Custo | Decisão |
|---|---|---|
| Renomear para `.../apps/xvpn-client` | Reescreve 11 imports em 6 arquivos `.tsx` (o Wails deriva o caminho dos bindings do **module path**, não do disco), num diretório que é artefato de build gerado e não commitado — churn com risco de quebrar build, sem nenhum consumidor se beneficiando | **Rejeitado** |
| Manter `.../xvpn/client` | Um leitor pode estranhar a divergência ao abrir o `go.mod` | **Escolhido** — nada fora de `client/` importa o módulo (verificado: zero ocorrências), então o module path não é contrato com ninguém; o cliente é um binário, não uma biblioteca |

Se um dia o cliente virar dependência importável de outro módulo do monorepo, a decisão se reabre — aí o module path passa a ser contrato e vale pagar o rename.

**Mesma divergência no `xvpn-chat` (Fase 19.4):** disco `apps/xvpn-chat/`, module path `github.com/rootkit-lab/xvpn/chat`. O Wails gera bindings em `frontend/bindings/github.com/rootkit-lab/xvpn/chat`; alinhar disco e módulo só reescreveria imports gerados, sem consumidor externo.

**Consequência assumida:** com o cliente dentro de `apps/`, ele passa a ter entrada no catálogo — e o struct `App` deixa de ser documentável como "sempre outro software" (§6.8). A página `/download` continua sendo o caminho de **primeira** instalação (quem chega ali ainda não tem VPN nem, possivelmente, login); o marketplace vira o canal de **atualização**.

#### 6.10.2 O manifesto é a fonte da verdade

Cada app publicável declara `apps/<pasta>/marketplace.yaml`. O campo `slug` é a **chave de identidade** no catálogo (`App.Slug`, unique) e, a partir da Fase 37, do **projeto** no forge. A pasta no disco pode diferir (ex.: `apps/xvpn-chat` + slug `xchat`) — o sync usa o slug, não o nome da pasta. Trocar o slug arquiva o app antigo e cria outro. `visibility` (global|restricted) é quem vê (ACL); `network` (public|vpn) é onde lista/baixa; `kind` é o tipo de projeto — ver §6.13 e [`docs/marketplace.md`](./docs/marketplace.md).

Projeto **sem** manifesto em `apps/` (só metadado no xadmin) não entra no sync da loja. O diretório `apps/` continua sendo a fonte da verdade **só** para artefatos distribuíveis.

Dois modos de origem, porque as duas situações reais são diferentes:

| `source` | O que o manifesto declara | Quem resolve versão/SHA-256 | Para quê |
|---|---|---|---|
| `build` | Metadados + qual versão publicar | **O CI**, depois do build, a partir do artefato da GitHub Release | Programas que este monorepo compila (hoje: o próprio `xvpn-client`) |
| `external` | Metadados + `url` + `sha256` fixos no arquivo | Ninguém — já vêm escritos e são verificados no download | Binário de terceiro (ex.: um `.deb` que você quer distribuir aos usuários) |

O modo `external` existe para resolver uma tensão concreta: distribuir binário de terceiro **sem commitá-lo** (invariante 6 do `AGENTS.md`). O manifesto guarda a URL e o hash esperado; o servidor busca e verifica na hora do sync. O hash no Git é o que torna isso auditável — se a URL de origem for adulterada, o sync falha em vez de distribuir o binário trocado.

Se um manifesto `source: build` aponta para uma versão que ainda não tem release publicada, o app é **pulado com aviso** no log do CI, não tratado como erro — o manifesto pode legitimamente entrar na `main` antes da release existir.

O schema é validado no `ci.yml`, de modo que manifesto quebrado **reprova o PR** em vez de quebrar o deploy. É a mesma lógica de mover a falha para o momento mais barato que já se usou no `nginx -t` antes do `reload` (Fase 11).

#### 6.10.3 Publicação: `POST /api/marketplace/sync`

Um endpoint idempotente substitui os três passos manuais de hoje.

- **Corpo = a lista completa de manifestos**, não um delta. É o *full sync* que dá sentido à regra "só aparece no catálogo o que está no diretório" — com deltas, um app removido do repositório sobreviveria para sempre no catálogo por omissão.
- **Autenticação por token de máquina** (`XVPN_PUBLISH_TOKEN`), comparado em **tempo constante** (`crypto/subtle`), ou JWT de `super_admin` para um re-sync manual. Se a variável não existir no ambiente, a rota **não é registrada** — um servidor que não publica não expõe a superfície, em vez de expor uma rota que sempre responde 401.
- **Upsert por `slug`**: cria o que não existe, atualiza o que mudou, não toca no que está igual. Rodar o sync duas vezes seguidas deixa a segunda execução sem nenhuma mudança para aplicar.
- **Assets buscados por URL com verificação de SHA-256 antes de gravar.** Como o storage é content-addressed desde a Fase 11 (§6.8), um re-sync sem mudança de bytes **não baixa nada** — o hash já está em disco.
- **Slug que sumiu do diretório é arquivado (`ArchivedAt`), nunca apagado.** Um job de CI com poder de deletar linha de produção é armadilha: um manifesto renomeado por engano, ou um checkout parcial, viraria perda de dados irreversível. Arquivar é reversível; apagar não. Mesmo espírito da compensação de revogação da Fase 9 e do `removeOrphanBlobs` da Fase 11 — preferir o caminho que erra para o lado recuperável.
- **Guarda anti-SSRF obrigatória** nas URLs de asset: só `https`, rejeitando loopback, faixas privadas e link-local. Sem isso, a URL do manifesto vira um proxy para `127.0.0.1:8080` (a própria API, atrás do Nginx) ou `10.66.66.1` (Samba/FileBrowser, que só existem dentro da VPN) — o servidor buscaria por conta própria um endereço que o atacante não alcança, que é exatamente a definição de SSRF. A validação tem que ser feita **no IP resolvido**, não só na string da URL, senão um DNS que resolve para `127.0.0.1` passa direto.

`App` ganha `Slug` (unique), `Source`, `SourcePath` e `ArchivedAt`.

#### 6.10.4 Painel somente-leitura

- **Remover** as rotas de publicação manual (`POST`/`PATCH`/`DELETE` de apps, versões e assets). O invariante "só se publica pelo diretório" tem que valer **na API** — esconder o botão no frontend não fecha o caminho, já que qualquer admin autenticado continua alcançando a rota direto, sem passar pelo painel.
- **Manter** `GET /marketplace/apps`, o download autenticado e `PUT /marketplace/apps/:id/access`. Quem enxerga um app restrito é decisão **operacional**, não do repositório: a ACL muda com a entrada e saída de pessoas, num ritmo que não faz sentido acoplar a um PR. No xadmin isso é uma tela **ACL**, não misturada com o catálogo.
- `marketplace-page.tsx` (loja) permanece vitrine. O xadmin lista origem (`apps/<slug>` ou projeto só-metadado).

#### 6.10.5 Workflows de CI

| Workflow | Gatilho | O que faz |
|---|---|---|
| `release-client.yml` | tag `xvpn-client-v*` | Builda Linux + Windows, publica na GitHub Release e chama o sync |
| `release-chat.yml` | tag `xvpn-chat-v*` **ou** `workflow_dispatch` (input `tag`) | Idem para o chat. O release-please cria a tag com `GITHUB_TOKEN`, o que **não** dispara o `on: push: tags` — depois de mergear a PR `chore(main): release xvpn-chat`, rode o dispatch com a tag. Sem `.deb`/`.exe` na Release o sync **pula** o app |
| `marketplace-sync.yml` | push na `main` + `workflow_dispatch` | Envia o full sync, com o diff (`created`/`updated`/`unchanged`/`archived`) visível no log |
| `deploy-xvpn-server.yml` | `workflow_dispatch` (`only`, `force`) | Deploy produção (Fase 71.4): SSH ao hub, flag `/maintenance.json`, banner nos shells; job act sobrevive ao restart do `xvpn-server` |
| `cursor-review.yml` | `pull_request` | Review Cursor CLI no checkout do runner + comentário `xg pr comment`. Cloud Agents da Cursor **não** clonam o XGIT. Sem `CURSOR_API_KEY` no ProjectEnv o job faz skip verde — um `CiJob` failed bloqueia merge. Issue [#114](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/114) |

O `workflow_dispatch` do `marketplace-sync.yml` é deliberado: quando o catálogo divergir do diretório por qualquer motivo (servidor fora do ar durante um merge, por exemplo), a correção é re-rodar o sync, não editar o banco à mão.

**Pré-requisito já resolvido:** "Allow GitHub Actions to create and approve pull requests" está habilitado no repositório (`default_workflow_permissions: write`, `can_approve_pull_request_reviews: true`) — era o que travava o `release-please`.

### 6.11 XVPN Social e `xvpn-chat`

**Problema:** o painel é só operação (VPN, arquivos, catálogo). Não há um lugar da organização para as pessoas se verem, seguirem e falarem — e a tela de usuários não serve como diretório social (mistura provisionamento com identidade pública).

**O que é:** uma rede **fechada** dos membros da VPN (intranet, não produto público). Três superfícies, um backend:

| Superfície | Onde | Papel |
|---|---|---|
| `/social/*` | SPA do painel | **rede social** (diretório, perfil, follow, grupos). Integra o chat (mensagem a partir do perfil) sem virar o messenger |
| `ChatSidebar` + `ChatPopouts` | `SystemChrome` em `/my`, `/admin`, `/social` | botão Chat na status bar; contatos RTL no aside direito; conversas em janelas no rodapé (Facebook), sem overlay |
| `/social/messages` | SPA do painel | página cheia do mesmo messenger |
| `apps/xvpn-chat` | marketplace (Go/Wails3) | o **mesmo** frontend React na janela desktop |
| `xvpn-server` | control-plane | identidade JWE, persistência Mongo (SQLite em testes), hub WebSocket |

**Não é:** segundo servidor, porta pública nova, broker MQTT/Redis, rede indexável na internet, E2E encryption (o perímetro é a VPN + JWE; mensagens ficam no Mongo/SQLite). API/WS do messenger: `xchat.corp.ihuull.com`. Rede social: `xgroup.corp.ihuull.com` (feed). Perfil amigável: `xgroup.ihuull.com/<user>` (JWE, sem WS). Marketing messenger: `xchat.ihuull.com` (sem API/WS).

#### Transporte: WebSocket, sempre

Chat e presença são bidirecionais e de baixa latência. Alternativas rejeitadas:

| Opção | Por quê não |
|---|---|
| Polling HTTP | atraso, carga inútil em 19.3+; o painel já sofre com `usePollingData` em listas |
| SSE | só servidor→cliente; typing/ack/envio exigiria HTTP paralelo |
| MQTT / NATS | processo e porta a mais no VPS; overkill para 1–15 usuários |

Hub **in-process** no `xvpn-server` (um node). Endpoint único `GET /api/ws` (upgrade), autenticado no **primeiro frame** JSON `{"type":"auth","token":"<jwe>"}`. Token na query string é proibido: cai no access log do Nginx.

Nginx: `location /api/ws` com `proxy_http_version 1.1`, `Upgrade` e `Connection` **somente nesse path**. O catch-all atual (`server/deploy/nginx/xvpn.conf`) já usa HTTP/1.1 mas não anuncia Upgrade — e não deve passar a anunciar, senão keep-alive do resto da API quebra. Sem linha de firewall nova (§5).

Eventos: `message.new`, `message.ack`, `message.receipt`, `typing`, `presence`, `group.updated`, `call.offer` / `call.answer` / `call.ice` / `call.hangup` / `call.reject` (relay P2P, sem persistir SDP). Histórico e CRUD de perfil/grupo/follow/stories continuam REST paginado — o socket não substitui listagem.

**Mídia (Fase 21):** anexos/áudio/stories em `XVPN_SOCIAL_MEDIA_DIR` (content-addressed, mesmo padrão do marketplace). `Message.Kind` = `text|image|file|audio`. Stories expiram em 24h. Chamadas 1:1 via WebRTC; ICE com STUN público; sem TURN (funciona melhor na VPN `10.66.66.0/24`). Recibos WhatsApp (`MessageReceipt` + `POST /api/social/acks` + `message.receipt`): enviado / entregue / lido; o cliente pode desligar confirmação de leitura. Sem porta nova.

#### Dados e privacidade

- `SocialProfile` (display name, bio, avatar, banner, theme) é **opt-in de visibilidade entre membros**. Avatar/capa só aceitam anexo próprio (`attachment:<id>`). `theme` é um token da paleta do design system (`primary`, `safe`, `xgroup`…) e tinge o layout do perfil. Não inclui `AllowedIP`, chaves WireGuard/SSH, cota, papel de admin.
- Follow é unidirecional (seguir ≠ amizade).
- Posts do xgroup: estrela, comentário (280) e repost (não o próprio). Sem porta nova.
- DM: qualquer membro autenticado pode iniciar thread com outro membro (organização pequena, padrão Workspace Chat).
- Grupo: criador é dono; membros entram por convite do grupo; `admin+` pode dissolver.
- Audit: `social.message` registra ids de thread/remetente, **nunca o corpo**.
- Rate limit de conexões WS e de mensagens por usuário.

#### App `xvpn-chat`

Cliente do protocolo acima, não dono dele. JWE só em memória (mesmo padrão da tela Apps, Fase 12). Não escuta porta, não fala com Samba/FileBrowser, só `https`/`wss` em `xchat.corp.ihuull.com` (exige túnel). Publicação pelo pipeline da Fase 16 (`marketplace.yaml` slug `xchat`, `source: build`, Linux+Windows). Esqueleto no marketplace: `ROADMAP.md` Fase 19.4. Produto (web + desktop): Fase 20.

**Um frontend, três cascas (Fase 20):** o React vive em `apps/xvpn-chat/frontend` (Go / Wails3 / React / Tailwind / shadcn/ui + **SASS** para temas). Desktop = janela Wails. Web = o mesmo UI em (1) **rail direito de contatos** + **janelas de conversa no rodapé** (estilo Facebook, sem modal), acionados pela status bar do `SystemChrome` (todas as rotas autenticadas; tema `inherit`) e (2) página cheia `/social/messages`. Sem iframe, sem segundo SPA, sem FAB, sem chat na landing/login. Uma fachada `chatapi` esconde bindings Wails vs `fetch`+WebSocket.

**Visual:** janela desktop e painel autenticado usam o mesmo color system (`shared/ui`). Temas do messenger: `dark` (default) / `light` / `icq` (opcional). Rail + popouts no painel: `inherit` (herda o `:root` ihuull — já é `watch-face`, não navy). Layout messenger = lista de contatos + conversa + status colorido. `/social` não é substituído pelo chat.

Bump de `APIVersion` quando o WS e os endpoints sociais entrarem — clientes desktop antigos ignoram o socket; o contrato HTTP existente não quebra, mas o campo existe para o chat recusar servidor sem 19.3.

### 6.12 Design system e color system

**Problema:** o painel nasceu navy/azul Workspace; o `xvpn-client` e o `xvpn-chat` usam preto profundo + `--safe`. Tokens e `watch-complication` foram copiados. Qualquer tela nova destandardiza.

**Decisão:** um design system em **SASS** em `shared/ui/`. Os três Vite **importam** — não copiam. Alias `@xvpn/ui` no TypeScript; CSS usa caminho relativo (`shared/ui/scss/…`) porque o resolver do Tailwind v4 não honra alias Vite.

| Peça | Caminho | Papel |
|---|---|---|
| Color system | `shared/ui/scss/_color-system.scss` | Maps `dark` / `light` / `icq` (oklch). Única fonte de hex/oklch |
| `:root` | `shared/ui/scss/_root.scss` | Aplica `$dark` no documento |
| Utilities | `shared/ui/scss/_utilities.scss` | `watch-face`, `watch-complication`, `power-safe`, `icon-well`, `field-glass`, `chrome-bar`, HUD |
| Temas chat | `shared/ui/scss/_themes.scss` | `.xvpn-chat-root[data-chat-theme]` |
| Tailwind v4 | `shared/ui/css/tailwind-bridge.css` | `@theme inline` → `bg-background` etc. |
| Primitivos | `shared/ui/react/` | `ShellFace`, `ProductHeader`, `ProductMark`, `IconButton`, `Complication`, `StatusDot` |
| Catálogo | `shared/ui/COMPONENTS.md` | O que reusar / o que não copiar |

**Regras (não negociáveis):**

1. Cor nova ou mudança de token → só `_color-system.scss`. Proibido segundo `:root` com oklch no app.
2. Toda superfície de produto = `watch-face` + `watch-vignette` (`ShellFace`, `SystemChrome` **ou** landing `/`). Sem fundo `bg-background` plano paralelo.
3. Card = `watch-complication` + `rounded-[18px]`–`[22px]`. Ícone de ação = `icon-well` / `IconButton` filled. Input = `field-glass`. Header/footer = `chrome-bar`.
4. Tipo: Outfit (`--font-display`). Labels de complication: `hud-label` (10px, tracking 0.14em). `hud-mono` só se o contexto for terminal.
5. `--safe` / `power-safe` = ativo / online / “meu” / túnel. CTA de marca = `btn-glow` (`--primary`). Não inventar outro verde.
6. ICQ e `light` são **opções** do messenger, nunca identidade do painel, landing ou de app novo.
7. shadcn (Button, Input, Dialog, DataTable) continua **por app** (React 18 vs 19). Estilo deles **usa as classes canônicas** — proibido `rounded-md` + `bg-primary` plano.
8. Landing pública (`/`), `/my`, `/admin`, `/social` e logins **seguem o mesmo sistema**. Sem paleta marketing paralela.

Skill: `desktop-app-ui`. App intranet novo: `new-intranet-app` passo UI aponta para `shared/ui`, não “copiar CSS do client”.

### 6.13 Crescimento da plataforma (decisão — Fase 33+)

**Não fatiar o `xvpn-server` em vários binários agora.** Um VPS, um Nginx compartilhado, um JWE, um deploy. O custo de N systemd + N Mongo + N pipelines supera o ganho enquanto o time é um. O caminho certo é **monólito modular**: pacotes Go por produto (`internal/driver`, `internal/marketplace`, social, auth), SPA roteada por `Host`, um binário. Binário separado só quando um produto precisar de ciclo de release ou escala próprios.

**SSO: `xauth.ihuull.com` (mesmo processo).** Login central emite o JWE já existente (`aud` por app, issuer `https://xauth.ihuull.com`; `https://xvpn.ihuull.com` ainda é aceito na leitura). Cookie `Domain=.ihuull.com` (Secure, HttpOnly, SameSite=Lax) cobre os públicos e também `*.corp.ihuull.com`. Depois do login o xauth faz POST `/api/auth/session` no host de destino (form, return allowlist) para plantar o cookie lá — senão o painel vê `/auth/me` 401 e devolve ao xauth. "Continuar como" no xauth navega para `GET /api/auth/handoff-continue` (só nesse host, só `Sec-Fetch-Dest: document`), que emite um ticket opaco de 60s e redireciona a `/api/auth/redeem` no destino — o JWE não vai no corpo nem no `localStorage`. Portais sem permissão recebem 403, não um segundo cadastro. Enroll WireGuard **continua** em `xvpn.ihuull.com`. Desktop: token só em memória, sem cookie. Sem processo/porta novos.

**`/admin` (Fase 35+) mora só em `xadmin.corp.ihuull.com`.** A SPA monta `AdminShell` **apenas** nesse host. `xvpn.ihuull.com/admin` redireciona ao corp (enroll/portal continuam públicos). A SPA **não** monta admin em `xchat.corp`, `xgroup.corp`, `corp`, marketplace, xdriver nem nas landings — `/admin` nesses hosts também vai ao xadmin. Alias legado `vpn.ihuull.com` vira `xvpn.ihuull.com` no return do SSO. Não nascer `admin.marketplace` público. A UI se parte: Core, Marketplace (Catálogo ≠ ACL), XGIT, Compute, DNS, Serviços, XGroup, XDriver, IAM. Papéis ganham *escopo de produto* — um admin da loja não mexe em peers WireGuard. `super_admin` vê tudo. Operar o console **exige VPN**.

**Mapa de hosts (o que está certo / o que falta):**

| Produto | Público (marketing / portal) | Intranet (app) | Cliente desktop | Estado |
|---|---|---|---|---|
| Marca ihuull | `ihuull.com` / `www` | — | — | Landing. Logo principal: `shared/ui/brand/` |
| xvpn | `xvpn.ihuull.com` | — | `xvpn-client` | Portal de produto (chrome tipo loja) + enroll. Sem console |
| xadmin | — | `xadmin.corp` | — | Console geral. Só VPN. §6.14 |
| marketplace | `marketplace.ihuull.com` | — | — | Loja. `kind` + `network` + `visibility`. ACL no xadmin |
| xchat | `xchat.ihuull.com` (marketing) | `xchat.corp` | `xvpn-chat` | Correto |
| xgroup | `xgroup.ihuull.com` (landing + `/:user`) | `xgroup.corp` + `/social` no painel | — | Perfil público com JWE; feed no corp. App web; desktop só se o messenger não bastar |
| xdriver | — (público 444) | `xdriver.corp` | atalho no client | Só VPN. Sem FileBrowser |
| xauth | `xauth.ihuull.com` | — | — | Login único no mesmo `xvpn-server`. Cookie `.ihuull.com` |
| xgit | — | `xgit.corp` | — | Smart HTTP do forge. Fase 40 |
| xcodespaces | — (sem landing pública) | `xcodespaces.corp` + `cs-<id>.corp` | — | Editor rápido (49) + VS Code remoto (50). Sem A público |
| ihuu.com | parking AWS | — | — | Não usar no Nginx |

**Padrão obrigatório de app** (`marketplace.yaml` + skill `new-intranet-app`):

1. **server** — API no monólito (`/api/<slug>/` ou paths já existentes) + `aud` JWE.
2. **portal** — hostname público (landing) e/ou `*.corp` (app). Sem A público para `corp`.
3. **client** — opcional (Wails). Se existir, um `marketplace.yaml`, gate VPN se o app for `network: vpn`.

Logo: o chrome de sistema (`ProductHeader`) mostra só o mark do produto + nome (XVPN, XGROUP, …) e as ações da direita. Wordmark ihuull não entra no header — título da rota fica no template do app (`PageHeading`). Marks em `shared/ui/brand/` (azul xvpn, verde xchat, magenta xgroup, laranja xdriver, ciano marketplace, teal xgit, violeta xcodespaces). Não copiar chrome por SPA.

**Nomenclatura de produto (obrigatória na UI).** Slug de código (`ProductId`, `marketplace.yaml` `slug`, JWE `aud`, pasta) é **sempre minúsculo**. O lockup do header e o `name` do catálogo usam a caixa do produto:

| Slug | Lockup (label / kicker) | Vitrine (`productDisplayName`) | Onde |
|---|---|---|---|
| `xvpn` | XVPN / Client | XVPN Client | portal, `xvpn-client` |
| `xchat` | XCHAT / Client | XCHAT Client | messenger web + desktop |
| `xgroup` | XGROUP / Social | XGROUP Social | `/social`, `xgroup.corp` |
| `xdriver` | XDRIVER / Drive | XDRIVER Drive | `xdriver.corp` |
| `marketplace` | Marketplace / Store | Marketplace Store | `marketplace.ihuull.com` |
| `xadmin` | XADMIN / Console | XADMIN Console | `xadmin.corp` |
| `xgit` | XGIT / Forge | XGIT Forge | `xgit.corp` — waffle se `ProjectMember` ou ACL do app |
| `xcodespaces` | XCODESPACES / IDE | XCODESPACES IDE | `xcodespaces.corp` — waffle se `ProjectMember` ou ACL do app. Fases 49–50 |
| `xcontainers` | XCONTAINERS / Compute | XCONTAINERS Compute | `xcontainers.corp` + UI xadmin; FQDN público `*.container`. Fase 72 |
| `ihuull` | ihuull / plataforma | ihuull | landing da marca |

Fonte: `shared/ui/react/products.ts`. Header autenticado: waffle de apps **sempre** + ícone Settings (prefs **deste** app) + pílula da conta (username + papel). Conta (perfil/senha) fica no menu da pílula, não no Settings. Scrollbar canônica em `shared/ui/scss/_utilities.scss` (`ihuull-scrollbar`) — não reinventar por SPA.

**Marketplace — apps públicos vs VPN:** `visibility` (quem, ACL) ≠ `network` (onde). `network: vpn` só lista/baixa de dentro do túnel ou de `*.corp`. `network: public` aparece na loja pública com JWE (nunca anônimo).

**Testes Go:** a matriz RBAC não pode recriar SQLite+login por rota. Fixture **por papel**; `t.Parallel` só entre papéis. Não “separar o server” para o teste ficar rápido.

### 6.14 xadmin (console intranet)

**Problema:** `/admin` em `xvpn.ihuull.com` fica na internet. Enroll e portal já são públicos; operação (peers, IAM, DNS, loja, shares) não precisa ser.

**Decisão:** produto `xadmin`, host `xadmin.corp.ihuull.com`, Nginx `listen 10.66.66.1:443` + `allow 10.66.66.0/24; deny all`. JWE `aud=xadmin`. Cookie `.ihuull.com` (xauth já cobre `*.corp`). Sem A público. Sem binário novo.

Sidebar (escopos entre parênteses) — padrão **Dashboard · recursos · Configurações** por produto. Grupos (#48/#54):

**INFRA**
- XVPN (`core`) — Dashboard · Dispositivos · **Configurações** (tabs: Gerais · Models · Backups · Assistente). Redirects `/admin/models` e `/admin/backups` → tabs. Transporte WG (peers, enroll, exit). **Sem** Lista de espera (foi para CLIENTES). **Sem** Redes (XHUB).
- XHUB (`hub`) — **Redes** (`/admin/networks`: CIDRs, membership, `NetworkRule`). Escopo IAM `hub` (Fase 76.1).
- DNS (`dns`) — Dashboard · Intranet · Zonas · Configurações.
- XGIT (`forge`) — Dashboard · Repositórios (`/admin/xgit/repos`) · Configurações. App de sistema em `xgit.corp`.
- Compute (`compute`) — Dashboard · Servidores · Configurações. Inclui **XEC2** (VMs KVM) e **XVDI** (estações `/admin/xvdi/workspaces` · Images — golden `ami-xvdi-*`; API `/api/v1/xvdi`).
- XMONGODB / XREDIS / XMQ / XLB (`managed`) — cada um com Dashboard · Instâncias · Configurações. Detalhe runtime em `/admin/services/:slug`.
- XCONTAINERS (`containers`) — Dashboard · Instâncias · Configurações (quotas/allowlist/service token LLM). Env por instância ≠ settings do produto.
- Marketplace (`marketplace`) — Catálogo · **ACL da loja** (ACL ≠ IAM).
- XGROUP / XDRIVER — Dashboard · recurso · Configurações.

**NEGÓCIO** (scope `business`)
- CLIENTES — Dashboard · Clientes · Lista de espera · Configurações. Waitlist aprovada provisiona `Client(prospect)`.
- PLANOS — Dashboard · Planos · Configurações.
- BILLING — Dashboard · Faturas · Configurações (stub até 2027-Q1 / #57).

**PLATAFORMA**
- **IAM** (sem product) — Dashboard · Usuários · Papéis · Auditoria · Configurações. Plataforma; não misturar com ACL de catálogo/repo.

Regra: **Configurações = política do produto**; lista/ops = recursos; runtime (env/portas) no detalhe da instância. **IAM ≠ scopes ≠ entitlements ≠ ACL** (§6.7). Não centralizar BitLaunch/CF/Forge dentro de XCONTAINERS.

Mark em `shared/ui/brand/`. Skill `new-intranet-app` + linha no §5 **antes** do Nginx.

### 6.15 Forge (paridade GitLab no stack ihuull)

Não instalar GitLab CE. O xadmin é o forge; features mapeiam para o que já existe.

| Feature GitLab | Onde no ihuull |
|---|---|
| SSO / membros | xauth + IAM + `OrgMember` / `ProjectMember` (Fase 58 + 37) |
| Organização | `ForgeOrganization` + times. Path canónico `<org>/<slug>` como no GitHub. Org seed **`xcorp`**. Sem hostname `xcorp.corp` |
| Issues, labels, assignees, milestones | XGIT (`Issue` + `Milestone` no Mongo, Fases 46/46.1). Activity social continua no XGROUP — post = link, não o tracker |
| Projects (board/table) | XGIT (`WorkProject` / `WorkItem` no Mongo, Fase 46.1). Não é o `Project` do forge (repo). Itens apontam para issue/PR ou draft |
| Discussão ao vivo / review | XCHAT (thread por MR e por issue; skill `chat-chrome`) |
| Wiki | XGIT aba Wiki (markdown no bare, Fase 61). LFS / artifacts / job logs: XDRIVER `project-<org>-<slug>` |
| Releases / deb-exe-apk | Marketplace (`AppVersion` / `AppAsset`) |
| Packages (GitHub Packages) | XGIT no mesmo host. Kinds: npm, PyPI, generic (45.1–45.3); Maven, NuGet, RubyGems (59). URL `/api/packages/:org/:slug/<kind>`. Auth = JWE Bearer ou Basic (senha = JWE) — o equivalente do PAT. Publish via Actions (`.xvpn-ci.sh`, templates da 42.2). Sem npmjs/PyPI.org/Maven Central. Container = Fase 60 |
| Security and quality | Aba no repo (Fase 62): policy, advisories, reporting, Dependabot, code scanning, secret scanning |
| Agents | Aba no repo (Fase 63): sessões do agente ihuull (não Copilot). Lista Created by me / Needs attention |
| Audit | IAM `/admin/audit` |
| Git | `internal/forge`: bare em `/opt/xvpn/data/git/<org>/<slug>.git`; smart HTTP `https://xgit.corp.ihuull.com/<org>/<slug>`. Auth: Basic (usuário + JWE) ou Bearer. Sem `git://` público. Sem shell SSH. Sem path plano `/<slug>` |
| Protected branches | Modelo `ProtectedBranch` no projeto (`main`/`master` no create). Developer faz push; maintainer+ em branch protegida. MR (Fase 41) é o caminho de merge |
| CI/CD | Pipeline no xadmin; **runners** = peers WG com label `runner` (não no PID do `xvpn-server`). Artifacts → XDRIVER |
| Pages | Nginx + blob em `https://pages.corp.ihuull.com/<org>/<slug>/` (Fase 61). **Não** `<org>.pages.corp`. Hostname em §5 |
| Editor web (arquivo único) | Monaco no blob `/edit` do XGIT; salvar = commit (ou branch + PR se a ref for protegida). Fase 48 |
| Codespaces / IDE | App `xcodespaces.corp`: editor rápido Monaco (Fase 49) + codespace Docker / openvscode-server / clone de `<org>/<slug>` (Fase 50 + 58, §3.6). `xcs-detect` (64) lê o clone e sugere langs/comandos/portas. Sem shell no host |
| Container registry | `registry.corp` + `registry:2` em `127.0.0.1:5000`. Sem Harbor |

Um projeto = um par `<org>/<slug>` (Fase 58). Pode espelhar um `App.Slug` do marketplace. Regras (branch protegida, quem mergeia, `network`, `visibility`, runners) vivem no projeto. Paridade “todas as features” é meta de ciclo (ROADMAP 58 → 64), não um checkbox. Arquivos do projeto (artifacts) ficam em `/opt/xvpn/data/projects/<org>/<slug>` (`XVPN_DRIVER_PROJECTS_DIR`), expostos no XDRIVER — não no FileBrowser e, nesta fase, sem share Samba `[project-*]`. Sem fallback para slug plano: o stack ainda não está 100% em produção.

**Organização (Fase 58).** Toda superfície do XGIT é `<org>/<slug>`, igual ao GitHub (`rootkit-lab/xvpn`). Modelo: `ForgeOrganization` + `OrgMember` + `OrgTeam`. Org ≠ `SocialGroup` (XGROUP) ≠ `Project` (repo). Seed obrigatório: org **`xcorp`**. Membro seed: a conta do operador (além do owner admin). Times: `exemplos` → `packages` (hello-*) e `workflows` (templates CI). Produtos `xvpn-client` e `xchat` pertencem à `xcorp`. Bare: `/opt/xvpn/data/git/<org>/<slug>.git`. Clone: `https://xgit.corp.ihuull.com/<org>/<slug>`. UI: `xgit.corp/<org>/<slug>/…`. Codespace e seed **só** falam esse path — sem redirect de `/hello-js`, sem bare plano. Sem hostname `xcorp.corp`. Sem A público.

**Console XGIT (Fase 43.1 + 58).** Dois hosts: **xadmin** lista **todos** os repos (`GET /api/projects?scope=all`, viewer+) em `/admin/xgit` e configura o forge; **xgit.corp** é a home do usuário (Overview, Repositórios, Packages, Stars) e o detalhe Code / Issues / Pull requests / Projects / Packages / Actions / Wiki (61) / Security (62) / Agents (63) / Settings. Lista do membro: `scope=mine`. App no catálogo (`slug=xgit`, restricted, vpn): ACL em Marketplace. Waffle **Seus apps** se `ProjectMember` **ou** `AppAccess` **ou** `OrgMember`. `member` no xadmin é redirecionado a `xgit.corp`. Discussão de MR/issue abre o XCHAT no chrome. `/admin/projects*` redireciona. Sem GitLab CE.

**Issues (Fase 46).** `Issue` first-class no Mongo (número por projeto, labels, assignees, open/closed). Aba no detalhe do repo. Comentários na página da issue (`GET/POST …/issues/:n/comments`); threads `Kind=issue` não aparecem no messenger XCHAT. XGROUP só anuncia (link de volta). Guest lê; reporter+ cria/comenta.

**Issues GitHub-like + Projects (Fase 46.1).** Superfície da lista no estilo GitHub: sidebar (Assigned/Created/Mentioned), `New issue` numa rota própria (`/:slug/issues/new`) com Write/Preview e sidebar (assignees, labels, milestone). `Milestone` first-class. **Projects** é outro modelo (`WorkProject` + `WorkItem`) — não colide com o `Project` do forge (o repo). Aba no repo; layouts table/board; templates Kanban / Table / Bug tracker. Item = issue, PR ou draft. Sem Insights/Workflows/Roadmap com datas nesta fase. Sem import do GitHub Projects.

**Pull requests GitHub-like (Fase 47 + 47.1).** A Fase 41 entrega o modelo + merge. A 47 entrega o esqueleto: Conversation / Commits / Files changed, checks da CI no header, review Approve/Request changes, popover **Code** (aba Local). API `mrs` pode permanecer; o rótulo da UI é Pull requests. **Residual (47.1):** fluxo Compare → Create PR (`/:org/:slug/compare`), página `commit/:sha` + links clicáveis, descrição Markdown + autolinks — ver `ROADMAP.md` Fase 47.1. Backend parcial: `forge.CompareCommits` / `DiffUnified`.

**Editor web (Fase 48).** Monaco no blob. Salvar = diálogo de commit no servidor (autor = JWE). Branch protegida + papel sem push direto → criar branch e abrir PR (mesmo fluxo do GitHub). `PUT /api/projects/:slug/contents`. Limite ~2 MiB; binário não edita.

**XCODESPACES — editor rápido (Fase 49).** Produto `xcodespaces`, host `xcodespaces.corp.ihuull.com`, `aud=xcodespaces`, Nginx só `10.66.66.1:443`. Equivalente ao **github.dev**: worktree em `/opt/xvpn/data/codespaces/…` (bare intocado), tree + Monaco multi-tab + commit/push + abrir PR. Entrada: popover Code → aba XCODESPACES. Sem terminal, sem toolchain. Guest/reporter read-only. Permanece como caminho sem container.

**XCODESPACES — remoto (Fase 50).** O Create de verdade (estilo GitHub Codespaces): helper sobe um **container Docker**, faz **`git clone`** do slug (smart HTTP `xgit.corp`, token de curta duração) para o volume do workspace, e serve **openvscode-server** em `https://cs-<id>.corp.ihuull.com` (proxy Nginx → `127.0.0.1:19000–19007`). Terminal, LSP e Git do VS Code rodam **dentro** do container. Idle-stop; teto de concorrência no VPS. **Não** é KVM. **Não** é bash na 22. Decisão e invariantes: §3.6.

**XCODESPACES — DX (Fase 51).** Imagem `ihuull/codespace` (FROM openvscode + Go/Node) + `.devcontainer/devcontainer.json`. Tema **ihuull Dark** (tokens SASS) e Welcome XCODESPACES. Clone em `/home/workspace/project` (HOME do IDE fora do Git). Extensão **nossa** (`ihuull.codespace`): generate commit (Conventional Commits, usuário confirma) + proxy LLM. Roda no Node do openvscode — proxy em `https://cs-<id>.corp` com o token Git do workspace (cookie SSO não existe no extension host). Proxy LLM no monólito: GLM (Zhipu / OpenAI-compatível), OpenAI, Anthropic, `base_url` allowlist. GLM-4.7+ liga thinking por default — o proxy manda `thinking.type=disabled` (exceto GLM-5.3) e lê `content` ou `reasoning_content`. **Provedor e key** em xadmin → Settings (singleton `CodespaceSettings`; GET write-only). ENVs de app no XGIT (`/:slug/settings` → **Codespaces**) entram no Create; key de LLM **não**. Sem Continue, sem Copilot oficial, sem `docker.sock`. §3.6.

**XCODESPACES — agente (Fase 52).** O chat nativo CHAT/COPILOT EDITS do OpenVSCode **não** é o produto. A extensão mostra o chat ihuull à direita (`viewsContainers.secondarySideBar`; a imagem patcha o 1.98 para aceitar esse container), com modos Agent/Ask/Debug/Plan, seletor de modelo e timeline Cursor-like (Thinking + cards de tool), desinstala Copilot/Continue/Cline se o usuário instalar, e injeta `AGENTS.md` (ou contrato ihuull se o clone não tiver) + `CONTRIBUTING.md` + catálogo de `.cursor/skills` + `.cursor/rules`. Completions com `tools` (inclui `glob`); o loop (read/edit/term) corre no container (teto 24; no teto resume sem tools), path só no clone, write/term com confirmação (**Sempre** grava auto-apply só nas edições). Identidade Git do dono (`username@corp.ihuull.com`) no clone — sem isso o Source Control recusa commit. Allowlist de argv no terminal (`git --no-verify` bloqueado). Sem loop de tools no `xvpn-server`. §3.6.

**XCODESPACES — composer e mapa (Fase 53).** `@` anexa arquivo, `#` anexa git/docs/pasta, `/` dispara comando (palette). Terminal do agente em background no container (não no host). CLI `xcs-analyze` (Go) gera o mapa do módulo para o LLM. Extensões Open VSX bakeadas (Go, ESLint, Prettier, Markdown, YAML). Sem Marketplace Microsoft. §3.6.

**XCODESPACES — Review e artifacts (Fase 54).** O chat não dumpa stdout no feed: comando/grep vão para `.cursor/agent/<id>.log` (ou `/tmp/xcs-agent` se o clone não der). Painel **Review** lista `write_file`/`apply_patch` do turno (+/−); **Stop** aborta LLM e jobs. Status `Editing <ficheiro>` e `Waiting for shell`. Composer `$term`/`$jobs`. Hooks Cursor (`.cursor/hooks.json`) só inspecionados — sem executar bash. §3.6.

**XCODESPACES — Python, espera e MCP (Fase 55).** O agente **aguarda** o terminal (stdout entra no próximo turno). `python3` na imagem; variáveis só pelo campo `env` (não `KEY=valor` no argv). Skills bakeadas `python3` e `mcp`. MCP stdio no container: **think**, **memory**, **docs** (GET https allowlisted). Sem fork: Create = clone do slug `xgit.corp` no volume. §3.6.

**XCODESPACES — demo ports (Fase 56).** O painel Ports do OpenVSCode (“Forward a Port” para a internet) **não** é o produto. Preview na intranet: hostname `demo-<nome>.corp.ihuull.com` (um rótulo; cert `*.corp`) aponta para o VIP `10.66.66.254` no `wg0`. O helper grava o A em `/etc/xvpn/demo.hosts` (`addn-hosts=` no `xvpn-corp.conf`). `systemctl reload` só manda SIGHUP: o dnsmasq 2.92 relê addn-hosts, **não** `host-record=` em `/etc/dnsmasq.d/` — por isso o preview voltava ao landing em `.1:8080` após cada Start. `address=/demo-…/` também perde para o catch-all `address=/corp.ihuull.com/10.66.66.1`. Arquivo `.hosts` **não** pode viver em `/etc/dnsmasq.d/` (Ubuntu lê tudo como config e o start falha). DNAT TCP/UDP `:*` do VIP para o IP docker0, só origem `10.66.66.0/24`; 80/443 no VIP ficam no nginx offline. Não é DNAT em `10.66.66.1`. Processo no container escuta `0.0.0.0`. Sem A público, sem ufw, sem `--network=host`. §3.6 / §5.

**XCODESPACES — canário Flask (Fase 57).** Repo playground **`teste`** no XGIT (owner **`rootkit`**) inclui `web/flask/app.py` + `scripts/demo-flask.sh` escutando **`0.0.0.0:8080`**. Imagem bakeia `python3-flask` + `iproute2`. Terminal: spawn no PTY ao vivo. Aba **Ports** em `viewsContainers.panel` (não no Explorer); URL `demo-*` completa; Abrir via `window.open` no clique. Chat na auxiliary bar. CI monorepo: path filters por módulo (`server` / `web` / `chat` / `client` / `marketplace`) no job `changes` do `ci.yml` (Windows cross-compile só no push da `main`). §3.6.

**Smart HTTP (Fase 40 + 58).** Pacote `git` no VPS (`git-http-backend`). `git clone https://xgit.corp.ihuull.com/<org>/<slug>` só com VPN (Nginx `10.66.66.1:443` + `allow 10.66.66.0/24`). Git CLI: Basic com usuário + senha da conta (ou JWE). Guest/reporter clonam; developer faz push; `main`/`master` (e outros padrões) exigem maintainer+ ou escopo `forge`. Path plano `/<slug>` **não** existe. Fora da VPN o nome não resolve (sem A público) e o Nginx recusa. Sem porta 9418/`git://`.

**Merge requests (Fase 41).** MR no Mongo; UI no xadmin (`/admin/xgit/:slug/mrs/:iid`). Abrir cria uma thread XCHAT (`DirectThread.Kind=mr`, sem colidir com DM 1:1) e um post no XGROUP do projeto (comentários = issue). Merge no servidor (`git worktree` + `--no-ff`) respeita protected branch: developer abre; maintainer+ (ou `forge`) mergeia em `main`/`master`. Sem GitLab. Chat no chrome (status bar + rail + popouts), sem FAB/modal.

**CI (Fase 42).** Push (receive-pack) e merge de MR enfileiram `CiJob`s. O agent `xvpn-runner` (binário separado, systemd no peer `role=runner`) reclama o job em `http://10.66.66.1:8080/api/ci/*` — só VPN (`RequireVPN`); Nginx público (127.0.0.1) cai. Token do runner gerado no detalhe do MeshServer, uma vez. Clone no agent com Basic `runner:<token>` (só fetch). O claim inclui `packages_token` só se o script/YAML menciona `XVPN_PACKAGES_TOKEN` e o actor existe: JWE `aud=packages` + `repo=<org>/<slug>`, TTL 2h, rejeitado fora desse registry — vale também para **`registry.corp`** (pull/push de imagens de app; handler em `registry_handler.go`). Sem fallback para owner. O runner exporta o env — o script nunca interpola o token (Fase 59). Log/artifact em `/opt/xvpn/data/projects/<org>/<slug>/ci/<n>/` (XDRIVER). Sem porta nova. Sem job no PID do `xvpn-server`.

**Actions (Fase 42.1 + 69.7).** UI no XGIT no estilo GitHub Actions (sidebar de workflows, lista de runs, detalhe com grafo). Abrir MR como developer (sem `forge`) cria o run em `awaiting_approval`; maintainer+ **Approve and run** → `pending`. Runner não reclama run aguardando aprovação. Re-run cria um run novo. Sem caches/métricas. **69.7 `[x]`:** `GET /api/projects/:org/:slug/jobs` usa contrato paginado (`page`/`per_page`/`total`, default 25, máx. 100) + `exclude_in_progress` para histórico sem duplicar *Running now*; UI com `PaginationBar` e `?page=` na URL; filtros (workflow/status/branch/event) preservados.

**New workflow (Fase 42.2 + 59).** `/:org/:slug/actions/new?category=deployment` é a galeria do GitHub Actions (categorias + cards). `GET /api/ci/workflow-templates` e `POST /api/projects/:org/:slug/workflows` gravam YAML em `.github/workflows/` (Fase 69) ou legado `.xvpn-ci.sh`. Categoria **Publish a package**: npm / PyPI / Maven / NuGet / RubyGems contra `xgit.corp` (JWE no runner, nunca no script).

**Multi-workflow Actions (Fase 69 + 71).** Paridade de **execução** com o GitHub Actions do monorepo. Workflows = **só** `.github/workflows/*.yml` (mesmo YAML; sem `.sh` paralelo). Em push/MR/tag o forge descobre os ficheiros, casa o `on:` e enfileira um `CiJob` por workflow. O peer `xvpn-runner` executa com **[`nektos/act`](https://github.com/nektos/act)** (o mesmo motor do act_runner Gitea/Forgejo) — `uses:`, `run:`, `services:`, matrix no subset suportado pelo act. Claim devolve `workflow_path` (ex. `.github/workflows/ci.yml`) + evento. Sem portar pipelines para shell. Secrets = env/`--secret` do peer (`ProjectEnv`), não GitHub Secrets. `release-please` continua a action oficial no YAML; o forge só precisa de token/API equivalentes no runner (69.4). **Gap vs GitHub (Fase 71.0):** `required_status_checks` hoje são nomes de **workflow** (1 status por YAML); no GitHub costumam ser nomes de **job**. Path filters no `ci.yml` (job `changes`) aceleram PRs sem mudar esse modelo. Paridade de checks por job = `ROADMAP.md` Fase 71.0.

**XCODESPACES — publish DX (issue #79).** Imagem `ihuull/codespace:<ver>` no host + `registry.corp.ihuull.com/xcorp/xvpn:codespace-<ver>` via `server/deploy/codespace/build-push.sh` ou Action `codespace-image` (SSH no host; sem DinD). Distinto de `ci-*`. Recreate ≠ restart. Runbook: `docs/runbooks/codespaces.md`.

**CI base image (Fase 71.1).** Imagem slim em `registry.corp.ihuull.com/xcorp/xvpn:ci-<tag>` — **não** reutilizar `ihuull/codespace` (OpenVSCode + extensões). Dockerfile canónico: `server/deploy/ci/Dockerfile`. Conteúdo espelha `.github/workflows/ci.yml`: Ubuntu LTS compatível com `act`, Go 1.25, Node 22, `build-essential`, GTK/WebKit (client/chat Wails), `python3-yaml`, `task@v3.52.0` e `wails3` bakeados no `PATH`. O runner mapeia `ubuntu-latest` via env `XVPN_ACT_PLATFORMS=ubuntu-latest=registry.corp.ihuull.com/xcorp/xvpn:ci-<tag>` → `act -P …`. **Auth em dois níveis:** (1) **pull da base no host** — `docker login registry.corp` persistente no peer (PAT de serviço/operador; não por job); (2) **push/pull de imagens de app no workflow** — `XVPN_PACKAGES_TOKEN` (mesmo JWE `aud=packages`). Sem DinD nos jobs YAML (`docker build` dentro do container `act` fora de escopo 71.1); primeiro publish = build no host do runner (runbook `docs/runbooks/xgit-runner.md`). Sem `docker.sock` em codespaces (§3.6 inalterado).

**CI por repositório (Fase 71.2).** Cada project pode definir `act_platforms` (Settings → Actions): lista `runs-on=imagem` devolvida no claim CI e preferida pelo `xvpn-runner` sobre o fallback global. Build genérico: `server/deploy/ci/build-push-repo.sh <org/slug> <tag>` (Dockerfile em `.github/ci/` ou `server/deploy/ci/`). Concorrência: `XVPN_RUNNER_WORKERS` (default 1, teto 8) no peer — claim atómico `pending→running`.

**Packages (Fases 45 + 59).** Registry no estilo [GitHub Packages](https://docs.github.com/en/packages): o artefacto vive **ao lado do código** no `<org>/<slug>`. Auth = JWE (o PAT do GitHub). Maven: `https://xgit.corp.ihuull.com/api/packages/<org>/<slug>/maven` (`settings.xml` + `mvn deploy`, SNAPSHOT ok). npm: `…/npm/`. PyPI Simple: `…/pypi/simple/`. NuGet: `…/nuget/index.json`. RubyGems: `…/rubygems/`. Generic: upload multipart. Containers em `registry.corp.ihuull.com` (`registry:2`, Fase 60). UI da aba Packages: empty state “Get started” com um card por registry (como o GitHub).

**Pages e Wiki (Fase 61).** Pages = blob estático em `pages.corp.ihuull.com/<org>/<slug>/` (disco `/opt/xvpn/data/pages`, Nginx só wg0). Fonte: `docs/`/`public/` do default branch ou artifact CI (`POST /api/projects/:org/:slug/pages`). Wiki = `refs/xgit/wiki` no bare (`GET/PUT /api/projects/:org/:slug/wiki/:page`, Home.md = `#1`). Sem FileBrowser, sem segundo social, sem `<org>.pages.corp`.

**Security and quality (Fase 62).** Aba `/:org/:slug/security`: Findings (deps / code / secret) + Reporting. Policy = `SECURITY.md`. Private report = issue `restricted` ao maintainer. `SecAlert` no Mongo. CI parse (`npm audit`, `govulncheck`, `gosec`). Secret scan no receive-pack (rejeita chave privada). Sem SaaS. **Catálogo de findings verificados:** forge `rootkit-lab/vulns` (Fase 73.2); skill `vulns-catalog`; export JSON → PR sanitizado.

**Agents (Fase 63).** Aba no repo (entre Pull requests e Actions): sessões do agente ihuull — Created by me, Needs attention, Active/Completed. Não é Copilot. A sessão vive no codespace (Fases 52–55); o XGIT só lista e abre.

**Detect + Ports (Fase 64).** CLI Go `xcs-detect` (stdlib, sem rede) no clone: linguagens, manifests, receitas de start (`npm start`, `go run`, `python3 -m flask`, `cargo run`) e portas candidatas. A aba Ports e os exemplos `hello-*` usam isso — exemplos reais, não só tarball. Estende `xcs-analyze` (53); o `xvpn-server` **não** lê o workspace.

**Serviços gerenciados (Fase 43).** `ServiceInstance` no xadmin (`/admin/services`, produto `managed`). Local: `xvpn-user-provision svc-apply` (JSON stdin) instala pacote/unit com bind só `10.66.66.1` ou `127.0.0.1`. Malha: `xvpn-svc-agent` (root no peer `mesh`/`runner`) polla `GET /api/svc/desired` em `10.66.66.1:8080` — `RequireVPN` + token do host. DNS `svc-<slug>.corp.ihuull.com` no apply. Mongo gerenciado usa porta ≠ 27017. Redis/Rabbit **não** reabrem o hub do XCHAT (§6.11). LB só intranet (sem porta pública nova no §5). `deploy-xvpn-server` não instala o agent.

### 6.16 Compute (malha XVPN + BitLaunch opcional)

Produção: **dedicated bare-metal** Namecheap Phoenix `66.29.147.100` (`nc-ph-3726`, Supermicro `SYS-5039MC-H12TRF`, `systemd-detect-virt=none`). O xadmin lista, rotula e provisiona. BitLaunch continua como **API de create/destroy de VPS** quando houver conta activa; o nó de produção **não** depende dela para existir (pode aparecer `used=0` na API enquanto o metal segue online — reconciliar inventário; [#118](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/118)).

**Produção (single-node dedicated):**

| Nó | IP | Papel | Função |
|---|---|---|---|
| `control` | `66.29.147.100` (`10.66.66.1`) | `control` + `runner` | WireGuard hub, Nginx, `xvpn-server`, enroll, dnsmasq, Samba, git bare, Docker, `xvpn-runner` |

O registro mesh `data` no SQLite permanece (hostname `data`); serviços rodam no mesmo host — sem segundo nó de produção.

Cadastro manual: **Compute → Cadastrar VPS existente** (`POST /api/servers/register`), não BitLaunch e **não** inventário no XGIT. Bootstrap no host via SSH do laptop; chave privada SSH e WireGuard **nunca** no control-plane. Bind de serviços: só `wg0` / loopback.

- API [BitLaunch](https://developers.bitlaunch.io/) (`POST /servers`, options, destroy, rebuild) — opcional para nós novos. Contas em **Compute → Configurações**. Token só no banco do host, nunca no Git, nunca inteiro no GET. `XVPN_BITLAUNCH_TOKEN` só semeia a primeira conta se o banco estiver vazio.
- Modelo: `MeshServer` + `BitLaunchAccount` + `ServerGroup` + `ServerAccess`. UI em `/admin/servers` e `/admin/compute/settings` (`xadmin.corp`). Create (BitLaunch) / register (manual) / import usam o fluxo correspondente. Campo `provider`: `local` \| `manual` \| `bitlaunch`.
- Detalhe do servidor: console tipo xterm (info + observações). **Não** é shell SSH — §3 rejeitou bash remoto no host de produção.
- Hosts com app própria ficam `role=external` (inventário só): hoje `server-cripto-prod` e `65.38.120.203`. Sem enroll, cloud-init, destroy, rebuild ou A `*.corp`. A malha XVPN: control + peers mesh (incl. `data`).
- Conta BitLaunch: `GET /user` (saldo = USD×1000) e recarga `POST /transactions` (`amountUsd` + `cryptoSymbol` BTC/LTC/ETH). Token nunca no GET.
- Após create/register: no BitLaunch o cloud-init instala WireGuard; no manual o operador cola o bootstrap. Em ambos a chave é gerada **no host novo**, só a pública em `POST /api/servers/enroll` (público, rate-limit, em `xvpn.ihuull.com` — o host ainda não tem `wg0`). Peer mesh recebe IP na rede **infra** (`10.66.66.0/24`). Notebooks/devices vão para **users** (`10.66.80.0/24`). **Nunca** `10.10.0.0/16` nem `10.136.0.0/16`. Sem porta nova no §5. Doc: [`docs/areas/networks.md`](./docs/areas/networks.md).
- DNS intranet: A `nome.corp` → IP wg0 (apply dnsmasq). DNS público: A do IPv4 via §6.17 se for edge.
- SSH de operação nos hosts **novos**: preferir só `wg0`. ufw público do node atual permanece até cutover documentado. Chave SSH do operador **não** é armazenada no painel.
- Acesso: VPN + `ServerAccess`. Sem permissão, a política barra — resolver o nome não basta.
- Doc da área: [`docs/areas/compute.md`](./docs/areas/compute.md). Código da plataforma no forge: `xcorp/xvpn` ([`docs/areas/xgit.md`](./docs/areas/xgit.md)).

### 6.17 DNS do stack (público + visão interna)

**Para que serve.** Sem isso, cada hostname novo (landing, app, domínio de cliente) exige editar o Cloudflare à mão e **não** existe na VPN. O xadmin vira o Route 53 do stack: adicionar um domínio, ver os **nameservers para apontar no registrador**, criar A/CNAME/TXT, e — se quiser — o mesmo FQDN resolver em `10.66.66.1` dentro do túnel.

**Como os nameservers “próprios” funcionam (v1).** Autoridade **pública** continua na Cloudflare (já tem as zonas e o token DNS-01). Ao cadastrar um domínio, o painel cria a zona e mostra os NS da conta (`*.ns.cloudflare.com`). Esses NS **são** os nameservers do stack: o dono do domínio aponta o registrador para eles. Não abrimos `:53` na `eth0` do node de controle (invariante §5 / AGENTS.md). `ns1.ihuull.com` vanity ou PowerDNS num VPS dedicado = fase posterior (porta 53 pública no §5 + host novo).

**Dois planos, de propósito:**

1. **Intranet** — dnsmasq `10.66.66.1:53` só `wg0`. UI **DNS → Intranet**. Só `*.corp.ihuull.com` → `10.66.66.0/24`. Sem A público para `corp`.
2. **Público** — UI **DNS → Zonas** + **DNS → Configurações** (contas Cloudflare, no mesmo padrão do Compute). Token só no VPS, nunca inteiro no GET. `XVPN_CLOUDFLARE_TOKEN` só semeia se o banco estiver vazio. Sem A/`*.corp`, sem RFC1918 no registro público, sem proxy laranja em host de API/WS.

**Visão interna do domínio público.** Record com `intranet_ipv4` (obrigatoriamente `10.66.66.0/24`) entra no `addn-hosts` do dnsmasq. `GET /api/me/dns-suffixes` lista os sufixos para o cliente (split-horizon além de `~corp.ihuull.com`). Recursor da malha: `GET /api/dns/recursor` (`server=/zona/10.66.66.1`). Runbook Cloudflare vira fallback.

### 6.18 Serviços gerenciados (orquestrador)

O xadmin **orquestra** bancos e filas no **node local** (este VPS) **e** nos servidores da malha. Não é o processo do banco: o apply privilegiado (`svc-apply`) ou o agent no host alvo instala pacote, unit, auth e bind. Sem SSH a partir do control-plane (§3).

- Kinds iniciais: `mongo`, `redis`, `rabbitmq`, `lb`. Extensível (postgres, minio…).
- `ServiceInstance`: kind, projeto dono, host (`local` ou peer), bind **só `wg0`** (ou `127.0.0.1` se o consumidor for o próprio host), DNS `svc-<slug>.corp.ihuull.com`.
- Local: `sudo xvpn-user-provision svc-apply` (mesmo sudoers da Fase 13). Malha: `xvpn-svc-agent` + token em Compute → detalhe do peer (`role=mesh` ou `runner`).
- Mongo gerenciado: imagem Docker **`mongo:7`** (rede `xvpn-apps`, publish só `wg0`/loopback). Ubuntu 24.04 **não** tem apt `mongodb`. Container `xvpn-svc-<slug>-mongo`.
- Mongo do **control-plane** (`127.0.0.1:27017`) é outra instância — a UI de serviços não o edita nem o publica. Gerenciado default `27018`.
- **Database Access (Atlas-like):** no detalhe `kind=mongo`, abas Databases + Database Users. Roles nativos (`read` / `readWrite` / `dbAdmin`). Autorização: produto `managed` **ou** `ProjectMember` developer+ no projeto dono. Senha só na criação (nunca no GET). Apply via `svc-apply` action `mongo-admin` + `mongosh` no host (MVP: só `host=local`). Auth root bootstrapped no primeiro apply.
- **Redis/Rabbit gerenciados ≠ hub do XCHAT.** §6.11 rejeitou broker para o messenger (hub in-process). Isso **não reabre**. Estes serviços são para *outros* projetos (cache, fila, dados).
- Sem 27017 / 6379 / 5672 na `eth0` / ufw público. Bind validado: só `127.0.0.1` ou `10.66.66.0/24`.
- LB: Nginx isolado na unit `xvpn-svc-<slug>`; porta pública nova só com linha no §5.
- Depende de Compute (qual host) + DNS intranet (nome). Senha só na criação/rotação (nunca no GET).

### 6.19 Backups externos (Settings)

`server/deploy/backup.sh` copia no **mesmo disco**. Isso não é off-site.

Settings do xadmin configura destinos. Motor: **restic** (dedup, snapshots, OSS) + **rclone** (transporte). Credenciais só no VPS.

| Destino | Por quê | Custo |
|---|---|---|
| **SFTP/SCP externo** | NAS/VPS qualquer; restic nativo `sftp:` | O que você já tiver |
| **Google Drive** | rclone `drive`; OAuth no VPS | Cota da conta |
| **Backblaze B2** | restic nativo; 10 GiB free | Free tier / barato depois |
| **S3 / MinIO** | Bucket na malha ou R2/Wasabi | Self-host ou pago |
| **WebDAV** | Nextcloud/ownCloud próprio | Self-host |
| **XDRIVER** | Cópia extra no share | **Não** substitui off-site |

O que entra no job (opt-in): Mongo control-plane, blobs do marketplace, git do forge, mídia social. UI: destinos, retenção, dry-run, último resultado. Sem SDK proprietário do Drive — só rclone. Tokens nunca no Git.

### 6.20 XCONTAINERS (Docker + FQDN público)

**Problema:** Compute/Servers inventaria VPS; XCODESPACES é IDE. Falta “minha instância Ubuntu” com URL estável num único IP.

**Decisão:** produto `containers` (escopo admin) + API `/api/xcontainers` + UI `/admin/xcontainers` (Instâncias) + `/admin/xcontainers/settings` (política). Runtime = **um container Docker por nome** no host `control`. FQDN `https://<nome>.container.ihuull.com` via Cloudflare `A *.container` + Nginx SNI → `127.0.0.1:20000–20095` (faixa §5). Quotas: 3 por user · 50 para `super_admin` · 64 global. Helper `xc-apply` (mesmo padrão `cs-apply`). CLI **`xa`** em repo separado (`xcorp/xa`).

| Item | Regra |
|---|---|
| Imagens | allowlist: `ubuntu:24.04`, `ubuntu:22.04`, `nginx:alpine` |
| Publish | só `127.0.0.1`; sem ufw novo; sem `--network=host` / `--privileged` / `docker.sock` |
| Tetos | 3/user · 50/`super_admin` · 64 global |
| Portas extras | `nome-3000.container…` (um rótulo); allowlist 3000/3001/5000/8000/8080/8443; máx. 2; **não** `host:porta` na eth0 |
| Console | ttyd em `xc-<nome>.corp.ihuull.com` (Nginx `10.66.66.1`, allow overlay); binário `/opt/xvpn/bin/ttyd` |
| Página default | Nginx `error_page 502/503/504` → `/var/www/xcontainers-default/index.html` quando `:80` não responde |
| Deploy forge | `static` (git archive do bare → `nginx:alpine`) ou `image` (`registry.corp…/org/slug:tag`); UI selecciona projecto |
| Settings | singleton `XContainerSettings` (service token LLM); env/portas na instância |
| Fora de escopo | K8s, Compose multi-serviço livre, SSH público, multi-host |

Doc: [`docs/areas/xcontainers.md`](./docs/areas/xcontainers.md). Nginx ref: `server/deploy/nginx/containers.conf`.

### 6.21 XHUB (plano de redes — separado do transporte XVPN)

**Problema:** overlay (`OverlayNetwork`, `NetworkRule`, alocação `/26`, `overlay-apply`) vive no mesmo produto IAM `core` que peers/dispositivos. O produto “VPN” mistura topologia L3 com transporte WireGuard.

**Decisão (Fase 76 — épico [#60](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/60)):** três papéis explícitos, **mesmo** binário `xvpn-server` (sem daemon/repo XHUB separado nesta leva; sem segundo listen WG / multi-hub):

```mermaid
flowchart LR
  IAM[IAM_xadmin] -->|"autoriza"| XHUB[XHUB_topologia]
  XHUB -->|"CIDR_AllowedIPs_rules"| XVPN[XVPN_transporte]
  XVPN -->|"wg0_peers_exit"| Kernel[kernel_nft_WG]
```

| Papel | Dono | Responsabilidade |
|---|---|---|
| **IAM** | xadmin (scopes `User.Products`, roles) | Quem pode criar/editar redes, membership e regras. Sem produto “policy” separado. |
| **XHUB** | produto IAM `hub` (UI **XHUB**) | Topologia: CIDRs `infra`/`users`/`cli-*`, membership, `NetworkRule`, apply nft FORWARD. Fonte da verdade de home network. |
| **XVPN** | produto IAM `core` (UI **XVPN**; rename slug→`xvpn` = follow-up) | Transporte: peers WG, enroll, `AllowedIPs`/exit **consomem** o overlay; não inventam CIDR de tenancy. |

**Estado actual vs target**

| | Actual (pré-76.1) | Target (pós-76.1+) |
|---|---|---|
| Escopo IAM Redes | `core` | `hub` (`ProductHub`) — **entregue 76.1** |
| Sidebar | XVPN → Redes · Dispositivos · Config | XVPN → Dispositivos · Config; **XHUB → Redes** |
| Código overlay | `store/overlay.go` + `networks_handler.go` | mesma superfície; ownership documentado / fronteira enroll (§76.2) |

**Invariantes (não mudam com XHUB):** chave privada WG só no cliente; Samba/Mongo/dnsmasq só overlay/`lo`; FORWARD default-deny; cross-cliente drop; um `51820/udp`. **Allow API cross-cliente** (duas redes com `ClientID` distintos): só `super_admin` (#64). Doc operacional: [`docs/areas/networks.md`](./docs/areas/networks.md). Issues: [#61](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/61) contrato · [#62](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/62) produto · [#63](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/63) fronteira · [#64](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/64) IAM fino.

**Fora desta leva:** processo/serviço XHUB separado; multi-hub; entitlements de plano “N redes” no XPORTAL.

---

## 7. Especificação do Cliente Desktop (`xvpn-client`)

### 7.1 Stack
- **Wails v3** (atenção: está em **beta** — API considerada estável, mas ainda pré-1.0; ver riscos §10) + React + TailwindCSS + shadcn/ui no frontend.
- Engine: `wireguard-go` + `wgctrl-go`; TUN via `wintun` (Windows, DLL embutida com `go:embed`) e dispositivo `wg`/kernel nativo no Linux.
- Empacotamento: NSIS para instalador Windows (`.exe`), `.deb` + `AppImage` para Linux.

### 7.2 Funcionalidades do cliente
- Tela principal: botão Conectar/Desconectar, status (IP atribuído, latência, throughput, tempo conectado).
- Ícone na bandeja do sistema (tray) com atalho rápido conectar/desconectar.
- Fluxo de enrollment: usuário insere um "código de convite" (gerado no painel web) → app gera par de chaves localmente → registra no servidor → recebe config → conecta.
- Kill switch (opcional, ativável): bloqueia todo tráfego fora do túnel se a VPN cair inesperadamente (via `nftables` no Linux / Windows Filtering Platform no Windows).
- Reconexão automática com backoff exponencial.
- Atalho para abrir o compartilhamento de arquivos (botão "Abrir arquivos do servidor" → monta/abre `\\10.66.66.1\shared` no Windows; no Linux o helper tenta CIFS no kernel em `~/XVPN/…` com `cache=loose` — uid/gid via `SO_PEERCRED`, nunca JSON — e cai no GVFS se `cifs-utils` não existir; e/ou abre `https://xdriver.corp.ihuull.com` no navegador padrão).
- Auto-start no boot do SO (opcional, configurável).
- **MTU configurável** em Configurações/Diagnóstico (padrão automático, com override manual). Achado na validação manual da Fase 1 (`ROADMAP.md`): usuários atrás de outra VPN, CGNAT restritivo ou certas redes móveis têm um MTU efetivo menor que o padrão do WireGuard (1420), o que causa um "black hole" de PMTU — handshake e pacotes pequenos (ping) funcionam, mas tráfego HTTP/TLS trava silenciosamente. Sem essa opção, o usuário não teria como contornar o problema sozinho.

### 7.3 Por que separar GUI e helper (reforçando §3.2)
No Windows, criar/gerenciar um adaptador de rede exige privilégio de administrador. No Linux, manipular rotas e a interface WireGuard exige root (ou `CAP_NET_ADMIN`). Rodar a GUI inteira como admin/root é **desnecessário e arriscado** (superfície de ataque maior, prompts de UAC/sudo repetidos e irritantes). O padrão usado por produtos sérios (Tailscale, Mullvad, NordVPN, e o projeto de referência open-source `wireguide`, que usa exatamente Go+Wails3+`wireguard-go`) é:
1. Instalador registra um **serviço de sistema** (Windows Service / `systemd` unit) que roda com privilégio, uma única vez, na instalação.
2. A GUI roda com o usuário normal, sem privilégio, e conversa com o serviço via **socket local IPC**.
3. Resultado: o usuário só vê um prompt de elevação **na instalação**, nunca mais depois disso.

---

## 8. Fluxo de enrollment/autenticação (sequência)

```mermaid
sequenceDiagram
    participant Admin
    participant Painel as Painel Web
    participant API as xvpn-server API
    participant Cliente as Cliente Desktop
    participant Helper as Helper privilegiado

    Admin->>Painel: Cria usuário / gera código de convite
    Painel->>API: POST /users/:id/invite
    API-->>Admin: Retorna código (ex: XVPN-7K2P-9QZL), válido por 15min
    Admin->>Cliente: Cola o código no app desktop
    Cliente->>Helper: Solicita geração de par de chaves WireGuard
    Helper-->>Cliente: Chave pública (privada fica só no helper)
    Cliente->>API: POST /devices/enroll {codigo, chave_publica}
    API->>API: Valida código, aloca IP (ex: 10.66.66.4), registra peer via wgctrl
    API-->>Cliente: {ip_atribuido, chave_publica_servidor, endpoint, dns, allowed_ips}
    Cliente->>Helper: Aplica configuração (cria/atualiza peer local, sobe túnel)
    Helper->>API: Handshake WireGuard direto (UDP 51820)
    Helper-->>Cliente: Status: Conectado
```

---

## 9. Correção de segurança imediata (apêndice histórico — Fase 0)

**Aplicada na Fase 0 (ver `ROADMAP.md`).** Antes de construir o XVPN, corrigiu-se a ambiguidade do SSH encontrada no diagnóstico §1:

```bash
# Verificar o efetivo:
sshd -T | grep -i passwordauthentication

# Criar override explícito:
echo -e "PasswordAuthentication no\nPermitRootLogin prohibit-password\nKbdInteractiveAuthentication no" \
  > /etc/ssh/sshd_config.d/00-xvpn-hardening.conf
systemctl reload ssh
```

> **Gotcha descoberto na implementação**: o nome do arquivo importa mais do que parecia. O `sshd_config` usa a regra "primeiro valor obtido vence" (não o último), e a diretiva `Include /etc/ssh/sshd_config.d/*.conf` do Ubuntu roda **antes** das diretivas explícitas do `sshd_config` principal. Como o servidor já tinha `50-cloud-init.conf` (`PasswordAuthentication yes`) e `60-cloudimg-settings.conf` (`PasswordAuthentication no`) — nessa ordem —, um arquivo `99-xvpn-hardening.conf` seria processado **depois** dos dois e não teria efeito nenhum (o `50-cloud-init.conf` já teria fixado o valor primeiro). A correção precisa de um nome que ordene **antes** de `50-cloud-init.conf`; usamos `00-xvpn-hardening.conf`. Validado com `sshd -T` e com uma segunda sessão SSH independente antes de considerar a mudança segura.

Isso era de baixo risco (a chave já estava configurada, então não havia risco de ficar trancado para fora) e fechou uma porta de entrada que não tinha relação direta com o projeto, mas que foi descoberta durante o diagnóstico.

---

## 10. Riscos, limitações e mitigações

| Risco | Impacto | Mitigação |
|---|---|---|
| Wails v3 ainda em **beta** | Breaking changes no cliente desktop | Fixar versão no `go.mod`/`package.json`; changelog antes de bump |
| Driver `wintun` sem assinatura EV | SmartScreen no Windows | Piloto interno OK; certificado se distribuição externa (70.4 cancelada) |
| **Single-node = SPOF** | Queda do `.100` derruba VPN, forge, containers, DNS | Deixa de ser “aceitável”; data plane multi-node (Fase 79) + backup off-site (#19) + restore drill |
| **Exit node partilhado** | Abuso / reclamação no provedor VPS | Processo de abuso + ToS; rate/ACL por cliente; revogar peer rápido |
| **Trust-domain VPN** (Samba guest, ttyd sem JWE) | Tenant malicioso lê shares / consoles de outros | Isolamento de tenant (Fase 79); revogar “VPN = auth” para storage/console |
| Workloads no **mesmo kernel** do control-plane | Escape de container = plataforma inteira | Control ≠ data plane (Fase 79); tetos cgroup; sem `docker.sock` no codespace |
| Cliente atrás de CGNAT/firewall bloqueia UDP | Sem túnel | Documentar; futuro `443/udp` se necessário |
| Samba exposto à internet | RCE histórico | Bind só `wg0` (§3.4) — invariante |
| Fatura sem **metering** | Cobrança inventada / reescrever billing | `UsageRecord` antes de gateway (#57 reformulada) |
| Auth só JWE humano | CLI/SDK/Terraform frágeis | Service accounts + `/api/v1` (Fase 77) |

---

## 11. Estrutura de diretórios (monorepo)

```
xvpn/
├── PLAN.md
├── server/
│   ├── cmd/xvpn-server/main.go
│   ├── internal/
│   │   ├── api/            # handlers HTTP
│   │   ├── auth/           # JWT, hashing Argon2id
│   │   ├── wireguard/      # wrapper sobre wgctrl-go
│   │   ├── store/          # modelos GORM + SQLite
│   │   └── config/
│   ├── web/                # painel React+Tailwind+shadcn (embutido via embed.FS)
│   ├── deploy/
│   │   ├── systemd/        # xvpn-server.service
│   │   ├── nginx/          # sites-available/xvpn.conf
│   │   ├── samba/          # smb.conf
│   │   └── setup.sh        # script de provisionamento inicial
│   └── go.mod
├── client/
│   ├── cmd/xvpn-client/main.go   # entrypoint Wails / modo --helper
│   ├── internal/
│   │   ├── tunnel/         # wireguard-go + wgctrl integração
│   │   ├── ipc/            # servidor/cliente JSON-RPC
│   │   ├── platform/       # windows/ e linux/ (wintun, rotas, DNS, firewall)
│   │   └── apiclient/      # cliente HTTP para a API do servidor (enrollment)
│   ├── frontend/           # React+Tailwind+shadcn (UI da GUI Wails)
│   ├── build/              # scripts NSIS, .deb, AppImage
│   └── go.mod
├── shared/
│   ├── *.go             # tipos/DTOs Go (server ↔ client)
│   └── ui/              # design system SASS + primitivos React (§6.12)
└── docs/
```

### 11.1 Convenção de build e artefatos (o que é gerado, onde fica, é commitado?)

Regra geral: **código-fonte é commitado, artefato de build nunca é**. Todo caminho de saída abaixo tem uma entrada correspondente no `.gitignore` raiz — se um novo componente de build for adicionado, as duas coisas (esta tabela e o `.gitignore`) precisam ser atualizadas juntas.

| Componente | Comando de build | Caminho de saída | Commitado no Git? |
|---|---|---|---|
| Servidor (`xvpn-server`, Go) | `go build -o bin/xvpn-server ./cmd/xvpn-server` (rodado em `server/`) | `server/bin/xvpn-server` | **Não** |
| Painel Web (Vite, admin) | `npm run build` (rodado em `server/web/`) | `server/internal/webui/dist/` (não `server/web/dist/` — `go:embed` não aceita `..`, ver §6.3) | **Não** — só um `placeholder.txt` fica commitado ali, para o `go:embed`/`go build` funcionarem num checkout limpo antes do painel ser compilado |
| Frontend do cliente desktop (Vite, dentro do Wails) | `npm run build` (rodado em `client/frontend/`) | `client/frontend/dist/` | **Não** — consumido pelo `wails3 build` |
| Bindings TS do cliente desktop (Wails) | `wails3 generate bindings` (via `task generate:bindings`, roda `-clean=true` antes de cada build) | `client/frontend/bindings/` | **Não** — gerado a partir dos structs/métodos Go expostos (`vpnservice.go`); nunca editado à mão |
| Cliente desktop (binário, `wails3 build`) | `wails3 build` (rodado em `client/`) | `client/bin/` | **Não** |
| Instalador Windows (NSIS) | script em `client/build/windows/` | `client/build/dist/*.exe` | **Não** — candidato a virar release asset (GitHub Releases) quando houver CI (Fase 7) |
| Pacotes Linux (`.deb`/AppImage) | scripts em `client/build/linux/` | `client/build/dist/*.deb`, `client/build/dist/*.AppImage` | **Não** — idem acima |
| Banco de dados (`xvpn.db`) | gerado em runtime pelo servidor | `/opt/xvpn/data/xvpn.db` (produção) / `server/xvpn.db` (dev local) | **Nunca** — nem local nem produção; é dado de runtime/sensível, não artefato de build, mas segue a mesma regra de não versionar |

Convenções de nomenclatura de pasta usadas de propósito, para ficar previsível em todo o monorepo:

- `bin/` → binário compilado, pronto para executar.
- `dist/` → saída de build de frontend/web (HTML/JS/CSS estático).
- `build/dist/` → artefato final empacotado para distribuição (instalador).

---

## 12. Roadmap por fases

| Fase | Entregável | Critério de "pronto" |
|---|---|---|
| **0. Hardening + provisionamento base** | Fix SSH (§9), `ufw` ativo, usuário de sistema `xvpn`, pacotes base instalados (Nginx, Certbot, Samba) | `ssh` só por chave confirmado; `ufw status` mostra regras ativas |
| **1. Validação manual do túnel WireGuard** | Subir `wg0` manualmente via `wg`/`ip`, um peer de teste, confirmar exit pelo IP público | `curl ifconfig.me` de dentro do túnel retorna `206.189.224.72` |
| **2. Control-plane API (Go)** | CRUD usuários/dispositivos, integração `wgctrl`, JWT, SQLite | Criar/revogar peer via API reflete imediatamente em `wg show wg0` |
| **3. Painel Web (React+Tailwind+shadcn)** | Login, Dashboard, Usuários, Dispositivos, Compartilhamentos | Fluxo completo: criar usuário → gerar convite → ver dispositivo aparecer conectado |
| **4. Cliente Desktop MVP (Wails3)** | GUI conecta/desconecta usando engine embarcada + helper privilegiado, Windows e Linux | Enrollment via código funciona ponta a ponta nos dois SOs |
| **5. Compartilhamento de arquivos** | Samba scoped a `wg0` + FileBrowser | Unidade de rede monta no Windows/Linux; FileBrowser acessível só com túnel ativo |
| **6. Recursos avançados do cliente** | Kill switch, auto-reconexão, tray, auto-start, split-tunnel opcional | Queda de conexão não vaza tráfego fora do túnel (com kill switch ativo) |
| **7. Empacotamento e distribuição** | Instalador `.exe` (NSIS) e `.deb`/AppImage assinados/versionados | Instalação limpa numa VM nova funciona sem passos manuais |
| **8. Observabilidade e documentação final** | Logs estruturados (`slog` JSON), métricas em `/api/status`, README de operação | Consegue diagnosticar falha de conexão com logs do helper + status do painel/API; README reflete o estado real |
| **35. xadmin intranet** | Host `xadmin.corp`, `aud`, redirect do `/admin` público, marca, escopos novos | Console só com VPN; portal/enroll públicos intactos |
| **36. Catálogo ≠ ACL + kinds** | Telas separadas; `kind` no manifesto; `docs/marketplace.md` | Loja pública só desktop/web `network:public` |
| **37. Projeto + membros + regras** | 1 projeto/slug; XGROUP/XCHAT/XDRIVER; sem git ainda | ACL de projeto no xadmin |
| **38. Compute BitLaunch** | Importar VPS atual; labels/grupos; create; enroll WG | Peer na malha + A corp |
| **38.1 Contas BitLaunch** | Settings no Compute; várias APIs/e-mails | Token só no VPS; create escolhe a conta |
| **38.2 Console + saldo** | xterm/observações; hosts externos; recarga cripto | Sem SSH; sem mexer em cripto-prod |
| **66. Nó data + platform repo** | Register manual `data`; seed `xcorp/xvpn` | Peer mesh; forge ≠ inventário VPS |
| **39. DNS do stack** | Settings + zonas + NS Cloudflare; visão interna | A no CF; NS no registrador; FQDN também no túnel |
| **40. Git smart HTTP** | `xgit.corp` + protected branches | Clone/push só na VPN |
| **41. Merge requests** | MR + thread XCHAT | Review sem segundo chat |
| **42. CI** | Runners peers + artifacts XDRIVER | Job não roda no PID do xvpn-server |
| **42.1 Actions GitHub-like** | lista/detalhe/aprovação no XGIT | MR de developer espera Approve and run |
| **42.2 New workflow** | galeria `actions/new?category=` | Configure grava `.xvpn-ci.sh` |
| **69.7 Actions paginação** | `GET …/jobs?page=` + `PaginationBar` na lista | `[x]` contrato paginado + Running now separado |
| **69. Multi-workflow Actions** | `.github/workflows/*.yml` + `act` no peer runner | mesmo YAML do GitHub; sem `.sh` |
| **71.0 Actions checks** | required checks = nomes de **job** GHA (além de workflow) | residual vs GitHub; ver ROADMAP 71.0 |
| **71.1 CI runner image** | `xcorp/xvpn:ci-*` em `registry.corp` + `XVPN_ACT_PLATFORMS` | §6.15; complementa Fase 60 |
| **71.2 CI per repo** | `act_platforms` por project + `XVPN_RUNNER_WORKERS` | §6.15; complementa 71.1 |
| **47.1 PR UX residual** | Compare → Create, `commit/:sha`, Markdown autolink | esqueleto 47 já `[x]` |
| **43. Serviços orquestrados** | mongo/redis/rabbit/lb no local e na malha | Bind só wg0; control-plane Mongo intocado |
| **44. Backups externos** | restic+rclone no Settings | Destino off-site configurável |
| **45.1–45.2 Packages** | npm + generic + PyPI no `xgit.corp` | Sem Harbor; só VPN |
| **45.3 Exemplos** | hello-js/py/go/rs/bin/mvn no boot | remonta em `xcorp` na 58 |
| **58. Organização** | `<org>/<slug>`, seed `xcorp`, times | sem path plano; codespace/seed só o novo |
| **59. Registries + Actions publish** | Maven/NuGet/RubyGems + templates | JWE; sem Maven Central |
| **60. Container registry** | `registry:2` em `registry.corp` | §5; sem Harbor |
| **61. Pages + Wiki** | Nginx + wiki markdown no XGIT | só VPN |
| **62. Security and quality** | policy, advisories, scan | aba no repo; runner da malha |
| **63. Agents** | sessões do agente ihuull | não é Copilot |
| **64. xcs-detect + exemplos vivos** | langs / start / portas no clone | Ports + hello-* reais |
| **46. Issues no XGIT** | `Issue` + aba + thread XCHAT | Tracker no forge; XGROUP só activity |
| **46.1 Issues + Projects** | lista GitHub-like, milestones, boards | `WorkProject` ≠ repo; sem Insights |
| **47. PRs GitHub-like** | diff, commits, checks, review | Superfície de PR; merge já existe (41) |
| **48. Editor Monaco** | `/edit` + commit (ou branch+PR) | Salvar = commit; protected branch respeitada |
| **49. XCODESPACES (editor)** | `xcodespaces.corp` + worktree + Monaco | github.dev; sem terminal; só VPN |
| **50. XCODESPACES (remoto)** | clone + Docker + openvscode-server | Shell só no container; `cs-<id>.corp`; §3.6 |
| **51. XCODESPACES DX** | imagem + tema + chat ihuull + ENVs no XGIT | GLM e outros via proxy; generate commit; sem Copilot MS |
| **52. Agente ihuull** | chat à direita no lugar do Chat nativo | modos + modelo; identidade Git; glob; teto 24 + resumo; skills/AGENTS.md/rules |
| **53. Composer + mapa Go** | `@` `#` `/`, terminal background, `xcs-analyze` | Open VSX Go/Markdown; tools só no clone |
| **54. Review + artifacts** | logs `.cursor/agent` ou `/tmp`, Review/Stop, `$term` | hooks.json só inspect; sem bash no agente |
| **55. Python + MCP** | espera o terminal, `python3`+`env`, MCP think/memory/docs | clone do xgit, não fork/GitHub; sem Mongo MCP |
| **56. Demo ports** | `demo-<nome>.corp` → VIP `.254` → DNAT `:*` no container | só VPN; não é o Ports da Microsoft |
| **57. Canário Flask** | repo `teste` + Flask + PTY ao vivo + Ports `/proc` | smoke-test demo-*; CI client condicional |

Estimativa de esforço (uma pessoa, dedicação parcial): 6–10 semanas para o conjunto completo (fases 0–8). As fases 2–4 são as mais longas. Fases 35–57 são o ciclo xadmin + UX do forge; **58–64** são org `<org>/<slug>`, registries, Pages/Wiki, Security, Agents e detect; **69** fecha Actions multi-workflow no XGIT (origem canónica deixa de ser o GitHub). Detalhe no `ROADMAP.md`.

---

## 13. Versionamento e releases

Cada componente do monorepo tem **versionamento semântico independente** — `server`, `client` e `shared` (tipos Go compartilhados) evoluem em ritmos diferentes (ex.: um `fix` no cliente não deveria forçar um bump de versão do servidor), então cada um tem seu próprio `CHANGELOG.md` e suas próprias tags no formato `server-vX.Y.Z`, `client-vX.Y.Z`, `shared-vX.Y.Z`.

### 13.1 Automação via release-please

A automação usa o [release-please](https://github.com/googleapis/release-please) (ferramenta padrão do Google, sem necessidade de manter lógica própria de bump de versão), dirigida pelos [Conventional Commits](https://www.conventionalcommits.org/) já obrigatórios (ver `CONTRIBUTING.md`):

- `feat` → bump *minor*.
- `fix` → bump *patch*.
- `!` no tipo/escopo ou rodapé `BREAKING CHANGE:` → bump *major*.

O `release-please` mantém uma **Pull Request de release sempre atualizada por componente**, acumulando o changelog desde a última versão publicada. Mergear essa PR (via squash, como todas as outras) é o que efetivamente corta a versão: cria a tag, publica a GitHub Release e atualiza o `CHANGELOG.md` do componente.

```mermaid
flowchart LR
    commit["Commits Conventional na branch"] --> pr["PR (título também Conventional Commits)"]
    pr --> squash["Squash merge em main"]
    squash --> rp["release-please (GitHub Action)"]
    rp --> relpr["PR de release por componente<br/>(server / client / shared)"]
    relpr -->|merge| tag["Tag + GitHub Release + CHANGELOG do componente"]
```

### 13.2 Regra derivada: título do PR precisa ser Conventional Commits

Como a branch `main` só aceita squash merge (§ branch protection em `CONTRIBUTING.md`), **o título do PR — não os commits individuais da branch — vira o commit final em `main`**, e é esse commit que o `release-please` analisa. Um título fora do padrão faz o `release-please` não classificar a mudança corretamente (ou ignorá-la). A skill `ship-pr` (`.cursor/skills/ship-pr/`) valida isso antes de abrir o PR.

### 13.3 Contrato de compatibilidade client↔server

O endpoint `GET /api/status` do servidor expõe um campo `api_version` (implementado na Fase 2 como **inteiro incremental**, começando em `1` — constante `api.APIVersion`, também devolvido em `POST /api/devices/enroll`). O cliente desktop (Fase 4+) valida essa versão ao conectar/enrolar e avisa o usuário caso as versões de cliente e servidor sejam incompatíveis, evitando falhas silenciosas por desalinhamento de protocolo. Bump sempre que um endpoint mudar de forma incompatível com clientes existentes.

### 13.4 Implantação faseada

- **Fase 2** (control-plane) — ✅ concluído: componente `server` adicionado ao `release-please-config.json` + `.release-please-manifest.json` (versão inicial `0.0.0`) + workflow `.github/workflows/release-please.yml` (`release-type: go`, changelog próprio em `server/CHANGELOG.md`).
- **Fase 4** (cliente desktop): adicionar o componente `client` ao mesmo manifesto quando `client/` existir.

A skill `release-status` (`.cursor/skills/release-status/`) consulta as PRs de release abertas assim que essa automação existir.

### 13.5 Papel do `CHANGELOG.md` da raiz

O `CHANGELOG.md` na raiz do monorepo **não** é substituído pelos changelogs por componente — ele continua registrando mudanças "de projeto" que não pertencem a um componente específico (documentação, `.cursor/`, workflow de Git, infraestrutura/VPS). Essa separação já está em uso desde a fundação do projeto.

---

### 13.6 Actions secrets e variáveis (Fase 69.3)

No Settings de cada repositório, Maintainer+ administra entradas `ProjectEnv` para workflows. Secrets são write-only na UI; variáveis não secretas podem ser exibidas a quem tem permissão de leitura. O claim autenticado entrega secrets via `act --secret` e variáveis via `act --env`; nomes reservados e valores inválidos são rejeitados, e os valores não entram em logs, auditoria ou no Git. O endpoint legado de Codespaces permanece compatível.

### 13.7 Releases e tags no XGIT (Fase 69.4) — **feito**

**Estado:** tags nativas + **REST** GitHub v3 em `/api/v3` (alias `/repos/...`) + **GraphQL** + Git Data API. Smoke `release-please` no runner **OK** (PR `autorelease: pending`).

| Camada | Path | Status |
|---|---|---|
| Tags leves | `POST /api/projects/:org/:slug/tags` | feito |
| REST Octokit | `/api/v3/repos/...` | feito |
| GraphQL Octokit | `POST /api/graphql` (e `/graphql`) | **feito + smoke release-please OK** |

**Subset GraphQL mínimo** (espelhar queries de `googleapis/release-please` `src/github-api.ts`):

1. `repository(owner, name) { defaultBranchRef { name } }`
2. `ref(qualifiedName) { target { ... on Commit { history { nodes { oid message associatedPullRequests { nodes { number title baseRefName headRefName labels { nodes { name } } } } } } } } }`
3. `pullRequests(baseRefName, states, orderBy) { nodes { number title body mergeCommit { oid } files { nodes { path } } labels { nodes { name } } } pageInfo }`
4. Histórico de releases/tags o suficiente para “commits since last release”

**Não** implementar o schema GraphQL inteiro do GitHub — só o que o release-please chama. Critério de saída: workflow `release-please.yml` via `act` abre/atualiza PR `autorelease: pending` em `xgit.corp`.

### 13.8 `workflow_dispatch` (Fase 69.5)

A sidebar de Actions oferece execução manual para workflows YAML que declaram `workflow_dispatch`. O endpoint `POST /api/projects/:org/:slug/actions/:workflow/dispatch` aceita `{ref}`, exige developer+ e cria um `CiJob` com evento `workflow_dispatch`; o runner executa o mesmo YAML via `act`.

### 13.9 Cliente oficial XGIT

O tooling `xg` (equivalente operacional ao `gh` **no forge**, não no GitHub.com) tem origem canônica e única em `rootkit-lab/x-cli` (`cmd/xg`, épico #183); o espelho `server/cmd/xg` foi removido (#184) e a CI (`release-client.yml`, `cursor-pr-review.py`) usa o `xg` assado na imagem `registry.corp.ihuull.com/xcorp/xvpn:ci-*` (permanente = self-update via service account, #184). `xg auth login` autentica pelo XAUTH e grava o JWE apenas em `~/.config/xg/token` com modo `0600`; `XGIT_TOKEN` é override de automação. Comandos: `xg auth status`, `xg repo view`, `xg pr list|create|merge`, `xg tag create`, **`xg release view|create|upload`**, `xg actions list|view|run|log|cancel|approve|rerun`; `xg push`/`xg pull` delegam ao Git. Workflows de release (`release-client.yml`, `release-chat.yml`) publicam assets com **`xg release`**, não com `gh` — o subset REST `/api/v3` permanece só para `release-please`/Octokit. Agentes devem usar XGIT por padrão e não abrir PRs ou merges no GitHub.

## 14. Estado e próximos passos

**MVP (Fases 0–8) concluído (2026-08-13).** Produção: VPS, WireGuard, control-plane + painel, cliente Linux, empacotamento, Samba/FileBrowser só em `wg0`, logs/métricas.

**Fase 9 (qualidade: bugs, CI, performance) concluída (2026-08-13).** Rollback de enroll e revogação de device/user agora fail-safe (compensação quando o passo pós-WG falha, em vez de depender de um restart para reconciliar); rate limit em login (10/5min) e enroll (20/10min) por IP; cache de 2s em `GET /api/status`; polling do painel sem sobreposição; `Helper.mu` do cliente separado de `engineMu` (IPC de preferências/logs não trava mais durante um `Connect` lento); ring buffers com capacidade fixa; CI mínima (`.github/workflows/ci.yml`: build/vet/gofmt/test server+client, cross-compile Windows como build-check, lint+build do painel). Vitest do painel React fica pendente (sem infra de teste no frontend ainda).

**Fase 10 (admin geral / RBAC) concluída (2026-08-13).** Papéis `super_admin`/`admin`/`viewer`/`member` com hierarquia por rank (`CanManage`); claim `role` no JWT + middleware `RequireRole` cobrindo todas as rotas authed (`viewerUp` leitura, `adminOnly` escrita); migração com backfill idempotente para bancos pré-RBAC; edição de usuário (username/role) e reset de senha com regras anti-escalação; ação "aprovar e provisionar" na waitlist (cria `User`+convite numa transação); autosserviço `/api/me/devices` + tela `/portal` para `member`; navegação e ações do painel filtradas por papel; matriz de testes role×endpoint. Ver §6.7 e `ROADMAP.md` Fase 10 para o detalhamento completo.

**Fase 11 (marketplace de programas) concluída (2026-08-13).** Catálogo `App`→`AppVersion`→`AppAsset` com storage content-addressed (sha256, dedup automático) em `XVPN_MARKETPLACE_DIR`; upload multipart com hash calculado no servidor (nunca confiado do cliente) e limite de 2 GiB/arquivo; ACL global vs. restrita a lista de usuários (`AppAccess`); download autenticado via JWT (mesmo domínio/porta, sem superfície nova) incrementando `download_count`; audit log de upload/publish/delete/download; tela `/marketplace` no painel visível a todo papel autenticado, com controles de admin embutidos na própria tela; backup diário passou a espelhar os blobs via `rsync` incremental. Ver §6.8 e `ROADMAP.md` Fase 11 para o detalhamento completo.

**Fase 12 (consumo do marketplace no cliente) concluída (2026-08-14).** Tela "Apps" no cliente desktop com login de usuário do painel (sessão JWT só em memória, nunca em disco — distinta do enrollment de dispositivo), catálogo filtrado pela plataforma do SO atual, download com verificação de SHA-256 antes de entregar o arquivo (hash vindo da listagem, não do que o servidor alega no momento do download) e ações "abrir arquivo"/"abrir pasta"; `GET /api/marketplace/stats` no grupo `viewerUp` alimentando um card de métricas agregadas no dashboard, com `total_storage_bytes` deduplicado por `storage_path` para não contar blob compartilhado duas vezes. Ver `ROADMAP.md` Fase 12.

**Fase 13 (contas Unix reais por usuário) concluída (2026-08-14).** Binário privilegiado `xvpn-user-provision` chamado via `sudo` com caminho exato no `sudoers.d`; `/home/<username>` (chroot, root:root) + `files/` do usuário servindo SFTP e Samba ao mesmo diretório; toggles `SFTPEnabled`/`SambaEnabled` + chave pública SSH no model `User`, com reconciliação idempotente no boot; Samba per-user via `guest ok = yes` + `force user`, com a VPN como barreira de autenticação e o isolamento cross-user documentado como limitação aceita (§6.9 e `SECURITY.md`). Ver `ROADMAP.md` Fase 13.

**Ciclos v0.2–v0.6 concluídos** (`ROADMAP.md` Fases 14–21): arquivos por IP do túnel, marketplace via `apps/`, split `/my`×`/admin`, social + messenger, mídia/chamadas. Detalhe histórico nas fases do ROADMAP.

**Ciclo v0.7+ (`ROADMAP.md` Fases 22–29) e Partes XIV–XV (35–64) — estado atual da plataforma ihuull:**

| Item | Valor canônico |
|---|---|
| Portal / enroll / JWE | `https://xvpn.ihuull.com` (`/` portal; `/admin` → xadmin) |
| xadmin | `https://xadmin.corp.ihuull.com` (só VPN; Fases 35+) |
| Marketplace | `https://marketplace.ihuull.com` (Play Store; JWE). Schema: [`docs/marketplace.md`](./docs/marketplace.md) |
| XDriver | `https://xdriver.corp.ihuull.com` (só VPN; público 444) |
| Landing | `www.ihuull.com` / `ihuull.com` / `ihuu.com` |
| Marketing messenger | `xchat.ihuull.com` (sem API/WS) |
| Marketing xgroup | `xgroup.ihuull.com` (landing + perfil `/:user` com JWE; sem WS) |
| Intranet | `xadmin.corp` / `xchat.corp` / `xgroup.corp` / `xdriver.corp` / `xgit.corp` / `xcodespaces.corp` / `registry.corp` / `pages.corp` → `10.66.66.1` (só VPN) |
| Auth | **só JWE** (`dir` + `A256GCM`); issuer `xauth.ihuull.com` (lê também o issuer legado `xvpn.ihuull.com`); `aud` inclui `xadmin` |
| Crescimento | Monólito modular (§6.13). Sem fatiar o binário. Console só no xadmin |
| Persistência | Mongo control-plane `127.0.0.1:27017` se `XVPN_MONGO_URI`; senão SQLite (testes/CI). Serviços gerenciados são outras instâncias (§6.18) |
| Forge (58–64) | Path `<org>/<slug>` (org seed `xcorp`). Packages (npm/PyPI/Maven/NuGet/gem) em `xgit.corp`; containers em `registry.corp` (`127.0.0.1:5000`); Pages via Go em `pages.corp/<org>/<slug>/`; Wiki / Security / Agents no repo. Deployado no VPS |
| IAM / ACL | Quatro camadas em §6.7. XADMIN gerencia identidade e política; apps consomem |

**Fase 30 — design system:** `shared/ui` (SASS) é a fonte de tokens; painel web, xvpn e xchat importam o mesmo color system. Catálogo em `shared/ui/COMPONENTS.md`.

**Reformulação plataforma (2026-08-29):** §2 objectivo + premissas revogadas; §6.0 contrato (`/api/v1`, resource IDs, service accounts, quotas, metering, região, control≠data); §10 riscos multi-tenant. ROADMAP Fases **74** (XPORTAL — entregue via #48–#56), **75** (Billing), **77** (fundação API [#66](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/66)), **78** (metering [#67](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/67)), **79** (data plane [#68](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/68)), **80** (object storage / legal [#69](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/69)). XHUB = Fase **76**. Carta docs: [#65](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/65). P0 seguinte: **77**.

Aplicar no VPS pelos runbooks (Cloudflare, dnsmasq, Mongo) **sem** ligar Mongo no mesmo instante que o binário JWE. Fluxo: branch → PR → squash (`CONTRIBUTING.md`). Backlog (Windows E2E #1) permanece no `ROADMAP.md` — não é P0 de plataforma.
