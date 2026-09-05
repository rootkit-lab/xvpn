# Refinar task

> **Preferir `/replanear`** (reescrever body após mudança do usuário).


Reescreve a issue quando o **plano mudou** (escopo, wireframe, riscos).

## Quando usar

- "Muda o escopo", "adiciona X", "remove Y", "refaz o wireframe"
- Decisão técnica que altera entregáveis
- Antes de implementar o pedido novo

## Passos

1. `xg issue view N` — ler estado actual
2. Copiar [`docs/templates/issue-body.md`](../../docs/templates/issue-body.md) → `/tmp/issue-body.md`
3. Actualizar secções afectadas (Escopo, Wireframe, Riscos, Fora de escopo)
4. Refrescar **Como melhorar?** com 1–3 quick wins actualizados
5. `.cursor/skills/tasks/scripts/update-issue.sh body N /tmp/issue-body.md`
6. Comment resumo: `update-issue.sh comment N "Refinado: …"`
7. Continuar implementação

Skill: **`tasks`** · **`xvpn-branch-task`**
