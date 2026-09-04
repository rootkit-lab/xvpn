#!/usr/bin/env bash
# Seed XEC2 guest images under /var/lib/libvirt/images/ from official sources.
# Run as root on the KVM host (nc-ph-3726). Does not touch wg0/nginx/mongo.
#
# Usage:
#   sudo ./scripts/xec2-fetch-images.sh              # core set
#   sudo ./scripts/xec2-fetch-images.sh --extras     # + debian/alpine/fedora
#   sudo ./scripts/xec2-fetch-images.sh --desktop    # + Kali XFCE / Ubuntu Desktop / Pop / Parrot
#   sudo XVDI_XVPN_DEB=/path/xvpn-client.deb ./scripts/xec2-fetch-images.sh --xvdi  # XVDI golden workstation
#   sudo ./scripts/xec2-fetch-images.sh --windows-iso # try MS Evaluation ISO only
#   sudo ./scripts/xec2-fetch-images.sh ami-ubuntu-2404 ami-kali-xfce
#
# Legal:
#   - Windows: Microsoft Evaluation / BYOL only — no cracks/torrents.
#   - RouterOS CHR: official MikroTik image (trial/free tier).
#   - Parrot: official Home qcow2 from parrotsec mirrors.
#   - Pop!_OS: System76 APT packages on Ubuntu 24.04 cloud (no official Pop cloud qcow2).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
IMG_DIR="${XEC2_IMG_DIR:-/var/lib/libvirt/images}"
TMP_DIR="${XEC2_TMP_DIR:-/var/lib/libvirt/images/.fetch-tmp}"
MIN_FREE_GB="${XEC2_MIN_FREE_GB:-40}"
DESKTOP_DISK_GB="${XEC2_DESKTOP_DISK_GB:-40}"

# Pin versions (bump consciously).
UBUNTU_2404_URL="https://cloud-images.ubuntu.com/noble/current/noble-server-cloudimg-amd64.img"
UBUNTU_2204_URL="https://cloud-images.ubuntu.com/jammy/current/jammy-server-cloudimg-amd64.img"
KALI_URL="https://kali.download/cloud-images/current/kali-linux-2026.2-cloud-genericcloud-amd64.tar.xz"
CHR_VER="${XEC2_CHR_VER:-7.21.5}"
CHR_URL="https://download.mikrotik.com/routeros/${CHR_VER}/chr-${CHR_VER}.img.zip"
DEBIAN_URL="https://cloud.debian.org/images/cloud/bookworm/latest/debian-12-genericcloud-amd64.qcow2"
# Alpine virt cloud (uefi/bios x86_64) — official dl-cdn
ALPINE_VER="${XEC2_ALPINE_VER:-3.20.3}"
ALPINE_URL="https://dl-cdn.alpinelinux.org/alpine/v${ALPINE_VER%.*}/releases/cloud/nocloud_alpine-${ALPINE_VER}-x86_64-bios-cloudinit-r0.qcow2"
FEDORA_URL="https://download.fedoraproject.org/pub/fedora/linux/releases/40/Cloud/x86_64/images/Fedora-Cloud-Base-Generic.x86_64-40-1.14.qcow2"
# Microsoft Evaluation Center → static Eval ISO (Windows Server 2022).
# Override with XEC2_WIN_EVAL_ISO_URL if Microsoft rotates the CDN path.
# Never use cracks/torrents — Evaluation / BYOL only.
WIN_EVAL_ISO_URL="${XEC2_WIN_EVAL_ISO_URL:-https://software-static.download.prss.microsoft.com/sg/download/888969d5-f34g-4e03-ac9d-1f9786c66749/SERVER_EVAL_x64FRE_en-us.iso}"
# Parrot Home desktop qcow2 (official mirrors — Security edition is ~10 G; Home is enough for DE+VNC).
PARROT_VER="${XEC2_PARROT_VER:-7.3}"
PARROT_URL="${XEC2_PARROT_URL:-https://ftp2.osuosl.org/pub/parrotos/iso/${PARROT_VER}/Parrot-home-${PARROT_VER}_amd64.qcow2.zip}"
# Pop!_OS keyring + release repo (noble) — layered on Ubuntu 24.04 cloud.
POP_KEYRING_DEB="${XEC2_POP_KEYRING_DEB:-https://apt.pop-os.org/release/pool/noble/keyring/356a75e405d00a23889998d2e8f2508a9e67b535/pop-keyring_1.0.0~1641313934~24.04~356a75e_all.deb}"
POP_RELEASE_LIST='deb [arch=amd64] http://apt.pop-os.org/release noble main'

