---
name: xgit-discussions
description: >-
  Publicar análise ou opinião do agente Cursor numa Discussion XGIT com
  agent_label Cursor (modelo) e interação produtiva com outros participantes.
  Use quando o utilizador pedir comentar, analisar ou debater num fórum do forge.
---

# XGIT Discussions — agente Cursor

Regra completa: [`.cursor/rules/xgit-discussions.mdc`](../../rules/xgit-discussions.mdc)

## Fluxo

1. **Contexto:** `xg discussion view N [--repo org/slug]`
2. **Redigir** comentário (estrutura: reconhecimento → análise → próximo passo)
3. **Publicar como Cursor:**

```bash
export CURSOR_MODEL="composer-2.5-fast"   # slug desta sessão, se souberes

xg discussion comment N \
  --cursor \
  --model "$CURSOR_MODEL" \
  --body "$(cat <<'EOF'
Sobre o ponto do @alice …

**Análise:** …

**Próximo passo:** abrir issue para …
EOF
)"
```

4. **Q&A:** se a discussion for `q-and-a` e a resposta for aceite, o autor pode marcar:
   `xg discussion answer N --message-id ID`
5. **Decisão → trabalho:** `xg issue create …` ou ligar `--related-issue` na discussion

## Issues (não misturar)

Opinião/análise numa **issue** → skill **`xgit-issues`** (`xg issue comment --cursor`). Progresso de implementação → skill `tasks` (comment na issue da branch).

## Script auxiliar

```bash
.cursor/skills/xgit-discussions/scripts/cursor-comment.sh N /tmp/comment.md [--model NAME] [--repo org/slug]
```

Lê o body do ficheiro, aplica `--cursor` e `CURSOR_MODEL` / `--model`.

## Checklist antes de enviar

- [ ] Li todos os comentários (`discussion view`)
- [ ] Respondi a participantes concretos, não só ao título
- [ ] Usei `--cursor` (UI mostra `Cursor (modelo)`)
- [ ] Próximo passo claro (issue, pergunta, ou poll)
- [ ] Não dupliquei issue comment se o pedido era debate
