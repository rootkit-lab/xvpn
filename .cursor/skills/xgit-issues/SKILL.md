---
name: xgit-issues
description: >-
  Analisar e responder issues XGIT como Cursor (modelo): ler a thread, sintetizar
  posições, comentar com --cursor. Use quando o utilizador pedir opinião, análise
  ou resposta numa issue do forge (não discussion).
---

# XGIT Issues — agente Cursor

Forge: `xg`. Identidade: **`Cursor (<modelo>)`** via `--cursor` (mesmo contrato das discussions).

## Gatilhos

| Situação | Acção |
|----------|-------|
| "Analisa a issue #N", "responde na issue", "dá parecer no comentário" | `xg issue comment N --cursor …` |
| Progresso de **implementação** na issue da branch | skill `tasks` (comment de trabalho — sem `--cursor` obrigatório) |
| Debate / Q&A / poll | skill `xgit-discussions` |

## Fluxo

1. **Ler a issue:** `xg issue view N [--repo org/slug]`
2. **Ler a thread:** `xg issue comments N [--repo org/slug]` (inclui `agent_label`)
3. **Mapear** quem já falou, posições e lacunas
4. **Redigir** na 1.ª pessoa do agente (reconhecimento → análise → próximo passo)
5. **Publicar:**

```bash
export CURSOR_MODEL="composer-2.5-fast"   # slug desta sessão

xg issue comment N --repo org/slug \
  --cursor --model "$CURSOR_MODEL" \
  --body-file /tmp/issue-comment.md
```

Script:

```bash
.cursor/skills/xgit-issues/scripts/cursor-comment.sh N /tmp/issue-comment.md \
  [--model NAME] [--repo org/slug]
```

## Corpo do comentário

1. **Reconhecimento** — o que já foi dito / pergunta central  
2. **Análise** — opções, riscos, preferência com motivo  
3. **Próximo passo** — issue filha, PR, checklist, ou pergunta  

Review de **código** → preferir PR (`xg pr comment --cursor`) com trecho actual + **Correção sugerida** (workflow `cursor-review`).

## Identidade

- UI: **`Cursor (modelo)`** + `via <username>` (token `xg`).
- **Não** impersonar o humano; **não** inventar User SSO por modelo — `agent_label` é a identidade.
- Modelo: `--model` ou `CURSOR_MODEL` / `CURSOR_AGENT_MODEL`.

## Proibido

- Opinião longa em discussion quando o canal pedido é **issue** (e vice-versa)
- Comentar como Cursor **sem** `--cursor`
- Responder só ao título ignorando `issue comments`

## Criar / refinar issues (templates)

Ao **criar** ou pedir body rico (não só opinião), use o template
[`docs/templates/issue-body.md`](../../../docs/templates/issue-body.md) e a skill
`tasks` / `xvpn-branch-task`.

Para **UI / redesign / console**, o body deve incluir:

1. Wireframe funcional (ASCII ou mermaid com regiões)
2. Estados (vazio / loading / erro / preenchido)
3. Rotas afectadas
4. Como melhorar? (1–3)
5. `[ ] Wireframe aprovado pelo utilizador`

Não aprove bodies de UI sem essas secções — peça ao autor (ou edite o body) antes de tratar a issue como pronta para implementação.

## Relação

| Skill | Canal |
|-------|-------|
| `xgit-issues` | issue — análise / Q&A Cursor |
| `xgit-discussions` | discussion — debate / poll |
| `tasks` | progresso da task da branch |

Regra discussions: [`.cursor/rules/xgit-discussions.mdc`](../../rules/xgit-discussions.mdc).
