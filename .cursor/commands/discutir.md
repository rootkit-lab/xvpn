# /discutir — estágio de validação em discussion

Antes de abrir a issue de uma feature/mudança relevante, validar a direção numa **discussion** do forge. O agente Cursor escreve o parecer como bot (`agent_label` `Cursor (<modelo>)`) e usa poll quando houver decisão a fechar.

Uso: `/discutir <tema>` — ou responder a uma discussion existente.

## Já existe discussion sobre o tema?

```bash
xg tarefa buscar "<termos>"                # olha issues E discussions
xg discussion view N                        # ler thread inteira antes de opinar
xg tarefa discutir parecer N --parecer-file /tmp/parecer.md --model "<modelo>"
```

## Não existe → abrir com o parecer do bot

```bash
xg tarefa discutir nova --title "<pergunta/tema>" \
  --body-file /tmp/contexto.md \
  --parecer-file /tmp/parecer.md \
  --poll "Aprovar|Ajustar|Rejeitar" --model "<modelo>"
```

- `--body*` = contexto/pergunta (corpo da discussion). `--parecer*` = opinião do bot Cursor (comentário).
- `--poll "A|B|C"` força a categoria `poll` no forge (quando a categoria era o default).
- Sem `--poll`, categoria default `ideas`.

## Parecer (estrutura mental)

1. **Reconhecimento** — o que já foi dito / pergunta central.
2. **Análise** — opções, riscos, preferência com motivo.
3. **Próximo passo** — poll, pergunta, ou "validado → abrir issue".

## Fechada a validação → issue

```bash
xg tarefa nova "<tipo>: resumo" --from-discussion N --parecer-file /tmp/parecer.md --model "<modelo>"
```

Regra completa: `.cursor/rules/xgit-discussions.mdc` · skills **xgit-discussions** / **tarefa**.
