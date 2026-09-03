#!/usr/bin/env bash
# Seed XEC2 guest images under /var/lib/libvirt/images/ from official sources.
# Run as root on the KVM host (nc-ph-3726). Does not touch wg0/nginx/mongo.
#
# Usage:
#   sudo ./scripts/xec2-fetch-images.sh              # core set
#   sudo ./scripts/xec2-fetch-images.sh --extras     # + debian/alpine/fedora
#   sudo ./scripts/xec2-fetch-images.sh --windows-iso # try MS Evaluation ISO only
#   sudo ./scripts/xec2-fetch-images.sh ami-ubuntu-2404 ami-kali-rolling
#
# Legal:
#   - Windows: Microsoft Evaluation / BYOL only — no cracks/torrents.
#   - RouterOS CHR: official MikroTik image (trial/free tier).
set -euo pipefail

IMG_DIR="${XEC2_IMG_DIR:-/var/lib/libvirt/images}"
TMP_DIR="${XEC2_TMP_DIR:-/var/lib/libvirt/images/.fetch-tmp}"
MIN_FREE_GB="${XEC2_MIN_FREE_GB:-40}"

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

fetch_one() {
  case "$1" in
    ami-ubuntu-2404) fetch_ubuntu_2404 ;;
    ami-ubuntu-2204) fetch_ubuntu_2204 ;;
    ami-kali-rolling) fetch_kali ;;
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
  local -a ids=()
  for arg in "$@"; do
    case "$arg" in
      --extras) extras=1 ;;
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

  if ((${#ids[@]} == 0)); then
    ids=(ami-ubuntu-2404 ami-ubuntu-2204 ami-kali-rolling ami-routeros)
    if ((extras)); then
      ids+=(ami-debian-12 ami-alpine ami-fedora)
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