# XVDI golden workstation (#174): Ubuntu Desktop + xvpn-client + VSCode + Cursor.
# xvpn-client .deb: pass the release artifact (path or URL). When unset the bake
# skips the VPN install and only the IDEs/DE are baked (enroll wired later by #175).
XVDI_XVPN_DEB="${XVDI_XVPN_DEB:-}"
# VSCode official .deb (Microsoft CDN "stable" redirect → code_*_amd64.deb).
VSCODE_DEB_URL="${VSCODE_DEB_URL:-https://update.code.visualstudio.com/latest/linux-deb-x64/stable}"
# Cursor Linux AppImage — best-effort ("se possível"). Override if the CDN path rotates.
CURSOR_APPIMAGE_URL="${CURSOR_APPIMAGE_URL:-https://downloader.cursor.sh/linux/appImage/x64}"
# code-server (browser IDE) is optional: set XVDI_CODE_SERVER=1 to bake it in.
XVDI_CODE_SERVER="${XVDI_CODE_SERVER:-0}"
XVDI_AUTOLOGIN_USER="${XVDI_AUTOLOGIN_USER:-ubuntu}"
XVDI_DISK_GB="${XVDI_DISK_GB:-50}"

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "missing command: $1 (install qemu-utils / curl / unzip / xz-utils)" >&2
    exit 1
  }
}

check_disk() {
  local avail_kb avail_gb
  avail_kb=$(df -Pk "$IMG_DIR" | awk 'NR==2 {print $4}')
  avail_gb=$((avail_kb / 1024 / 1024))
  echo "disk free on $IMG_DIR: ${avail_gb}G (min ${MIN_FREE_GB}G)"
  if (( avail_gb < MIN_FREE_GB )); then
    echo "refusing: less than ${MIN_FREE_GB}G free" >&2
    exit 1
  fi
}

download() {
  local url="$1" dest="$2"
  echo "GET $url → $dest"
  curl -fL --retry 3 --retry-delay 5 -o "$dest.partial" "$url"
  mv -f "$dest.partial" "$dest"
}

ensure_qcow_from_img() {
  # Ubuntu cloud images are often raw .img — convert to qcow2 destination.
  local src="$1" dest="$2"
  if file "$src" | grep -qi qcow; then
    cp -f "$src" "$dest"
  else
    qemu-img convert -p -f raw -O qcow2 "$src" "$dest"
  fi
}

fetch_ubuntu_2404() {
  local dest="$IMG_DIR/ubuntu-24.04.qcow2"
  [[ -f "$dest" ]] && { echo "skip $dest (exists)"; return 0; }
  local raw="$TMP_DIR/noble-server-cloudimg-amd64.img"
  download "$UBUNTU_2404_URL" "$raw"
  ensure_qcow_from_img "$raw" "$dest"
  rm -f "$raw"
  qemu-img info "$dest" | head -5
}

fetch_ubuntu_2204() {
  local dest="$IMG_DIR/ubuntu-22.04.qcow2"
  [[ -f "$dest" ]] && { echo "skip $dest (exists)"; return 0; }
  local raw="$TMP_DIR/jammy-server-cloudimg-amd64.img"
  download "$UBUNTU_2204_URL" "$raw"
  ensure_qcow_from_img "$raw" "$dest"
  rm -f "$raw"
  qemu-img info "$dest" | head -5
}

fetch_kali() {
  local dest="$IMG_DIR/kali-rolling.qcow2"
  [[ -f "$dest" ]] && { echo "skip $dest (exists)"; return 0; }
  local xz="$TMP_DIR/kali-cloud.tar.xz"
  download "$KALI_URL" "$xz"
  mkdir -p "$TMP_DIR/kali-extract"
  tar -xJf "$xz" -C "$TMP_DIR/kali-extract"
  local raw
  raw=$(find "$TMP_DIR/kali-extract" -type f \( -name '*.raw' -o -name '*.img' -o -name '*.qcow2' \) | head -1)
  if [[ -z "$raw" ]]; then
    echo "kali archive: no disk image found" >&2
    ls -la "$TMP_DIR/kali-extract" >&2 || true
    exit 1
  fi
  if [[ "$raw" == *.qcow2 ]]; then
    cp -f "$raw" "$dest"
  else
    qemu-img convert -p -f raw -O qcow2 "$raw" "$dest"
  fi
  rm -rf "$TMP_DIR/kali-extract" "$xz"
  qemu-img info "$dest" | head -5
}

