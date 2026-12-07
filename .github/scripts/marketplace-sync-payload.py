#!/usr/bin/env python3
"""Monta o JSON de POST /api/marketplace/sync a partir de apps/*/marketplace.yaml."""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import sys
import urllib.error
import urllib.request
from pathlib import Path

try:
    import yaml
except ImportError:
    print("PyYAML é necessário: pip install pyyaml", file=sys.stderr)
    sys.exit(2)

ROOT = Path(__file__).resolve().parents[2]
MANIFEST = ROOT / ".release-please-manifest.json"


def load_versions() -> dict:
    if MANIFEST.is_file():
        return json.loads(MANIFEST.read_text(encoding="utf-8"))
    return {}


def sha256_url(url: str) -> str | None:
    token = ""
    for key in ("GITHUB_TOKEN", "XGIT_TOKEN", "XVPN_PUBLISH_TOKEN"):
        token = (os.environ.get(key) or "").strip()
        if token:
            break
    req = urllib.request.Request(url)
    if token:
        req.add_header("Authorization", f"Bearer {token}")
    try:
        with urllib.request.urlopen(req, timeout=60) as resp:
            h = hashlib.sha256()
            while True:
                chunk = resp.read(1024 * 1024)
                if not chunk:
                    break
                h.update(chunk)
            return h.hexdigest()
    except (urllib.error.URLError, urllib.error.HTTPError, TimeoutError) as exc:
        print(f"AVISO: não foi possível baixar {url}: {exc}", file=sys.stderr)
        return None


def resolve_url(template: str, version: str) -> str:
    return template.replace("${VERSION}", version)


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--commit", default=os.environ.get("GITHUB_SHA", ""))
    parser.add_argument("--out", required=True)
    parser.add_argument("--skip-missing-build", action="store_true", default=True)
    args = parser.parse_args()

    versions = load_versions()
    apps_out: list[dict] = []
    apps_dir = ROOT / "apps"
    for path in sorted(apps_dir.glob("*/marketplace.yaml")):
        data = yaml.safe_load(path.read_text(encoding="utf-8"))
        slug = data["slug"]
        source = data["source"]
        channel = data.get("channel", "stable")
        version = data.get("version")
        if source == "build":
            version = (
                versions.get(f"apps/{slug}")
                or versions.get(f"apps/{path.parent.name}")
                or versions.get(slug)
                or version
            )
            if not version:
                print(f"AVISO: sem versão para {slug} — pulando", file=sys.stderr)
                continue
        if not version:
            print(f"AVISO: {path} sem version — pulando", file=sys.stderr)
            continue

        assets_out = []
        missing_build = 0
        for asset in data.get("assets") or []:
            url = resolve_url(str(asset["url"]), str(version))
            sha = asset.get("sha256")
            if not sha:
                sha = sha256_url(url)
                if not sha:
                    if source == "build" and args.skip_missing_build:
                        # Não pula o app inteiro: publica plataformas que
                        # resolveram (ex.: .deb ok, .exe 404) — entry point
                        # xvpn-client não pode sumir do catálogo público.
                        print(
                            f"AVISO: release ausente para {url} — omitindo asset "
                            f"{asset.get('platform')}/{asset.get('arch') or 'amd64'} de {slug}",
                            file=sys.stderr,
                        )
                        missing_build += 1
                        continue
                    print(f"ERRO: sha256 obrigatório para {url}", file=sys.stderr)
                    sys.exit(1)
            filename = asset.get("filename") or Path(url).name
            assets_out.append(
                {
                    "platform": asset["platform"],
                    "arch": asset.get("arch") or "amd64",
                    "url": url,
                    "sha256": str(sha).lower(),
                    "filename": filename,
                }
            )
        if source == "build" and args.skip_missing_build and not assets_out:
            print(
                f"AVISO: nenhum asset disponível para {slug} — pulando app",
                file=sys.stderr,
            )
            continue
        if missing_build and assets_out:
            print(
                f"AVISO: {slug} sync parcial ({len(assets_out)} asset(s), "
                f"{missing_build} ausente(s))",
                file=sys.stderr,
            )
        apps_out.append(
            {
                "slug": slug,
                "name": data["name"],
                "description": data.get("description") or "",
                "icon_url": data.get("icon_url") or "",
                "visibility": data.get("visibility") or "global",
                "network": data.get("network") or "public",
                "kind": data.get("kind") or "desktop",
                "source": source,
                "source_path": data.get("source_path") or f"apps/{slug}",
                "version": str(version),
                "channel": channel,
                "changelog": data.get("changelog") or "",
                "assets": assets_out,
            }
        )

    payload = {"commit_sha": args.commit, "apps": apps_out}
    Path(args.out).write_text(json.dumps(payload, indent=2) + "\n", encoding="utf-8")
    print(f"payload com {len(apps_out)} app(s) → {args.out}")


if __name__ == "__main__":
    main()
