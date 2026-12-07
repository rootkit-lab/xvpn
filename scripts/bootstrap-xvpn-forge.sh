#!/usr/bin/env bash
# Bootstrap milestones, board Backlog e issues iniciais no XGIT (xcorp/xvpn).
set -euo pipefail

REPO="xcorp/xvpn"

bootstrap_repo() {
  echo "=== $REPO ==="

  if ! xg milestone list --repo "$REPO" --state open 2>/dev/null | jq -e '.items[] | select(.title=="2026-Q3")' >/dev/null; then
    xg milestone create --repo "$REPO" --title "2026-Q3" --due-on 2026-09-30 >/dev/null
    echo "  milestone 2026-Q3 criado"
  else
    echo "  milestone 2026-Q3 já existe"
  fi

  local proj
  proj=$(xg project list --repo "$REPO" 2>/dev/null | jq -r '.items[] | select(.title=="Backlog") | .number' | head -1)
  if [[ -z "$proj" || "$proj" == "null" ]]; then
    proj=$(xg project create --repo "$REPO" --title "Backlog" --template kanban | jq -r .number)
    echo "  board Backlog #$proj criado"
  else
    echo "  board Backlog #$proj já existe"
  fi

  while [[ $# -gt 0 ]]; do
    local title="$1"
    local labels="$2"
    local column="$3"
    local body_file="$4"
    local close_it="${5:-}"
    shift 5

    local existing
    existing=$(xg issue list --repo "$REPO" --state open 2>/dev/null | jq -r --arg t "$title" '.items[] | select(.title==$t) | .number' | head -1)
    if [[ -n "$existing" && "$existing" != "null" ]]; then
      echo "  issue já existe: #$existing $title"
      local item_id
      item_id=$(xg project view --repo "$REPO" "$proj" 2>/dev/null | jq -r --argjson n "$existing" '.items[]? | select(.issue==$n) | .id' | head -1)
      if [[ -z "$item_id" || "$item_id" == "null" ]]; then
        xg project item add --repo "$REPO" "$proj" --issue "$existing" --column "$column" >/dev/null
      fi
      continue
    fi

    local issue_json issue_num
    if [[ -f "$body_file" ]]; then
      issue_json=$(xg issue create --repo "$REPO" --title "$title" --labels "$labels" --milestone 1 --body-file "$body_file")
    else
      issue_json=$(xg issue create --repo "$REPO" --title "$title" --labels "$labels" --milestone 1 --body "$body_file")
    fi
    issue_num=$(printf '%s\n' "$issue_json" | jq -r .number)
    echo "  issue #$issue_num: $title"

    if [[ "$close_it" == "close" ]]; then
      xg issue close --repo "$REPO" "$issue_num" >/dev/null
      echo "    → fechada"
    else
      xg project item add --repo "$REPO" "$proj" --issue "$issue_num" --column "$column" >/dev/null
      echo "    → board coluna: $column"
    fi
  done
}

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

cat >"$TMP/70-2-windows.md" <<'EOF'
## Objetivo
Validar enrollment + conexão E2E no Windows real (Fase 70.2).

## Escopo
- [ ] Kill switch / reconexão / split-tunnel em VM Windows
- [ ] Instalador NSIS limpo
- [ ] Helper como Windows Service

## Critério de aceite
Cliente Windows conecta ao hub de produção; ciclo connect/disconnect/reconnect sem vazamento de rota; instalador testado em VM.

## Referência
ROADMAP.md — Fase 70.2
EOF

cat >"$TMP/70-3-ops.md" <<'EOF'
## Objetivo
Operação contínua pós single-node (Fase 70.3).

## Escopo
- [ ] Cancelar VPS legado `206.189.224.72` no provedor
- [ ] Documentar `vps-security-audit` periódico
- [ ] Waitlist/usuários no painel em uso

## Critério de aceite
Só `66.29.147.100` em produção; runbook de auditoria no docs/areas; operação documentada.

## Referência
ROADMAP.md — Fase 70.3
EOF

cat >"$TMP/70-4-optional.md" <<'EOF'
## Objetivo
Melhorias opcionais pós-MVP (Fase 70.4).

## Escopo
- [ ] Assinatura de código Windows (SmartScreen)
- [ ] Vitest no painel (`use-polling-data`)

## Critério de aceite
Binário assinado passa SmartScreen em VM; testes Vitest no CI do painel.

## Referência
ROADMAP.md — Fase 70.4 (opcional)
EOF

cat >"$TMP/71-actions-checks.md" <<'EOF'
## Objetivo
Paridade GitHub Actions checks por job no XGIT (Fase 71).

## Escopo
- [ ] Persistir status por job GHA (filhos do CiJob)
- [ ] `mrChecksBlock` / required checks aceitam nomes de job
- [ ] Aba Checks do PR lista jobs individuais
- [ ] Skipped por path filter conta como sucesso (ou agregador)
- [ ] (Opcional) Check Runs / commit statuses API

## Critério de aceite
Exigir job `server` sem exigir YAML `ci` inteiro; PR com só `server/` passa required checks. Documentar em `docs/areas/xgit.md`.

## Referência
ROADMAP.md — Fase 71
EOF

cat >"$TMP/webkit-cpu.md" <<'EOF'
## Objetivo
Reduzir consumo de CPU do WebKitGTK no xvpn-client (Linux).

## Resultado
- Animações SVG só em reconexão; polling pausado quando oculto
- Evento Wails `xvpn:ui-visibility`
- ~5% CPU janela aberta, ~2% bandeja (antes ~91%)

## PR
Merged — fix(client): reduzir CPU do WebKitGTK no Linux
EOF

bootstrap_repo \
  "feat(client): Windows E2E enrollment e conexão (Fase 70.2)" "feat" "Todo" "$TMP/70-2-windows.md" "" \
  "ops: cancelar VPS legado e auditoria periódica (Fase 70.3)" "ops" "Todo" "$TMP/70-3-ops.md" "" \
  "chore: assinatura Windows e Vitest painel (Fase 70.4 opcional)" "chore" "Todo" "$TMP/70-4-optional.md" "" \
  "feat(xgit): paridade Actions checks por job (Fase 71)" "feat" "Todo" "$TMP/71-actions-checks.md" "" \
  "fix(client): reduzir CPU WebKitGTK no Linux" "fix" "Done" "$TMP/webkit-cpu.md" "close"

echo "=== bootstrap concluído ==="
