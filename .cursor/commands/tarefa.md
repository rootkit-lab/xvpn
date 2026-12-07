# /tarefa — despachante do fluxo ágil (discussion-first, gated)

Ponto de entrada único. **Decide a faixa**, valida em discussion quando fizer sentido, garante **issue** sem duplicar, e prepara o trabalho.

Uso: `/tarefa <o que fazer>` — se vazio, perguntar o que é para fazer.

## 1. Classificar a faixa (julgamento do agente)

| Faixa | Quando | Ritual |
|------|--------|--------|
| **rápida** | `docs`/`chore`/`fix` trivial, 1 ficheiro, sem risco | **pula discussion** → issue leve + branch + `/entregar` |
| **normal** | feature/fix comum | discussion-first → issue + branch + trabalho + `/entregar` |
| **cuidadosa** | segurança, rede/WG/firewall, migração, UI nova | discussion-first + issue completa (wireframe/riscos) + review + `/entregar` |

Nunca commitar direto na `main` (hook + branch protection). A agilidade vem do porcelain, não de furar a proteção.

## 2. Buscar antes de criar (issues E discussions)

```bash
xg tarefa buscar "<termos do pedido>"      # dedup: { issues (abertas+fechadas), discussions }
```

- **Issue aberta relacionada** → reusar (não duplicar). Fechada relacionada → ler antes para não regredir.
- **Sem issue, mas há discussion** → ler (`xg discussion view N`), analisar e comentar o parecer do bot Cursor (veredito, dicas, próximo passo):

```bash
xg tarefa discutir parecer N --parecer-file /tmp/parecer.md --model "<modelo>"
```

## 3. Sem issue nem discussion → abrir discussion (faixa normal/cuidadosa)

Antes da issue, criar histórico de validação. O bot Cursor escreve o que achou; usar poll quando houver decisão a validar.

```bash
xg tarefa discutir nova --title "<pergunta/tema>" \
  --body-file /tmp/contexto.md \
  --parecer-file /tmp/parecer.md \
  --poll "Aprovar|Ajustar|Rejeitar" --model "<modelo>"
```

Validar (poll/debate) até "está certo". Só então abrir a issue com base no que ficou decidido.

Faixa **rápida** pula os passos 3–4 (vai direto para 5).

## 4. Criar issue (a partir da validação) + parecer inline

```bash
# faixa normal (body leve)
xg tarefa nova "<tipo>: <resumo>" --objetivo "<1 frase>" \
  --from-discussion N --parecer-file /tmp/parecer.md --model "<modelo>"

# faixa cuidadosa (body completo do template)
xg tarefa nova "<tipo>: <resumo>" --body-file /tmp/issue-body.md \
  --from-discussion N --parecer-file /tmp/parecer.md --model "<modelo>"
```

- `--from-discussion N` liga a discussion (histórico) à issue.
- `--parecer*` = **bot inline**: o agente Cursor lê a issue, a label correta é aplicada (auto pelo tipo do título) e comenta o parecer para iniciar o PR.
- Issue nasce no board **Backlog → Todo**. Ali se define assignee / review / **milestone** / project.

## 5. Branch + trabalhar + entregar

```bash
xg tarefa branch <tipo>/<slug>            # branch do default actualizado
```

- **Commits pequenos**: 1 commit por item do checklist da issue/PR — não fugir do escopo.
- Travou muito num item? Pedir review, avaliar **sub-issue/sub-branch** a partir da branch atual, `push`, e continuar (`/anotar`).
- Mudou o escopo? `/replanear` **antes** de codificar.
- Terminou? `/entregar` posta o **resultado** na issue e fecha:

```bash
/entregar "<tipo>(<escopo>): título" "Closes #N …" --resultado-file /tmp/resultado.md
```

## 6. Depois de entregar

- **Wiki**: atualizar a documentação (`xg wiki edit …`) se a mudança afetar docs.
- **Milestone ↔ release**: milestone agrupa o trabalho; ele **não** corta a tag/release sozinho. A release sai do `release-please` (Conventional Commits) — ver skill `release-status`, `/publicar`, `xg tag`/`xg release`.

Skills: **tarefa** · **xgit-discussions** · entrega: **/entregar** · debate: **/discutir** · antigos (stubs): `/criar-task` `/ship-pr` `/land-pr`.
