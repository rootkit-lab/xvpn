# XMONITOR — contrato `POST /api/xmonitor/report`

Agentes na malha (peer `mesh` / `runner` com token) enviam o último snapshot de métricas do nó. O dashboard em `xmonitor.corp.ihuull.com` lê via `GET /api/xmonitor/dashboard`.

## Control self-report (hub)

O **control** (`role=control`, `10.66.66.1`) **não** usa agent token. O `xvpn-server` escreve métricas do próprio host in-process no poller (~2 min) via `CollectHostMetrics` → `MonitorNodeMetric`.

- Seed no boot: `SeedControlPlaneServer` (hostname `control`).
- Sem HTTP público; peers externos continuam no endpoint abaixo.

## Auth e rede (peers mesh/runner)

| Item | Valor |
|------|--------|
| URL | `http://10.66.66.1:8080/api/xmonitor/report` (listener VPN do `xvpn-server`) |
| Método | `POST` |
| Header | `Authorization: Bearer <agent_token>` |
| Origem | IP WireGuard do peer cadastrado (mesmo token que `xvpn-svc-agent`) |
| Gate | `RequireVPN` — sem túnel → 403 |

Token: Compute → detalhe do servidor → emitir agent token (uma vez). Hash fica no control-plane; plaintext só na resposta da emissão. **Só** roles `mesh` / `runner`.

## Corpo JSON

Campos de load/disco são o mínimo v0. CPU / memória / uptime / rede são **opcionais** (agentes antigos continuam válidos).

| Campo | Tipo | Obrigatório | Notas |
|-------|------|-------------|--------|
| `load1` | number | recomendado | load average 1 min |
| `disk_used_pct` | number | recomendado | 0–100 |
| `disk_avail_gb` | number | recomendado | GiB livres |
| `cpu_pct` | number | opcional | uso CPU % |
| `mem_used_bytes` | number | opcional | bytes usados |
| `mem_total_bytes` | number | opcional | bytes totais (se 0, UI esconde MEM) |
| `uptime_seconds` | number | opcional | segundos desde boot |
| `net_rx_bytes` | number | opcional | contador cumulativo RX (iface principal ou sum) |
| `net_tx_bytes` | number | opcional | contador cumulativo TX |

Resposta sucesso: `{"ok":true}`.

Erros: `401` token inválido · `403` IP fora do peer · `400` JSON inválido.

## Exemplo (peer mesh)

```bash
# Compute → servidor → emitir agent token (uma vez)
export AGENT_TOKEN='…'

curl -sS -X POST http://10.66.66.1:8080/api/xmonitor/report \
  -H "Authorization: Bearer $AGENT_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "load1": 0.42,
    "disk_used_pct": 23,
    "disk_avail_gb": 180,
    "cpu_pct": 12,
    "mem_used_bytes": 6442450944,
    "mem_total_bytes": 17179869184,
    "uptime_seconds": 64500,
    "net_rx_bytes": 1048576000,
    "net_tx_bytes": 524288000
  }'
```

Cron sugerido no peer (≤5 min):

```bash
*/2 * * * * root /usr/local/bin/xmonitor-report.sh
```

## Stale

Se `reported_at` tiver mais de **10 minutos** (ou nunca houve report), o dashboard marca o nó como **stale**. Cadência sugerida do agente: ≤ 2–5 min. Control: poller 2 min.

## Relacionado

- UI: `server/web/src/pages/xmonitor-page.tsx`
- Handler: `server/internal/api/xmonitor_handler.go`
- Coletor hub: `server/internal/monitor/host_metrics.go`
- Probes (checks HTTP/WG): poller no control-plane — **não** usam este endpoint
