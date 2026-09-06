---
name: tarefa
description: Despachante do fluxo ágil pt-BR discussion-first (gated). Decide a faixa (rápida/normal/cuidadosa), busca em issues E discussions, valida em discussion (parecer Cursor + poll) antes da issue, e prepara branch, chamando o porcelain xg tarefa. Use ao iniciar qualquer trabalho não-trivial, quando o usuário pedir /tarefa, nova tarefa, ou disser o que fazer.
---

# tarefa — despachante do fluxo ágil (discussion-first, gated)

Núcleo em Go (`xg tarefa`); esta skill é só **julgamento**: qual faixa, quando validar em discussion, dedup, quando parar para wireframe.

## Faixas (decisão do agente)

| Faixa | Quando | Ritual |
|------|--------|--------|
| **rápida** | `docs`/`chore`/`fix` trivial, 1 ficheiro | **pula discussion** → issue leve + branch + `/entregar` |
| **normal** | feature/fix comum | discussion-first → issue + branch + trabalho + `/entregar` |
| **cuidadosa** | segurança, WG/firewall/rede, migração, UI nova | discussion-first + issue completa (wireframe/riscos) + review + `/entregar` |

Issue é **sempre** obrigatória. Nunca commitar direto na `main` (hook + branch protection). A agilidade vem do porcelain.

## Passos

```bash
# 1. Dedup em issues E discussions
xg tarefa buscar "<termos>"                    # { issues (abertas+fechadas), discussions }
#    issue aberta → reusar; fechada → ler p/ não regredir

# 2. Sem issue, mas há discussion → ler e comentar parecer do bot Cursor
xg discussion view N
xg tarefa discutir parecer N --parecer-file /tmp/parecer.md --model "<modelo>"

# 3. Sem issue nem discussion (normal/cuidadosa) → abrir discussion c/ parecer + poll
xg tarefa discutir nova --title "<tema>" --body-file /tmp/contexto.md \
  --parecer-file /tmp/parecer.md --poll "Aprovar|Ajustar|Rejeitar" --model "<modelo>"

# 4. Validado → issue (liga a discussion + parecer inline p/ iniciar o PR)
xg tarefa nova "<tipo>: <resumo>" --objetivo "…" \
  --from-discussion N --parecer-file /tmp/parecer.md --model "<modelo>"
#    ou --body-file /tmp/issue-body.md (cuidadosa)

# 5. Branch + trabalho
xg tarefa branch <tipo>/<slug>
xg tarefa init --issue N --faixa <faixa> --criterio "…"   # opcional: .tarefa/ guarda-rails
```

Faixa **rápida** pula os passos 2–3.

Faixa **cuidadosa** com UI: wireframe no body e **aguardar aprovação** antes de implementar (regra `xgit-issues`).

## Bot inline (agente Cursor)

O "bot" não é workflow server-side: é o **agente Cursor**. Ao criar a issue (`--parecer*`), ele lê a issue, a label correta é aplicada (auto pelo tipo do título) e comenta o parecer para iniciar o PR (`agent_label` `Cursor (<modelo>)`).

## Depois

`/anotar` (progresso + commits pequenos por item) · `/replanear` (mudou escopo) · `/entregar --resultado-file` (fecha o ciclo + resultado na issue).

Milestone agrupa o trabalho; a tag/release sai do `release-please` (não do fecho do milestone) — skill `release-status`, `/publicar`.

Antigos (stubs): `/criar-task`, `xvpn-branch-task`, `start-task`.
