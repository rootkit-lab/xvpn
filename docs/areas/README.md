# Áreas do console (docs)

Documentação operacional **por área** do xadmin / produtos. Decisões longas ficam no `PLAN.md`; checklist de fases no `ROADMAP.md`; trabalho executável em **issues XGIT** — ver [`docs/XGIT-WORKFLOW.md`](../XGIT-WORKFLOW.md).

| Área | Doc | Escopo produto |
|---|---|---|
| Compute (malha / VPS) | [`compute.md`](./compute.md) | `compute` |
| XCONTAINERS | [`xcontainers.md`](./xcontainers.md) | `containers` |
| XGIT (forge) | [`xgit.md`](./xgit.md) | `forge` |
| DNS | [`../runbooks/intranet-dnsmasq.md`](../runbooks/intranet-dnsmasq.md), [`../runbooks/cloudflare-dns.md`](../runbooks/cloudflare-dns.md) | `dns` |
| Marketplace | [`../marketplace.md`](../marketplace.md) | `marketplace` |
| Codespaces | [`../runbooks/codespaces.md`](../runbooks/codespaces.md) | (core settings LLM) |
| Ops / auditoria | [`../runbooks/ops-security-audit.md`](../runbooks/ops-security-audit.md) | core (produção `.100`) |
| **Modo ofensivo (red-team)** | [`./offensive-mode.md`](./offensive-mode.md) | security (scan/verify/swarms) |
| API | [`../api.md`](../api.md) | — |

Ao mudar arquitetura de uma área: atualize o doc correspondente **na mesma PR** que o código.