fetch_routeros() {
  local dest="$IMG_DIR/routeros-chr.qcow2"
  [[ -f "$dest" ]] && { echo "skip $dest (exists)"; return 0; }
  local zip="$TMP_DIR/chr-${CHR_VER}.img.zip"
  download "$CHR_URL" "$zip"
  unzip -o -d "$TMP_DIR" "$zip"
  local img="$TMP_DIR/chr-${CHR_VER}.img"
  [[ -f "$img" ]] || img=$(find "$TMP_DIR" -maxdepth 1 -name 'chr-*.img' | head -1)
  qemu-img convert -p -f raw -O qcow2 "$img" "$dest"
  rm -f "$zip" "$img"
  qemu-img info "$dest" | head -5
}

fetch_debian() {
  local dest="$IMG_DIR/debian-12.qcow2"
  [[ -f "$dest" ]] && { echo "skip $dest (exists)"; return 0; }
  download "$DEBIAN_URL" "$dest"
  qemu-img info "$dest" | head -5
}

fetch_alpine() {
  local dest="$IMG_DIR/alpine.qcow2"
  [[ -f "$dest" ]] && { echo "skip $dest (exists)"; return 0; }
  if ! download "$ALPINE_URL" "$dest"; then
    echo "WARN: Alpine URL failed (version pin?). Skip alpine." >&2
    rm -f "$dest.partial" || true
    return 0
  fi
  qemu-img info "$dest" | head -5
}

fetch_fedora() {
  local dest="$IMG_DIR/fedora-server.qcow2"
  [[ -f "$dest" ]] && { echo "skip $dest (exists)"; return 0; }
  if ! download "$FEDORA_URL" "$dest"; then
    echo "WARN: Fedora URL failed. Skip fedora." >&2
    rm -f "$dest.partial" || true
    return 0
  fi
  qemu-img info "$dest" | head -5
}

fetch_windows_iso() {
  # Downloads Evaluation ISO only. Building a bootable qcow2 requires
  # virt-install + unattended answer file (operator step) — see README note.
  local iso="$IMG_DIR/iso/windows-server-2022-eval.iso"
  mkdir -p "$IMG_DIR/iso"
  if [[ -f "$iso" ]]; then
    echo "skip $iso (exists)"
    return 0
  fi
  echo "Fetching Windows Server 2022 Evaluation ISO (Microsoft only)…"
  if ! curl -fL --retry 2 -o "$iso.partial" "$WIN_EVAL_ISO_URL"; then
    echo "BLOCKED: could not download Windows Eval ISO automatically." >&2
    echo "  Download manually from Microsoft Evaluation Center and place at:" >&2
    echo "  $iso" >&2
    echo "  Then: virt-install … → $IMG_DIR/windows-server-2022.qcow2" >&2
    rm -f "$iso.partial" || true
    return 1
  fi
  # Reject HTML interstitial pages pretending to be ISO.
  if file "$iso.partial" | grep -qiE 'HTML|ASCII text'; then
    echo "BLOCKED: Microsoft returned HTML (EULA/form), not an ISO." >&2
    echo "  Place Evaluation ISO at $iso manually (no cracks)." >&2
    rm -f "$iso.partial"
    return 1
  fi
  mv -f "$iso.partial" "$iso"
  ls -lh "$iso"
  echo "NOTE: qcow2 not built yet. Run virt-install from this ISO to create"
  echo "  $IMG_DIR/windows-server-2022.qcow2 (Evaluation / BYOL only)."
}

# --- Desktop AMIs (#172): grow cloud base + install DE + enable DM on :0 ---

