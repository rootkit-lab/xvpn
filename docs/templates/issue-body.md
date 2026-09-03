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

### UI / redesign / console (obrigatório — layout funcional)

Para issues de **UI, redesign, console ou wizard**, o wireframe **não** pode ser só “N/A” nem um rectângulo vazio. Deve mostrar as **regiões** da tela (header / sidebar / main / summary quando aplicável) com ASCII box-drawing **ou** mermaid.

#### Checklist de validação (obrigatório em UI)

- [ ] Wireframe aprovado pelo utilizador

**Regra para o agente:** não implementar a etapa até este checkbox estar marcado **ou** o utilizador ter aprovado no chat/comentário. Excepção (só 1.ª etapa de um épico com pedido explícito “implementar+deploy”): publicar o wireframe, comentar pedindo review em paralelo, e iniciar P0 — deixar explícito no comentário. Em **P1+**, parar se o wireframe da etapa não estiver na issue / sem ok.

#### Opção A — ASCII box-drawing (preferido para consoles)

```
┌─ Global header ──────────────────────────────────────────────────────────┐
│ [Logo]  Services ▾   [Search Alt+S…………]              Help   Account ▾  │
├─ Service bar ────────────────────────────────────────────────────────────┤
│ ☰  Serviço > Secção > Página                                            │
├──────────────┬───────────────────────────────────────────┬───────────────┤
│ Service nav  │ Main                                      │ Summary       │
│              │                                           │ (sticky)      │
│ • Item A  ←  │  Conteúdo / tabela / form                 │ # …           │
│ • Item B     │                                           │ [CTA]         │
│ • Item C     │                                           │               │
└──────────────┴───────────────────────────────────────────┴───────────────┘
```

Omitir a coluna Summary se a etapa não tiver painel sticky. Omitir Service nav se for só portal (Dashboard/Conta).

#### Opção B — Fluxo (mermaid)

```mermaid
flowchart LR
  A[Estado inicial] --> B[Acção]
  B --> C[Estado final]
```

### Backend / ops

`_N/A — sem UI_`

## Estados

_Obrigatório quando a issue for uma **tela** (lista, detalhe, wizard, empty). Omitir se backend puro._

| Estado | O que o utilizador vê |
|--------|------------------------|
| Vazio | _ex.: empty state + CTA_ |
| Loading | _ex.: skeleton / spinner_ |
| Erro | _ex.: banner + retry_ |
| Preenchido | _ex.: tabela com N linhas_ |

## Rotas

_Obrigatório em UI/redesign. Listar paths afectados (criar / alterar / remover)._

| Rota | Papel nesta issue |
|------|-------------------|
| `/exemplo` | _lista / wizard / shell_ |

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
- **UI/redesign:** preencher Wireframe (layout funcional) + Estados + Rotas + checklist de validação; sub-issue com `--parent N` se houver épico
- **Alteração de escopo:** reescrever body com `xg issue edit N --body-file /tmp/issue-body.md` (não só comment)
- **Progresso incremental:** `xg issue comment N --body "…"` via script `update-issue.sh`
- **Wireframe:** ASCII se <5 min; mermaid se fluxo; omitir secção só se 100% backend
