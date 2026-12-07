---
name: vulns-catalog
description: >-
  Catalog verified security findings in rootkit-lab/vulns on XGIT. Export
  sanitized FINDING.md from JSON (XGIT verify or manual). Use for vulns,
  findings catalog, export-finding, offensive-mode catalog.
---

# vulns-catalog — catalogar findings verificados

Repo forge: **`rootkit-lab/vulns`** (privado). Issue [#37](https://xgit.corp.ihuull.com/xcorp/xvpn/issues/37) · Fase 73.2.

## Quando usar

- Finding **verified** no XGIT (Fase 73.1) ou goscan/lab autorizado → entrada no catálogo.
- Novo finding manual (sanitizado, sem creds).

## Contrato JSON

Schema: [`schemas/verified-finding.json`](schemas/verified-finding.json). Fixture: [`fixtures/example-finding.json`](fixtures/example-finding.json).

Campos obrigatórios: `project`, `title`, `verification`, `summary`, `surface`.

## Export (MVP — sem API XGIT)

```bash
# Gera findings/http/<slug>.md no diretório de saída
.cursor/skills/vulns-catalog/scripts/export-finding.sh \
  --output-dir /tmp/vulns-out \
  .cursor/skills/vulns-catalog/fixtures/example-finding.json
```

Depois: clone `rootkit-lab/vulns`, copie o `.md` para `findings/<surface>/`, commit, PR no XGIT.

## Template

Copiar [`FINDING.template.md`](FINDING.template.md) para novo finding. Padrão inspirado em `labs/ttf-exec/findings/`.

## Invariantes

- Sem payloads com credenciais reais; script rejeita padrões de secret.
- Repo privado; não identificar cliente além do necessário.
- Só findings de alvos **autorizados** (ver [`docs/areas/offensive-mode.md`](../../../docs/areas/offensive-mode.md)).

## Clone do catálogo

```bash
xg repo clone rootkit-lab/vulns
cd vulns
```

## Índice

Atualizar `INDEX.md` por superfície (`http`, `infra`, `wasm`, …) ao adicionar finding.