clone_resize_base() {
  local src="$1" dest="$2" size_gb="${3:-$DESKTOP_DISK_GB}"
  if [[ ! -f "$src" ]]; then
    echo "missing base image: $src (fetch cloud AMI first)" >&2
    return 1
  fi
  echo "clone $src → $dest (${size_gb}G)"
  cp -f "$src" "$dest"
  qemu-img resize "$dest" "${size_gb}G"
  # Expand root FS inside guest (cloud images usually single ext4 partition).
  virt-customize -a "$dest" --network \
    --run-command 'growpart /dev/sda 1 2>/dev/null || growpart /dev/vda 1 2>/dev/null || true; resize2fs /dev/sda1 2>/dev/null || resize2fs /dev/vda1 2>/dev/null || true' \
    || echo "WARN: growpart/resize2fs best-effort failed (continuing)"
}

enable_graphical_dm() {
  # $1=disk $2=dm unit (lightdm|gdm3|sddm) $3=optional autologin user
  local disk="$1" dm="$2" user="${3:-}"
  local cmds=(
    --run-command "systemctl set-default graphical.target"
    --run-command "systemctl enable ${dm}.service || systemctl enable ${dm} || true"
  )
  if [[ -n "$user" ]]; then
    case "$dm" in
      lightdm)
        cmds+=(
          --run-command "mkdir -p /etc/lightdm/lightdm.conf.d"
          --run-command "printf '[Seat:*]\\nautologin-user=${user}\\nautologin-user-timeout=0\\n' > /etc/lightdm/lightdm.conf.d/50-xec2-autologin.conf"
        )
        ;;
      gdm3)
        cmds+=(
          --run-command "mkdir -p /etc/gdm3"
          --run-command "if grep -q '^\\[daemon\\]' /etc/gdm3/custom.conf 2>/dev/null; then sed -i 's/^#\\?AutomaticLoginEnable=.*/AutomaticLoginEnable=true/; s/^#\\?AutomaticLogin=.*/AutomaticLogin=${user}/' /etc/gdm3/custom.conf; else printf '[daemon]\\nAutomaticLoginEnable=true\\nAutomaticLogin=${user}\\n' > /etc/gdm3/custom.conf; fi"
        )
        ;;
    esac
  fi
  virt-customize -a "$disk" --network "${cmds[@]}"
}

fetch_kali_xfce() {
  local dest="$IMG_DIR/kali-xfce.qcow2"
  [[ -f "$dest" ]] && { echo "skip $dest (exists)"; return 0; }
  need_cmd virt-customize
  fetch_kali
  clone_resize_base "$IMG_DIR/kali-rolling.qcow2" "$dest" "$DESKTOP_DISK_GB"
  echo "installing kali-desktop-xfce (long)…"
  virt-customize -a "$dest" --network \
    --install kali-desktop-xfce,xorg,lightdm,dbus-x11 \
    --run-command 'DEBIAN_FRONTEND=noninteractive apt-get -y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold install kali-desktop-xfce xorg lightdm dbus-x11 || true'
  enable_graphical_dm "$dest" lightdm kali
  chown libvirt-qemu:kvm "$dest" 2>/dev/null || true
  qemu-img info "$dest" | head -5
}

fetch_ubuntu_2404_desktop() {
  local dest="$IMG_DIR/ubuntu-24.04-desktop.qcow2"
  [[ -f "$dest" ]] && { echo "skip $dest (exists)"; return 0; }
  need_cmd virt-customize
  fetch_ubuntu_2404
  clone_resize_base "$IMG_DIR/ubuntu-24.04.qcow2" "$dest" "$DESKTOP_DISK_GB"
  echo "installing ubuntu-desktop-minimal (long)…"
  virt-customize -a "$dest" --network \
    --update \
    --install ubuntu-desktop-minimal,xorg,gdm3,dbus-x11
  enable_graphical_dm "$dest" gdm3 ubuntu
  chown libvirt-qemu:kvm "$dest" 2>/dev/null || true
  qemu-img info "$dest" | head -5
}

