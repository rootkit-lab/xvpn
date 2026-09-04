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

## Armadilhas já apanhadas em produção

Ambas fizeram o enroll de primeiro boot falhar **em silêncio** — o guest
arrancava no desktop e nada indicava que não estava na malha.

### 1. Nomes das entradas no ISO cidata

O NoCloud só aceita entradas chamadas exactamente `user-data` e `meta-data` na
raiz do ISO. Os ficheiros em disco são scoped à instância
(`ws-01-user-data`), logo o `genisoimage` **precisa** de `-graft-points`; passar
os caminhos crus publica-os pelo basename e o cloud-init rejeita o volume:

```
DataSourceNoCloud.py[WARNING]: device /dev/sr0 with label=cidata not a valid seed.
...
Cloud-init ... finished ... Datasource DataSourceNone.  Up 257.92 seconds
```

Confirmar num seed já gerado:

```bash
sudo mount -o loop,ro /var/lib/libvirt/images/xec2/<nome>-seed.iso /mnt
ls -1 /mnt   # tem de ser exactamente: meta-data  user-data
sudo umount /mnt
```

### 2. Ciclo de ordenação do `xvdi-enroll.service`

Com `WantedBy=multi-user.target`, um `After=cloud-final.service` cria ciclo; o
systemd apaga um job para o quebrar e o unit **nunca corre**:

```
multi-user.target: Found ordering cycle on cloud-final.service/stop
multi-user.target: Found dependency on xvdi-enroll.service/stop
Job cloud-final.service/stop deleted to break ordering cycle ...
# e no cloud-init-output.log: "Job for xvdi-enroll.service canceled."
```

O unit ordena-se só por `network-online.target` + `xvpn-client-helper.service`;
quem o dispara é o `runcmd` do cloud-init, e o `ConditionPathExists` cobre o
boot em que o convite ainda não foi escrito.

### Aplicar o unit corrigido a uma imagem já baked

Um bake novo (`--xvdi`) já sai correcto. Para corrigir a imagem existente sem
refazer o bake — **com todas as estações desligadas**, senão o overlay em uso
mantém um lock de leitura sobre o backing file e o `virt-customize` falha com
`Failed to get "write" lock`:

```bash
virsh list --all   # nenhuma estação a correr sobre a golden
export LIBGUESTFS_BACKEND=direct   # o backend libvirt falha neste host
virt-customize -a /var/lib/libvirt/images/xvdi-ubuntu-24.04.qcow2 \
  --copy-in /tmp/xvdi-enroll.service:/etc/systemd/system/
```

## Notas de capacidade

O host é single-node com **12 vCPU**. Estações são `ec2.small`; confirme
`virsh list --all`, `free -g` e `df -h /var/lib/libvirt/images` antes de
provisionar, e termine instâncias de teste no fim.
