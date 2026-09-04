# Runbook — bake da golden image XVDI

Como produzir e semear a imagem `ami-xvdi-ubuntu-2404` (estação de trabalho
gerida do XVDI) no host de produção `nc-ph-3726` (`66.29.147.100`).

Issue de origem: [#174](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/174) ·
épico [#173](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/173).

## O que a imagem contém

Derivada de `ami-ubuntu-2404-desktop` (GDM + Xorg) via `virt-customize`:

| Camada | Detalhe |
|---|---|
| `xvpn-client` | `.deb` do release (`/usr/local/bin/xvpn-client` + helper systemd) |
| VSCode | `.deb` oficial da Microsoft (`code`) |
| Cursor | AppImage pinado em `/opt/cursor/cursor.AppImage` — *best-effort* |
| code-server | opcional, `XVDI_CODE_SERVER=1` |
| Autologin | GDM autologin do utilizador `ubuntu` |
| First-boot enroll | `xvdi-enroll.service` + `/usr/local/sbin/xvdi-enroll.sh` |
| cloud-init | datasource fixado em `NoCloud`; estado limpo para reexecutar no 1.º boot |

## Bake

O `.deb` do cliente **não** é gerado pelo script — passe o artefacto do release
em `XVDI_XVPN_DEB` (caminho local no host ou URL):

```bash
# no host de produção, como root
cd /root/xvpn   # checkout do repo
sudo XVDI_XVPN_DEB=/root/xvpn-client_amd64.deb \
  ./scripts/xec2-fetch-images.sh --xvdi
```

Flags úteis:

```bash
XVDI_CODE_SERVER=1      # baker o code-server (IDE no browser)
XVDI_AUTOLOGIN_USER=ubuntu
XVDI_DISK_GB=50
CURSOR_APPIMAGE_URL=…   # se o caminho do CDN rodar
VSCODE_DEB_URL=…
```

Saída: `/var/lib/libvirt/images/xvdi-ubuntu-24.04.qcow2`.

O bake é idempotente: se o qcow2 já existir, o script faz `skip`. Para
refazer, remova o ficheiro primeiro. Se `XVDI_XVPN_DEB` não for passado, a
imagem sai **sem** VPN (só IDEs) e o enroll de primeiro boot não corre — o
script avisa em `WARN`.

Degradação esperada: se o download do Cursor falhar, o bake continua e a
estação fica **só com VSCode** (comportamento pedido em #174, "se possível").

## Como o enroll de primeiro boot funciona

1. O control plane do XVDI ([#175](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/175))
   cria a instância XEC2 com `user_data` cloud-init que escreve
   `/etc/xvpn-enroll/invite` (token de convite **uso único**) e
   `/etc/xvpn-enroll/url`.
2. O driver (`server/internal/provision/xec2.go`) empacota `meta-data` +
   `user-data` num ISO com label `cidata` (`genisoimage`) e anexa-o ao domínio
   como cdrom read-only — é isto que faz o cloud-init **correr de facto** no
   guest (antes o user-data ficava só em `<metadata>` do libvirt).
3. `xvdi-enroll.service` espera o socket do helper
   (`/run/xvpn-client/helper.sock`) e corre
   `xvpn-client enroll <url> <invite> xvdi-<hostname>` seguido de
   `xvpn-client connect`.
4. O token é apagado com `shred` após o enroll — um reboot nunca repete o
   convite.

### Invariante de segurança

A **chave privada WireGuard é gerada dentro do guest**. O enroll headless usa o
mesmo caminho da GUI: `internal/apiclient.Enroll` chama
`wgtypes.GeneratePrivateKey()` no processo do helper e o `POST
/api/devices/enroll` leva **só a chave pública**. O servidor nunca emite nem
transporta chave privada. Não altere este fluxo.

## Verificação

```bash
# host: imagem existe e tem tamanho esperado
qemu-img info /var/lib/libvirt/images/xvdi-ubuntu-24.04.qcow2

# guest (via consola VNC ou após entrar na malha)
systemctl status xvdi-enroll.service
sudo wg show                      # peer da estação
which code && ls /opt/cursor/     # IDEs
loginctl                          # sessão gráfica com autologin

# host: o peer da estação aparece na malha
sudo wg show wg0 | grep -A3 <public-key-da-estação>
```

## Notas de capacidade

O host é single-node com **12 vCPU**. Estações são `ec2.small`; confirme
`virsh list --all`, `free -g` e `df -h /var/lib/libvirt/images` antes de
provisionar, e termine instâncias de teste no fim.