fetch_pop_os_desktop() {
  local dest="$IMG_DIR/pop-os-desktop.qcow2"
  [[ -f "$dest" ]] && { echo "skip $dest (exists)"; return 0; }
  need_cmd virt-customize
  # Prefer Ubuntu Desktop base (already has GDM/:0); else server cloud + desktop packages.
  local base="$IMG_DIR/ubuntu-24.04-desktop.qcow2"
  if [[ -f "$base" ]]; then
    echo "using $base as Pop seed base"
    cp -f "$base" "$dest"
  else
    fetch_ubuntu_2404
    clone_resize_base "$IMG_DIR/ubuntu-24.04.qcow2" "$dest" "$DESKTOP_DISK_GB"
    virt-customize -a "$dest" --network --update --install ubuntu-desktop-minimal,xorg,gdm3,dbus-x11
  fi
  local keydeb="$TMP_DIR/pop-keyring.deb"
  download "$POP_KEYRING_DEB" "$keydeb"
  echo "layering Pop!_OS Cosmic session (skip pop-desktop/pop-default-settings — conflicts on Ubuntu cloud)…"
  virt-customize -a "$dest" --network \
    --copy-in "$keydeb:/tmp/" \
    --run-command 'dpkg -i /tmp/pop-keyring.deb || apt-get -y -f install' \
    --run-command "printf '%s\\n' '$POP_RELEASE_LIST' > /etc/apt/sources.list.d/pop-os-release.list" \
    --run-command 'apt-get update' \
    --run-command 'DEBIAN_FRONTEND=noninteractive apt-get -y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold install cosmic-session cosmic-comp gdm3 xorg dbus-x11 || true'
  enable_graphical_dm "$dest" gdm3 ubuntu
  chown libvirt-qemu:kvm "$dest" 2>/dev/null || true
  qemu-img info "$dest" | head -5
}

fetch_parrot_desktop() {
  local dest="$IMG_DIR/parrot-desktop.qcow2"
  [[ -f "$dest" ]] && { echo "skip $dest (exists)"; return 0; }
  local zip="$TMP_DIR/parrot-home.qcow2.zip"
  download "$PARROT_URL" "$zip"
  mkdir -p "$TMP_DIR/parrot-extract"
  unzip -o -d "$TMP_DIR/parrot-extract" "$zip"
  local qcow
  qcow=$(find "$TMP_DIR/parrot-extract" -type f -name '*.qcow2' | head -1)
  if [[ -z "$qcow" ]]; then
    echo "parrot zip: no qcow2 found" >&2
    ls -la "$TMP_DIR/parrot-extract" >&2 || true
    exit 1
  fi
  cp -f "$qcow" "$dest"
  qemu-img resize "$dest" "${DESKTOP_DISK_GB}G" || true
  # Official Home image already ships a desktop; ensure graphical target + DM.
  if command -v virt-customize >/dev/null 2>&1; then
    virt-customize -a "$dest" --network \
      --run-command 'systemctl set-default graphical.target || true' \
      --run-command 'systemctl enable lightdm.service 2>/dev/null || systemctl enable gdm3.service 2>/dev/null || systemctl enable sddm.service 2>/dev/null || true' \
      || echo "WARN: parrot DM enable best-effort failed"
  fi
  rm -rf "$TMP_DIR/parrot-extract" "$zip"
  chown libvirt-qemu:kvm "$dest" 2>/dev/null || true
  qemu-img info "$dest" | head -5
}

