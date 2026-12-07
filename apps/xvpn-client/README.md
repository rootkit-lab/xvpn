<p align="center">
  <img src="../assets/logo.png" alt="XVPN" width="140">
</p>

# xvpn-client

Cliente desktop do XVPN (Windows/Linux): GUI Wails3 (Go + React/Tailwind/shadcn) desacoplada de um **helper privilegiado** que gerencia o túnel WireGuard. Arquitetura completa em [`../PLAN.md`](../PLAN.md) §3.2 e §7; progresso em [`../ROADMAP.md`](../ROADMAP.md) Fase 4.

## Arquitetura em duas partes

O mesmo binário (`xvpn-client`) roda em dois modos, escolhidos pela flag `--helper`:

- **GUI** (padrão, sem privilégio): janela Wails, expõe `VPNService` ao frontend, fala com o helper via IPC. Nunca toca na rede diretamente.
- **Helper** (`xvpn-client --helper`, precisa de `CAP_NET_ADMIN`/root): orquestra `internal/tunnel.Engine` (WireGuard), `internal/apiclient` (enrollment) e `internal/config` (estado persistido do dispositivo). Escuta um socket Unix (Linux, `internal/ipc/transport_linux.go`) ou named pipe (Windows, `transport_windows.go`) restrito a um grupo/usuários autenticados.

Essa separação existe porque a GUI (WebView + libs gráficas) nunca deveria rodar como root — só o helper, que é um processo mínimo sem UI, precisa do privilégio de rede.

### Engine de túnel por plataforma (`internal/platform/`)

| Plataforma | Implementação | Por quê |
|---|---|---|
| Linux (`platform/linux`) | Interface WireGuard nativa do **kernel**, via `netlink` + `wgctrl` (mesma dupla que o `server/`) | Kernel já resolve TUN/crypto/roteamento sem dependência externa |
| Windows (`platform/windows`) | `wireguard-go` (userspace) + driver `wintun` | Windows não tem WireGuard no kernel; é o mesmo motor usado pelo cliente oficial |

## Rodando localmente (desenvolvimento, Linux)

