# Template — body de issue XGIT (xcorp/xvpn)

Copie para `/tmp/issue-body.md` ao criar ou reescrever uma issue.
Referência: [`docs/XGIT-WORKFLOW.md`](../XGIT-WORKFLOW.md) · skill `tasks`.

---

## Objetivo

_Uma frase: o que entrega e por quê._

## Contexto

- _Por que agora? Link `PLAN.md` §… ou `docs/areas/…`_
- _Invariantes / dependências relevantes_

## Detalhes

- _Ficheiros/pacotes afectados (`server/`, `apps/xvpn-client`, …)_
- _Decisões técnicas já tomadas (ou "TBD")_
- _Comandos de validação local_

## Wireframe

_Use esta secção quando houver UI/UX. Se for só backend/ops, escreva `_N/A — sem UI`_._

### Opção A — ASCII rápido (preferido para continuar depressa)

```
┌─────────────────────────────────────┐
│  [Status bar]                       │
├─────────────────────────────────────┤
│  Conteúdo principal                 │
│                                     │
└─────────────────────────────────────┘
```

### Opção B — Fluxo (mermaid)

```mermaid
flowchart LR
  A[Estado inicial] --> B[Acção]
  B --> C[Estado final]
```

## Escopo

- [ ] _Entrega principal_
- [ ] _Testes Go/UI nos pacotes alterados_
- [ ] _ROADMAP / PLAN / docs da área (se arquitectura)_
- [ ] _Sem segredos no Git_

## Fora de escopo

- _O que **não** entra nesta issue_

## Riscos

| Risco | Impacto | Mitigação |
|-------|---------|-----------|
| _ex.: regressão WG_ | _alto_ | _testes E2E + rollback doc_ |
| _ex.: expor serviço_ | _crítico_ | _bind wg0 + vps-security-audit_ |

## Critério de aceite

- _Como validar (VPS, painel, cliente, CI) — 1–3 bullets mensuráveis_

## Branch

`feat/slug-curto`

## ROADMAP

_Fase X.Y (ou "—")_

## Como melhorar?

_Sempre preencher 1–3 follow-ups rápidos para o utilizador continuar sem replanejar:_

- [ ] _Quick win A (≤30 min)_
- [ ] _Quick win B (nice-to-have)_
- [ ] _Dívida técnica a endereçar depois_

---

## Notas para o agente

- **Criar:** `xg issue create --repo xcorp/xvpn --title "<tipo>: …" --labels <tipo> --milestone 1 --body-file /tmp/issue-body.md`
- **Alteração de escopo:** reescrever body com `xg issue edit N --body-file /tmp/issue-body.md` (não só comment)
- **Progresso incremental:** `xg issue comment N --body "…"` via script `update-issue.sh`
- **Wireframe:** ASCII se <5 min; mermaid se fluxo; omitir secção só se 100% backend