# --- XVDI golden workstation (#174) ---
# Layers on the Ubuntu Desktop base: xvpn-client (VPN pré-instalado), VSCode,
# Cursor (best-effort), optional code-server, autologin and a first-boot enroll
# unit. The WG private key is generated in-guest at enroll time — never baked.
fetch_xvdi_ubuntu() {
  local dest="$IMG_DIR/xvdi-ubuntu-24.04.qcow2"
  [[ -f "$dest" ]] && { echo "skip $dest (exists)"; return 0; }
  need_cmd virt-customize

  # Base: reuse Ubuntu Desktop AMI (has GDM/:0); build it if missing.
  local base="$IMG_DIR/ubuntu-24.04-desktop.qcow2"
  [[ -f "$base" ]] || fetch_ubuntu_2404_desktop
  clone_resize_base "$base" "$dest" "$XVDI_DISK_GB"

  # 1) xvpn-client (VPN pré-instalado). Optional: bake IDEs even without it.
  if [[ -n "$XVDI_XVPN_DEB" ]]; then
    local vpndeb="$TMP_DIR/xvpn-client.deb"
    if [[ -f "$XVDI_XVPN_DEB" ]]; then
      cp -f "$XVDI_XVPN_DEB" "$vpndeb"
    else
      download "$XVDI_XVPN_DEB" "$vpndeb"
    fi
    virt-customize -a "$dest" --network \
      --copy-in "$vpndeb:/tmp/" \
      --run-command 'DEBIAN_FRONTEND=noninteractive apt-get -y install /tmp/xvpn-client.deb || (dpkg -i /tmp/xvpn-client.deb; apt-get -y -f install)' \
      --run-command 'rm -f /tmp/xvpn-client.deb' \
      --run-command 'mkdir -p /usr/local/lib/xvpn /etc/sysctl.d; if [ -x /usr/local/bin/xvpn-client ] && [ ! -f /usr/local/lib/xvpn/xvpn-client.bin ]; then mv /usr/local/bin/xvpn-client /usr/local/lib/xvpn/xvpn-client.bin; printf "%s\n" "#!/bin/bash" "export WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1" "export WEBKIT_DISABLE_DMABUF_RENDERER=1" "exec /usr/local/lib/xvpn/xvpn-client.bin \"\$@\"" > /usr/local/bin/xvpn-client; chmod 755 /usr/local/bin/xvpn-client; fi; printf "%s\n" "kernel.apparmor_restrict_unprivileged_userns = 0" > /etc/sysctl.d/99-xvdi-webkit.conf'
  else
    echo "WARN: XVDI_XVPN_DEB unset — baking IDEs only (VPN enroll wired by #175)." >&2
  fi

  # 2) VSCode (.deb oficial Microsoft).
  local codedeb="$TMP_DIR/vscode.deb"
  if download "$VSCODE_DEB_URL" "$codedeb"; then
    virt-customize -a "$dest" --network \
      --copy-in "$codedeb:/tmp/" \
      --run-command 'DEBIAN_FRONTEND=noninteractive apt-get -y install /tmp/vscode.deb || (dpkg -i /tmp/vscode.deb; apt-get -y -f install)' \
      --run-command 'rm -f /tmp/vscode.deb'
  else
    echo "WARN: VSCode .deb download failed — skipping VSCode." >&2
  fi

  # 3) Cursor AppImage — best-effort ("se possível"); degrade to VSCode-only.
  local cursorimg="$TMP_DIR/cursor.AppImage"
  if download "$CURSOR_APPIMAGE_URL" "$cursorimg" && file "$cursorimg" | grep -qiE 'ELF|executable'; then
    virt-customize -a "$dest" --network \
      --run-command 'mkdir -p /opt/cursor' \
      --copy-in "$cursorimg:/opt/cursor/" \
      --run-command 'chmod +x /opt/cursor/cursor.AppImage' \
      --run-command 'printf "[Desktop Entry]\nName=Cursor\nExec=/opt/cursor/cursor.AppImage --no-sandbox\nIcon=cursor\nType=Application\nCategories=Development;\n" > /usr/share/applications/cursor.desktop'
    rm -f "$cursorimg"
  else
    echo "WARN: Cursor AppImage unavailable/invalid — VSCode only (se possível)." >&2
    rm -f "$cursorimg" "$cursorimg.partial" 2>/dev/null || true
  fi

  # 4) code-server (optional browser IDE).
  if [[ "$XVDI_CODE_SERVER" == "1" ]]; then
    virt-customize -a "$dest" --network \
      --run-command 'curl -fsSL https://code-server.dev/install.sh | sh || echo "WARN: code-server install failed"'
  fi

  # 5) First-boot XVPN enroll helper + unit (token comes from cloud-init user-data).
  local helper="$TMP_DIR/xvdi-enroll.sh" unit="$TMP_DIR/xvdi-enroll.service"
  cat > "$helper" <<'EOS'
#!/bin/bash
# XVDI first-boot XVPN enroll. The invite token/URL are dropped by the XVDI
# control plane via cloud-init user-data. The WireGuard private key is generated
# INSIDE this guest by the xvpn-client helper — the server only ever receives the
# public key and never mints a private one.
set -euo pipefail
INVITE_FILE=/etc/xvpn-enroll/invite
URL_FILE=/etc/xvpn-enroll/url
[ -f "$INVITE_FILE" ] || { echo "xvdi-enroll: no invite token; skip"; exit 0; }
INVITE="$(tr -d '[:space:]' < "$INVITE_FILE")"
URL="$(tr -d '[:space:]' < "$URL_FILE" 2>/dev/null || true)"
[ -n "$URL" ] || URL=https://xvpn.ihuull.com
DEVICE="xvdi-$(hostname)"

XVPN_BIN=/usr/local/bin/xvpn-client
[ -x "$XVPN_BIN" ] || { echo "xvdi-enroll: xvpn-client not installed; leaving invite for retry" >&2; exit 0; }

# The privileged helper owns the tunnel and the keypair; wait for its IPC socket.
systemctl start xvpn-client-helper.service >/dev/null 2>&1 || true
for _ in $(seq 1 30); do
  [ -S /run/xvpn-client/helper.sock ] && break
  sleep 2
done

"$XVPN_BIN" enroll "$URL" "$INVITE" "$DEVICE"
"$XVPN_BIN" connect || echo "xvdi-enroll: enrolled but connect failed (retry next boot)" >&2
# Single-use invite: drop it so a reboot can never replay the token.
shred -u "$INVITE_FILE" 2>/dev/null || rm -f "$INVITE_FILE"
EOS
  cat > "$unit" <<'EOS'
[Unit]
Description=XVDI first-boot XVPN enroll
# Não ordenar por cloud-final.service: com WantedBy=multi-user.target isso faz
# um ciclo de ordenação, o systemd apaga um job para o quebrar e o enroll nunca
# corre ("Job for xvdi-enroll.service canceled"). O cloud-init arranca este
# unit explicitamente no runcmd; o ConditionPathExists cobre o boot em que o
# convite ainda não foi escrito.
After=network-online.target xvpn-client-helper.service
Wants=network-online.target xvpn-client-helper.service
ConditionPathExists=/etc/xvpn-enroll/invite

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/xvdi-enroll.sh
RemainAfterExit=true

[Install]
WantedBy=multi-user.target
EOS
  virt-customize -a "$dest" --network \
    --copy-in "$helper:/usr/local/sbin/" \
    --run-command 'chmod 0755 /usr/local/sbin/xvdi-enroll.sh' \
    --copy-in "$unit:/etc/systemd/system/" \
    --run-command 'systemctl enable xvdi-enroll.service || true' \
    --run-command 'mkdir -p /etc/xvpn-enroll'
  rm -f "$helper" "$unit"

  # 6) cloud-init: pin the NoCloud datasource (the control plane delivers the
  # seed as a cidata cdrom) and reset state so first boot really re-runs and
  # picks the seed up — the desktop bake above already booted nothing, but the
  # base cloud image may carry cloud-init state from its own build.
  virt-customize -a "$dest" --network \
    --run-command 'printf "datasource_list: [ NoCloud, None ]\n" > /etc/cloud/cloud.cfg.d/90-xvdi-nocloud.cfg' \
    --run-command 'cloud-init clean --logs || rm -rf /var/lib/cloud/instances /var/lib/cloud/instance || true'

  # 7) Autologin + graphical target.
  enable_graphical_dm "$dest" gdm3 "$XVDI_AUTOLOGIN_USER"
  # GUI talks to helper via /run/xvpn-client/helper.sock (group xvpn). Autologin
  # user must be in that group or the app shows "serviço indisponível".
  virt-customize -a "$dest" --run-command "usermod -aG xvpn ${XVDI_AUTOLOGIN_USER} 2>/dev/null || true"
  # rootkitOs wallpaper (scripts/xvdi/rootkitos-wallpaper.jpg)
  local wall="$SCRIPT_DIR/xvdi/rootkitos-wallpaper.jpg"
  if [[ -f "$wall" ]]; then
    virt-customize -a "$dest" \
      --mkdir /usr/share/backgrounds/xvdi \
      --copy-in "$wall:/usr/share/backgrounds/xvdi/" \
      --run-command 'mv /usr/share/backgrounds/xvdi/rootkitos-wallpaper.jpg /usr/share/backgrounds/xvdi/rootkitos.jpg 2>/dev/null || true' \
      --run-command "mkdir -p /etc/dconf/db/local.d /etc/dconf/profile; printf '%s\n' '[org/gnome/desktop/background]' \"picture-uri='file:///usr/share/backgrounds/xvdi/rootkitos.jpg'\" \"picture-uri-dark='file:///usr/share/backgrounds/xvdi/rootkitos.jpg'\" \"picture-options='zoom'\" '' '[org/gnome/desktop/screensaver]' \"picture-uri='file:///usr/share/backgrounds/xvdi/rootkitos.jpg'\" > /etc/dconf/db/local.d/01-xvdi-wallpaper; grep -q system-db:local /etc/dconf/profile/user 2>/dev/null || printf '%s\n' 'user-db:user' 'system-db:local' > /etc/dconf/profile/user; dconf update || true"
  else
    echo "WARN: $wall missing — skip rootkitOs wallpaper" >&2
  fi
  # Stack manifest (portal + guest) — versioned with AMI bake.
  local stack_json="$SCRIPT_DIR/xvdi/stack.json"
  if [[ ! -f "$stack_json" ]]; then
    stack_json="$(cd "$SCRIPT_DIR/.." && pwd)/server/web/src/data/xvdi-stack.json"
  fi
  if [[ -f "$stack_json" ]]; then
    virt-customize -a "$dest" \
      --mkdir /usr/share/xvdi \
      --copy-in "$stack_json:/usr/share/xvdi/" \
      --run-command 'test -f /usr/share/xvdi/stack.json || mv /usr/share/xvdi/xvdi-stack.json /usr/share/xvdi/stack.json 2>/dev/null || true' \
      --run-command 'chmod 0644 /usr/share/xvdi/stack.json 2>/dev/null || true'
  else
    echo "WARN: stack.json missing — skip AMI stack snapshot" >&2
  fi
  chown libvirt-qemu:kvm "$dest" 2>/dev/null || true
  qemu-img info "$dest" | head -5
}