Requer Go 1.25+, Node 18+ e o [CLI do Wails3](https://v3.wails.io/) (`go install github.com/wailsapp/wails/v3/cmd/wails3@latest`) e [`go-task`](https://taskfile.dev/).

```bash
task build   # instala deps do frontend, gera bindings TS e compila o binário em bin/
```

Para rodar a GUI (não precisa de privilégio até tentar conectar de verdade):

```bash
wails3 dev
```

Para rodar só o helper isoladamente (precisa de root/`CAP_NET_ADMIN` para de fato criar a interface):

```bash
sudo ./bin/xvpn-client --helper
```

### Testando sem GUI (headless)

`cmd/devtool-helper` e `cmd/devtool-e2e` existem só para isso: o binário Wails principal linka `libX11`/GTK/WebKit2GTK mesmo em modo `--helper`, o que quebra em ambientes headless (containers, CI). Esses dois comandos isolam helper e cliente IPC sem nenhuma dependência gráfica — úteis para testar enrollment/connect/disconnect/status ponta a ponta em Docker, por exemplo.

```bash
go build -o /tmp/devtool-helper ./cmd/devtool-helper
go build -o /tmp/devtool-e2e ./cmd/devtool-e2e

sudo /tmp/devtool-helper &            # roda o helper em background
/tmp/devtool-e2e enroll https://vpn.exemplo.com CODIGO-DE-CONVITE meu-dispositivo [mtu-opcional]
/tmp/devtool-e2e connect
/tmp/devtool-e2e status
/tmp/devtool-e2e disconnect
```

## MTU (achado da Fase 1 e 4)

O padrão (1420) é seguro na maioria das redes, mas atrás de outra VPN, CGNAT ou rede móvel restritiva pode ocorrer um "PMTU black hole" (handshake do WireGuard funciona, mas tráfego TCP grande — como TLS — trava). O enrollment aceita um MTU customizado opcional (ex.: `1200`) exatamente para esse caso; é um campo avançado na tela de enrollment da GUI.

## IPv6

O servidor sempre inclui `::/0` nas `AllowedIPs` do peer como blackhole anti-vazamento (o túnel só tem endereço/subnet IPv4 — ver `PLAN.md`). Em hosts sem stack IPv6 na interface criada (kernel com `ipv6.disable=1`, ou containers restritos), adicionar essa rota falha; o engine Linux trata isso como best-effort e não derruba a conexão IPv4 — sem IPv6 utilizável já não há vazamento possível de qualquer forma.

## DNS no Linux (split horizon)

O enrollment devolve `dns: ["10.66.66.1"]` (gateway da malha / dnsmasq em `wg0` no servidor). Ao conectar, o helper:

1. Cria a interface **`xvpn0`** (não `wg0` — esse nome é só do servidor).
2. Executa `resolvectl dns/domain/default-route` em `xvpn0` para split DNS: só `*.corp.ihuull.com` (inclui `*.ec2.corp.ihuull.com`) vai para `10.66.66.1`; o DNS público (Wi‑Fi, `home`, etc.) continua na interface física.
3. Grava um bloco `# xvpn-intranet` em `/etc/hosts` com os apps oficiais (`xgit.corp`, `xdriver.corp`, …) — necessário porque o Chrome com DNS-over-HTTPS ignora o `resolvectl`.

### O que é normal ver com a VPN ligada

`/etc/resolv.conf` **continua** apontando para o stub do systemd-resolved — isso é esperado, não é falha:

```text
nameserver 127.0.0.53
search home
```

O resolvedor real da intranet fica no **link** `xvpn0`, não no `resolv.conf` global:

```bash
resolvectl status xvpn0
# DNS Servers: 10.66.66.1
# DNS Domain: ~corp.ihuull.com

getent hosts xgit.corp.ihuull.com    # deve devolver 10.66.66.1
resolvectl query xgit.corp.ihuull.com
```

| Zona | Resolvedor com VPN ligada | Notas |
|------|---------------------------|-------|
| `*.corp.ihuull.com` | `10.66.66.1` via `xvpn0` | Intranet (dnsmasq no hub) |
| `*.ec2.corp.ihuull.com` | idem | Subdomínio de `corp.ihuull.com`; VMs XEC2 dinâmicas só existem no DNS da malha |
| `*.container.ihuull.com` | DNS público (ISP/Cloudflare) | Zona pública; **não** passa pelo túnel |

`dig @10.66.66.1 …` só é necessário para depurar o dnsmasq do servidor — o cliente não deve precisar disso no dia a dia.

### Se `*.corp` não resolver

1. Confirme o túnel: `ip link show xvpn0` (UP) e `ping -c1 10.66.66.1`.
2. Veja se o split DNS aplicou: `resolvectl status xvpn0` — se não houver `DNS Servers: 10.66.66.1`, reconecte depois de instalar o `.deb` (inclui regra polkit em `/etc/polkit-1/rules.d/50-xvpn-resolved.rules`) ou copie [`deploy/polkit/50-xvpn-resolved.rules`](./deploy/polkit/50-xvpn-resolved.rules) na instalação manual.
3. Logs do helper: `journalctl -u xvpn-client-helper -n 50` — procure `apply dns failed`.
4. `/etc/hosts`: `grep xvpn-intranet /etc/hosts` — apps estáticos devem resolver mesmo se o `resolvectl` falhar.
5. Chrome/Chromium: feche por completo após instalar (política `BuiltInDnsClientEnabled: false` no `.deb`) ou use o DNS do sistema.

**nsswitch:** em Ubuntu/Pop!_OS o padrão `hosts: files … dns` consulta `/etc/hosts` antes do DNS — não é preciso alterar `nsswitch.conf` se o bloco `xvpn-intranet` estiver presente.


## Testes

```bash
go test ./...
go vet ./...
gofmt -l .   # não deve listar nenhum arquivo
```

## Build de produção

```bash
task build                  # Linux, arquitetura atual
task build GOOS=windows     # cross-compile para Windows (ver build/windows/fetch-wintun.ps1 para o driver wintun.dll)
```

Binário resultante em `bin/` — nunca commitado (ver `PLAN.md` §11.1 e `.gitignore`).

## Integração com o desktop (ícone, menu, atalho) — Linux

`task build` já gera `build/linux/xvpn-client.desktop` (via `wails3 generate .desktop`, configurado em `build/linux/Taskfile.yml`). Depois de instalar o binário em `/usr/local/bin/xvpn-client` (seção abaixo), instale a integração gráfica em nível de usuário — não precisa de `sudo`:

```bash
mkdir -p ~/.local/share/icons/hicolor/128x128/apps ~/.local/share/applications

cp build/appicon.png ~/.local/share/icons/hicolor/128x128/apps/xvpn-client.png
cp build/linux/xvpn-client.desktop ~/.local/share/applications/xvpn-client.desktop   # menu de aplicativos
cp build/linux/xvpn-client.desktop ~/Desktop/xvpn-client.desktop                     # atalho na área de trabalho

chmod +x ~/Desktop/xvpn-client.desktop ~/.local/share/applications/xvpn-client.desktop
gio set ~/Desktop/xvpn-client.desktop metadata::trusted true 2>/dev/null || true   # GNOME/COSMIC: evita aviso de "não confiável"

gtk-update-icon-cache -f -t ~/.local/share/icons/hicolor 2>/dev/null || true
update-desktop-database ~/.local/share/applications 2>/dev/null || true
```

**Não** copie o `.desktop` para `~/.config/autostart/` — isso colidia com o autostart gerenciado pela GUI (`Preferências` → iniciar com o sistema, arquivo `xvpn-client-autostart.desktop`) e abria o XVPN duas vezes no login. O cliente também usa *single instance* do Wails: uma segunda invocação só traz a janela já aberta para frente.

## Empacotamento (Fase 7)

Artefatos gerados em `bin/` (nunca commitados — ver `PLAN.md` §11.1):

| Formato | Task | Observação |
|---|---|---|
| `.deb` (recomendado no Linux) | `task linux:create:deb` | Instala GUI + unit systemd do helper, cria grupo `xvpn` e usuário `xvpn-client-helper` no `postinstall` |
| AppImage | `task linux:create:appimage` | Binário portátil da GUI; o helper privilegiado **não** sobe sozinho — use o `.deb` para instalação completa |
| Instalador Windows (NSIS) | `task windows:create:nsis:installer` | Requer `wintun.dll` embutido (`build/windows/fetch-wintun.ps1` ou download manual) e `makensis`; registra o Windows Service `xvpn-client-helper` (`--helper`) |

A versão vem de `VERSION=…`, senão de `.release-please-manifest.json` (`client`), senão `git describe`, via [`build/scripts/resolve-version.sh`](./build/scripts/resolve-version.sh). Ela é injetada no binário (`-ldflags` → `internal/version`) e no metadado do `.deb` (`XVPN_VERSION`).

```bash
VERSION=0.1.0 task linux:create:deb
VERSION=0.1.0 task linux:create:appimage
VERSION=0.1.0 task windows:create:nsis:installer
```

Instalação típica no Linux (Debian/Ubuntu/Pop!_OS):

```bash
sudo apt install ./bin/xvpn-client.deb
# logout/login (ou newgrp xvpn) para o grupo entrar em vigor
xvpn-client
```

Downloads para usuários finais ficam no portal (`/download`, após login) apontando para [GitHub Releases](https://github.com/rootkit-lab/xvpn/releases).

## Windows Service do helper (Fase 70.2)

O instalador NSIS cria o serviço `xvpn-client-helper` (`sc create … binPath= "…\xvpn-client.exe" --helper`), start automático, conta LocalSystem. A GUI fala com ele via named pipe `\\.\pipe\xvpn-client-helper`. Estado do device: `%ProgramData%\XVPN\device.json`.

Validação E2E em VM: [`docs/runbooks/windows-e2e.md`](../../docs/runbooks/windows-e2e.md).

Dev sem Service (admin):

```powershell
.\bin\xvpn-client.exe --helper   # terminal 1
.\bin\xvpn-client.exe            # terminal 2 — GUI
```

## Instalação manual do helper (Linux, desenvolvimento)

O helper roda como serviço de sistema, com o mínimo de privilégio necessário (`CAP_NET_ADMIN`, não root) — ver [`deploy/systemd/xvpn-client-helper.service`](./deploy/systemd/xvpn-client-helper.service). Em produção prefira o `.deb` acima; para desenvolvimento sem pacote:

```bash
sudo groupadd -f xvpn
sudo useradd --system --no-create-home --shell /usr/sbin/nologin -g xvpn xvpn-client-helper
sudo usermod -aG xvpn "$USER"   # para a GUI (rodando como você) falar com o helper sem sudo

sudo cp bin/xvpn-client /usr/local/bin/xvpn-client
sudo cp deploy/systemd/xvpn-client-helper.service /etc/systemd/system/
sudo cp deploy/polkit/50-xvpn-resolved.rules /etc/polkit-1/rules.d/
# Chrome/Chromium: usar DNS do sistema para *.corp (opcional mas recomendado)
sudo mkdir -p /etc/opt/chrome/policies/managed /etc/chromium/policies/managed
sudo cp deploy/chromium/ihuull-corp-dns.json /etc/opt/chrome/policies/managed/
sudo cp deploy/chromium/ihuull-corp-dns.json /etc/chromium/policies/managed/
sudo systemctl daemon-reload
sudo systemctl enable --now xvpn-client-helper

# entra em vigor no novo grupo sem precisar deslogar:
newgrp xvpn
```