fetch_one() {
  case "$1" in
    ami-ubuntu-2404) fetch_ubuntu_2404 ;;
    ami-ubuntu-2204) fetch_ubuntu_2204 ;;
    ami-ubuntu-2404-desktop) fetch_ubuntu_2404_desktop ;;
    ami-kali-rolling) fetch_kali ;;
    ami-kali-xfce) fetch_kali_xfce ;;
    ami-pop-os-desktop) fetch_pop_os_desktop ;;
    ami-parrot-desktop) fetch_parrot_desktop ;;
    ami-xvdi-ubuntu-2404) fetch_xvdi_ubuntu ;;
    ami-routeros) fetch_routeros ;;
    ami-debian-12) fetch_debian ;;
    ami-alpine) fetch_alpine ;;
    ami-fedora) fetch_fedora ;;
    ami-win-2022|--windows-iso) fetch_windows_iso ;;
    *)
      echo "unknown image id: $1" >&2
      exit 1
      ;;
  esac
}

main() {
  need_cmd curl
  need_cmd qemu-img
  need_cmd file
  need_cmd tar
  need_cmd unzip

  mkdir -p "$IMG_DIR" "$TMP_DIR"
  check_disk
  df -h "$IMG_DIR" || df -h /

  local extras=0
  local desktop=0
  local xvdi=0
  local -a ids=()
  for arg in "$@"; do
    case "$arg" in
      --extras) extras=1 ;;
      --desktop) desktop=1 ;;
      --xvdi) xvdi=1 ;;
      --windows-iso) ids+=("ami-win-2022") ;;
      ami-*) ids+=("$arg") ;;
      -h|--help)
        sed -n '1,20p' "$0"
        exit 0
        ;;
      *)
        echo "unknown arg: $arg" >&2
        exit 1
        ;;
    esac
  done

    if ((xvdi)); then
      # --xvdi alone: only the golden workstation (do not pull the full AMI set).
      if ((${#ids[@]} == 0)) && ((!extras)) && ((!desktop)); then
        ids=(ami-xvdi-ubuntu-2404)
      else
        ids+=(ami-xvdi-ubuntu-2404)
      fi
    fi
    if ((${#ids[@]} == 0)); then
      ids=(ami-ubuntu-2404 ami-ubuntu-2204 ami-kali-rolling ami-routeros)
      if ((extras)); then
        ids+=(ami-debian-12 ami-alpine ami-fedora)
      fi
      if ((desktop)); then
        ids+=(ami-kali-xfce ami-ubuntu-2404-desktop ami-pop-os-desktop ami-parrot-desktop)
      fi
      ids+=(ami-win-2022)
    fi

  local id
  for id in "${ids[@]}"; do
    echo "=== $id ==="
    check_disk
    fetch_one "$id" || {
      if [[ "$id" == "ami-win-2022" ]]; then
        echo "windows: continuing without qcow2 (create will Error until seeded)"
        continue
      fi
      exit 1
    }
  done

  echo "=== done ==="
  ls -lh "$IMG_DIR"/*.qcow2 2>/dev/null || true
  ls -lh "$IMG_DIR/iso/" 2>/dev/null || true
  df -h "$IMG_DIR" || df -h /
}

main "$@"